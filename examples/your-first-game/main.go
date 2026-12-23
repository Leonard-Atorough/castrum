// Command your-first-game accompanies the getting-started tutorial.
// Drive with the keyboard, aim with the mouse, and destroy 100 enemies to win.
// Press Space to start or restart; run with go run .
package main

import (
	"embed"
	"fmt"
	"image/color"
	"math"
	"math/rand/v2"
	"time"

	"github.com/Leonard-Atorough/castrum"
	"github.com/Leonard-Atorough/castrum/audio"
	"github.com/Leonard-Atorough/castrum/builtin"
	"github.com/Leonard-Atorough/castrum/collision"
	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/ebitrun"
	"github.com/Leonard-Atorough/castrum/gametime"
	"github.com/Leonard-Atorough/castrum/geom"
	"github.com/Leonard-Atorough/castrum/input"
	"github.com/Leonard-Atorough/castrum/primitive"
	"github.com/Leonard-Atorough/castrum/render"
	"github.com/Leonard-Atorough/castrum/sprite"
	"github.com/Leonard-Atorough/castrum/state"
	"github.com/Leonard-Atorough/castrum/text"
)

//go:embed sprites audio
var files embed.FS

const (
	AssetMusic       = "audio/boss-fight.ogg"
	AssetSFX         = "audio/cannon-fire.ogg"
	AssetHull        = "sprites/T-34/ww2_top_view_hull4.png"
	AssetTurret      = "sprites/T-34/ww2_top_view_turret4.png"
	AssetEnemy       = "sprites/Panzer 4/ww2_top_view_hull2.png"
	AssetEnemyTurret = "sprites/Panzer 4/ww2_top_view_turret2.png"
	AssetFont        = builtin.Font
	ReadoutSize      = 18.0
	BannerSize       = 28.0

	Speed     = 100 // world units per second
	TurnSpeed = 3   // radians per second

	PadSize   = 160  // world units per side
	GridHalf  = 2400 // world units of grid in each direction from spawn
	dotRadius = 2.5  // world units

	CameraZoom = 1.5

	FireCooldown = 750 * time.Millisecond
	BarrelLength = 64  // turret center to muzzle, world units
	BulletSpeed  = 800 // world units per second
	BulletRadius = 4   // world units
	CullMargin   = 100 // world units past the view a bullet may fly

	// Masks let bullets hit enemies and enemies hit bullets or the player.
	bulletLayer = 1
	enemyLayer  = 2
	playerLayer = 3

	// The hit circle matches the visible hull, not its larger texture.
	TankRadius = 16 // world units, the hull's hit circle

	EnemySpeed  = 60 // world units per second
	EnemyRadius = 16 // world units
	SpawnEvery  = 1500 * time.Millisecond

	SpawnShave    = 12 * time.Millisecond
	MinSpawnEvery = 300 * time.Millisecond

	WinScore = 100

	// The music bus ducks while the result screen shows.
	musicBus = audio.BusName("music")
	duckTo   = 0.15
	duckOver = 1500 * time.Millisecond
)

// SpawnPos is the tank's starting point.
var SpawnPos = geom.Vector2{X: 640, Y: 360}

// HUD elements follow the hull's position without inheriting its rotation.
var (
	readoutOffset = geom.Vector2{X: 0, Y: 72}
	bannerOffset  = geom.Vector2{X: 0, Y: -110}
)

var (
	dotColor    = &color.RGBA{R: 38, G: 43, B: 51, A: 255}
	padColor    = &color.RGBA{R: 57, G: 64, B: 77, A: 255}
	bulletColor = &color.RGBA{R: 255, G: 215, B: 94, A: 255}
	bannerMenu  = &color.RGBA{R: 232, G: 228, B: 218, A: 255}
	bannerWon   = &color.RGBA{R: 60, G: 210, B: 100, A: 255}
	bannerLost  = &color.RGBA{R: 225, G: 72, B: 77, A: 255}
)

// bulletCollider and enemyCollider are validated templates cloned per spawn.
var (
	bulletCollider collision.Collider
	enemyCollider  collision.Collider
)

type bullet struct{}

type enemy struct{}

type game struct {
	Score int
}

// gameEntities holds the singleton entity handles that systems need. It is
// provided as a world resource, so system factories take no parameters.
type gameEntities struct {
	hull, turret, spawner, stats   core.Entity
	camera, score, banner, readout core.Entity
}

type mode string

const (
	modeMenu    mode = "menu"
	modePlaying mode = "playing"
	modeWon     mode = "won"
	modeLost    mode = "lost"
)

func main() {
	if err := run(); err != nil {
		panic(err)
	}
}

func run() error {
	g, err := newGame()
	if err != nil {
		return err
	}
	ebitrun.New().Run(g)
	return nil
}

func newGame() (*castrum.Game, error) {
	machine := state.New[mode]().WithInitial(modeMenu)
	g := castrum.New(
		castrum.WithTitle("your first game"),
		castrum.WithBindings(bindings()),
		castrum.WithFilesystem(files),
		castrum.WithState(machine),
	)

	if err := spawnMusic(g); err != nil {
		return nil, err
	}
	spawnBackdrop(g)
	hull, turret, err := spawnPlayer(g)
	if err != nil {
		return nil, err
	}
	spawner := g.World().NewEntity(gametime.NewTimer(SpawnEvery, true))
	stats := g.World().NewEntity(game{})
	score, banner, readout := spawnHUD(g)

	g.World().InsertResource(gameEntities{
		hull: hull, turret: turret, spawner: spawner, stats: stats,
		camera: g.MainCamera(), score: score, banner: banner, readout: readout,
	})

	configureCamera(g, hull)
	installModeHooks(g, machine, hull, turret, stats)
	registerSystems(g)
	return g, nil
}

func bindings() input.Bindings {
	return input.Bindings{
		"start": []input.Input{
			input.KeyInput{Key: input.KeySpace}.Binding(),
		},
		"move_forward": []input.Input{
			input.KeyInput{Key: input.KeyW}.Binding(),
			input.KeyInput{Key: input.KeyArrowUp}.Binding(),
		},
		"move_backward": []input.Input{
			input.KeyInput{Key: input.KeyS}.Binding(),
			input.KeyInput{Key: input.KeyArrowDown}.Binding(),
		},
		"turn_left": []input.Input{
			input.KeyInput{Key: input.KeyA}.Binding(),
			input.KeyInput{Key: input.KeyArrowLeft}.Binding(),
		},
		"turn_right": []input.Input{
			input.KeyInput{Key: input.KeyD}.Binding(),
			input.KeyInput{Key: input.KeyArrowRight}.Binding(),
		},
		"fire": []input.Input{
			input.MouseButtonInput{Button: input.MouseButtonLeft}.Binding(),
		},
	}
}

func spawnMusic(g *castrum.Game) error {
	music, err := audio.NewPlayer(audio.Track(AssetMusic), audio.Settings{
		Volume: 0.5,
		Bus:    musicBus,
		Loop:   audio.LoopTrack,
		Load:   audio.LoadStream,
	})
	if err != nil {
		return err
	}
	g.World().NewEntity(music)
	return nil
}

func spawnBackdrop(g *castrum.Game) {
	g.World().NewEntity(
		core.Transform{Position: SpawnPos},
		primitive.Rectangle{
			Size:  geom.Vector2{X: PadSize, Y: PadSize},
			Style: sprite.Style{Color: padColor, SortOrder: -1},
		},
	)
	for x := -GridHalf; x <= GridHalf; x += PadSize {
		for y := -GridHalf; y <= GridHalf; y += PadSize {
			g.World().NewEntity(
				core.Transform{Position: SpawnPos.Add(geom.Vector2{X: float64(x), Y: float64(y)})},
				primitive.Ellipse{
					Radii: geom.Vector2{X: dotRadius, Y: dotRadius},
					Style: sprite.Style{Color: dotColor, SortOrder: -2},
				},
			)
		}
	}
}

// spawnPlayer creates the hull and its turret child, plus the validated
// collider templates shared by later spawns.
func spawnPlayer(g *castrum.Game) (hull, turret core.Entity, err error) {
	playerCollider, err := newCollider(TankRadius, playerLayer, enemyLayer)
	if err != nil {
		return hull, turret, err
	}
	if bulletCollider, err = newCollider(BulletRadius, bulletLayer, enemyLayer); err != nil {
		return hull, turret, err
	}
	if enemyCollider, err = newCollider(EnemyRadius, enemyLayer, bulletLayer, playerLayer); err != nil {
		return hull, turret, err
	}

	w := g.World()
	hull = w.NewEntity(
		core.Transform{Position: SpawnPos},
		sprite.Sprite{Asset: AssetHull},
		playerCollider,
	)
	turret = w.NewEntity(
		core.Transform{},
		sprite.Sprite{Asset: AssetTurret, Style: sprite.Style{Layer: 1}},
		gametime.NewTimer(FireCooldown, false),
	)
	turret.AddParent(w, hull, false)
	// A stopped cooldown means the gun is ready.
	turret.Update(w, func(t *gametime.Timer) { t.Running = false })
	return hull, turret, nil
}

func spawnHUD(g *castrum.Game) (score, banner, readout core.Entity) {
	w := g.World()
	readout = w.NewEntity(
		core.Transform{Position: SpawnPos.Add(readoutOffset)},
		text.Text{
			Font: AssetFont, Size: ReadoutSize,
			TextLayout: text.TextLayout{AnchorX: text.AnchorXCenter, AnchorY: text.AnchorYTop},
		},
	)
	banner = w.NewEntity(
		core.Transform{Position: SpawnPos.Add(bannerOffset)},
		text.Text{
			Font: AssetFont, Size: 24, Style: sprite.Style{Layer: 10},
			TextLayout: text.TextLayout{AnchorX: text.AnchorXCenter, AnchorY: text.AnchorYBottom},
		},
	)
	score = w.NewEntity(
		core.Transform{},
		text.Text{
			Font: AssetFont, Size: 20,
			TextLayout: text.TextLayout{AnchorX: text.AnchorXLeft, AnchorY: text.AnchorYTop},
		},
	)
	return score, banner, readout
}

func configureCamera(g *castrum.Game, hull core.Entity) {
	camera := g.MainCamera()
	// Set the camera zoom before the follow system runs.
	camera.Update(g.World(), func(c *core.Transform) {
		c.Scale = geom.Vector2{X: CameraZoom, Y: CameraZoom}
	})
	camera.Update(g.World(), func(c *render.Camera) {
		c.Follow = hull
	})
}

// Gameplay systems live in the "playing" group; the state hooks toggle it,
// so systems never check the mode themselves.
func installModeHooks(g *castrum.Game, machine *state.Machine[mode], hull, turret, stats core.Entity) {
	machine.OnEnter(modeMenu, func(ctx *core.Context) error {
		g.Schedule().SetGroupEnabled("playing", false)
		return nil
	})
	machine.OnEnter(modePlaying, func(ctx *core.Context) error {
		g.Schedule().SetGroupEnabled("playing", true)
		for entity := range core.NewQuery1[enemy](ctx.World).Execute() {
			ctx.Commands.DestroyTree(entity)
		}
		for entity := range core.NewQuery1[bullet](ctx.World).Execute() {
			ctx.Commands.Destroy(entity)
		}
		hull.Update(ctx.World, func(t *core.Transform) {
			t.Position = SpawnPos
			t.Rotation = 0
		})
		turret.Update(ctx.World, func(t *gametime.Timer) { t.Running = false })
		stats.Update(ctx.World, func(s *game) { s.Score = 0 })
		mixer := core.Must(ctx.World.Resource[*audio.Mixer]())
		return mixer.Fade(musicBus, 1, duckOver)
	})
	machine.OnExit(modePlaying, func(ctx *core.Context) error {
		g.Schedule().SetGroupEnabled("playing", false)
		return nil
	})
	for _, result := range []mode{modeWon, modeLost} {
		machine.OnEnter(result, func(ctx *core.Context) error {
			mixer := core.Must(ctx.World.Resource[*audio.Mixer]())
			return mixer.Fade(musicBus, duckTo, duckOver)
		})
	}
}

func registerSystems(g *castrum.Game) {
	s := g.Schedule()
	s.Frame.Prepare.Add(controlsSystem())
	update := s.Tick.Update
	update.System("player.move", moveSystem()).InGroup("playing")
	update.System("player.turret", turretSystem()).InGroup("playing").After("player.move")
	update.System("player.fire", fireSystem()).InGroup("playing").After("player.turret")
	update.System("bullets.move", moveBulletsSystem()).InGroup("playing").After("player.fire")
	update.System("enemy.spawn", spawnSystem()).InGroup("playing").After("player.turret")
	update.System("enemies.move", enemiesSystem()).InGroup("playing").After("enemy.spawn")
	s.Tick.Resolve.System("bullets.hits", bulletHitsSystem()).InGroup("playing").After(collision.SystemName)
	s.Tick.Resolve.System("game.danger", dangerSystem()).InGroup("playing").After("bullets.hits")
	s.Tick.Complete.Add(hudSystem())
}

// --- player ---

func controlsSystem() core.SystemFunc {
	return func(ctx *core.Context) error {
		machine := core.Must(ctx.World.Resource[*state.Machine[mode]]())
		if machine.Is(modePlaying) {
			return nil
		}
		actions := core.Must(ctx.World.Resource[input.Actions]())
		if !actions.Pressed("start") {
			return nil
		}
		return machine.Request(modePlaying)
	}
}

func moveSystem() core.SystemFunc {
	return func(ctx *core.Context) error {
		hull := core.Must(ctx.World.Resource[gameEntities]()).hull
		actions := core.Must(ctx.World.Resource[input.Actions]())
		dt := ctx.DeltaTime.Seconds()
		hull.Update(ctx.World, func(t *core.Transform) {
			facing := geom.Vector2{X: 0, Y: -1}.Rotate(t.Rotation)
			if actions.Held("move_forward") {
				t.Position = t.Position.Add(facing.Mul(Speed * dt))
			}
			if actions.Held("move_backward") {
				t.Position = t.Position.Sub(facing.Mul(Speed * dt))
			}
			if actions.Held("turn_left") {
				t.Rotation -= TurnSpeed * dt
			}
			if actions.Held("turn_right") {
				t.Rotation += TurnSpeed * dt
			}
		})
		return nil
	}
}

func turretSystem() core.SystemFunc {
	return func(ctx *core.Context) error {
		ents := core.Must(ctx.World.Resource[gameEntities]())
		current := core.Must(ctx.World.Resource[*input.Snapshot]())
		cam, _ := ents.camera.Component[render.Camera](ctx.World)
		world, framed := cam.ScreenToWorld(current.Cursor())
		if !framed {
			return nil
		}
		hullPos, hullRot, _ := geom.Transformation2D(hullWorld(ctx)).FromMatrix()
		aim := world.Sub(hullPos)
		ents.turret.Update(ctx.World, func(t *core.Transform) {
			t.Rotation = math.Atan2(aim.X, -aim.Y) - hullRot
		})
		return nil
	}
}

// Pressed is tick-latched, so taps between fixed ticks still fire.
func fireSystem() core.SystemFunc {
	return func(ctx *core.Context) error {
		turret := core.Must(ctx.World.Resource[gameEntities]()).turret
		actions := core.Must(ctx.World.Resource[input.Actions]())
		if !actions.Pressed("fire") {
			return nil
		}
		gun, _ := turret.Component[gametime.Timer](ctx.World)
		if gun.Running {
			return nil
		}
		turretWorld, _ := core.WorldMatrix(ctx.World, turret)
		pos, rot, _ := geom.Transformation2D(turretWorld).FromMatrix()
		tip := pos.Add(geom.Vector2{X: 0, Y: -BarrelLength}.Rotate(rot))
		spawnBullet(&ctx.Commands, tip, rot)
		turret.Update(ctx.World, func(t *gametime.Timer) { t.Restart() })
		_, err := audio.OneShot(ctx.World, audio.Track(AssetSFX), audio.Settings{
			Volume: 1, Pause: audio.PauseContinues,
		})
		return err
	}
}

func spawnBullet(commands *core.Commands, at geom.Vector2, rotation float64) {
	commands.Spawn(
		core.Transform{Position: at, Rotation: rotation},
		primitive.Ellipse{
			Radii: geom.Vector2{X: BulletRadius, Y: BulletRadius},
			Style: sprite.Style{Color: bulletColor},
		},
		bulletCollider,
		bullet{},
	)
}

func moveBulletsSystem() core.SystemFunc {
	var live *core.Query2[core.Transform, bullet]
	return func(ctx *core.Context) error {
		if live == nil {
			live = core.NewQuery2[core.Transform, bullet](ctx.World)
		}
		step := BulletSpeed * ctx.DeltaTime.Seconds()
		for _, row := range live.Execute() {
			row.A.Position = row.A.Position.Add(geom.Vector2{X: 0, Y: -1}.Rotate(row.A.Rotation).Mul(step))
			row.MarkChanged()
		}
		return nil
	}
}

// Process hits from bullets to avoid scoring an enemy that rammed the player.
// Destroy entities after iteration.
func bulletHitsSystem() core.SystemFunc {
	var live *core.Query2[core.Transform, bullet]
	return func(ctx *core.Context) error {
		if live == nil {
			live = core.NewQuery2[core.Transform, bullet](ctx.World)
		}
		ents := core.Must(ctx.World.Resource[gameEntities]())
		center, half := viewCenterHalf(ctx, ents.camera)

		kills := 0
		for ent, row := range live.Execute() {
			contacts, hasContacts := ent.Component[collision.Contacts](ctx.World)
			if hasContacts && len(contacts.Current) > 0 {
				struck := false
				for _, hit := range contacts.Current {
					if _, ok := hit.Other.Component[enemy](ctx.World); !ok {
						continue
					}
					ctx.Commands.DestroyTree(hit.Other)
					kills++
					struck = true
				}
				if struck {
					ctx.Commands.Destroy(ent)
				}
				continue
			}

			if math.Abs(row.A.Position.X-center.X) > half.X+CullMargin ||
				math.Abs(row.A.Position.Y-center.Y) > half.Y+CullMargin {
				ctx.Commands.Destroy(ent)
			}
		}
		if kills == 0 {
			return nil
		}
		ents.stats.Update(ctx.World, func(s *game) { s.Score += kills })
		run, _ := ents.stats.Component[game](ctx.World)
		if run.Score >= WinScore {
			return core.Must(ctx.World.Resource[*state.Machine[mode]]()).Request(modeWon)
		}
		return nil
	}
}

// --- enemies ---

func spawnSystem() core.SystemFunc {
	return func(ctx *core.Context) error {
		ents := core.Must(ctx.World.Resource[gameEntities]())
		run, _ := ents.stats.Component[game](ctx.World)
		interval := max(SpawnEvery-SpawnShave*time.Duration(run.Score), MinSpawnEvery)
		ents.spawner.Update(ctx.World, func(t *gametime.Timer) { t.Duration = interval })

		waves, _ := ents.spawner.Component[gametime.Timer](ctx.World)
		if !waves.JustCompleted(ctx.Tick) {
			return nil
		}

		_, half := viewCenterHalf(ctx, ents.camera)
		angle := rand.Float64() * 2 * math.Pi
		radius := math.Hypot(half.X, half.Y) + CullMargin
		at := hullWorld(ctx).MapPoint(geom.Vector2{}).Add(geom.Vector2{
			X: math.Cos(angle) * radius,
			Y: math.Sin(angle) * radius,
		})
		spawnEnemy(&ctx.Commands, at)
		return nil
	}
}

// spawnEnemyCommand spawns an enemy hull with a turret child in one flush.
type spawnEnemyCommand struct {
	at geom.Vector2
}

func (c spawnEnemyCommand) Apply(w *core.World) {
	hull := w.NewEntity(
		core.Transform{Position: c.at},
		sprite.Sprite{Asset: AssetEnemy},
		enemyCollider,
		enemy{},
	)
	turret := w.NewEntity(
		core.Transform{},
		sprite.Sprite{Asset: AssetEnemyTurret, Style: sprite.Style{Layer: 1}},
	)
	turret.AddParent(w, hull, false)
}

func spawnEnemy(commands *core.Commands, at geom.Vector2) {
	commands.Enqueue(spawnEnemyCommand{at: at})
}

func enemiesSystem() core.SystemFunc {
	var targets *core.Query2[core.Transform, enemy]
	return func(ctx *core.Context) error {
		if targets == nil {
			targets = core.NewQuery2[core.Transform, enemy](ctx.World)
		}
		hullPos := hullWorld(ctx).MapPoint(geom.Vector2{})
		dt := ctx.DeltaTime.Seconds()
		for ent, row := range targets.Execute() {
			t := row.A
			aim := hullPos.Sub(t.Position)
			worldAngle := math.Atan2(aim.X, -aim.Y)
			t.Rotation = worldAngle
			t.Position = t.Position.Add(aim.Normalize().Mul(EnemySpeed * dt))
			row.MarkChanged()
			if children, ok := ent.Component[core.Children](ctx.World); ok {
				for _, child := range children.Entities {
					child.Update(ctx.World, func(ct *core.Transform) {
						ct.Rotation = worldAngle - t.Rotation
					})
				}
			}
		}
		return nil
	}
}

func dangerSystem() core.SystemFunc {
	return func(ctx *core.Context) error {
		hull := core.Must(ctx.World.Resource[gameEntities]()).hull
		contacts, has := hull.Component[collision.Contacts](ctx.World)
		if !has || len(contacts.Current) == 0 {
			return nil
		}
		return core.Must(ctx.World.Resource[*state.Machine[mode]]()).Request(modeLost)
	}
}

// --- HUD ---

func hudSystem() core.SystemFunc {
	return func(ctx *core.Context) error {
		ents := core.Must(ctx.World.Resource[gameEntities]())
		machine := core.Must(ctx.World.Resource[*state.Machine[mode]]())
		center, half := viewCenterHalf(ctx, ents.camera)
		ents.score.Update(ctx.World, func(t *core.Transform) {
			t.Position = center.Sub(half).Add(geom.Vector2{X: 80, Y: 24})
		})

		run, _ := ents.stats.Component[game](ctx.World)
		scoreText := fmt.Sprintf("SCORE %d / %d", run.Score, WinScore)
		if machine.Is(modeWon) || machine.Is(modeLost) {
			scoreText = "SPACE: restart"
		}
		ents.score.Update(ctx.World, func(s *text.Text) { s.Content = scoreText })

		hullPos := hullWorld(ctx).MapPoint(geom.Vector2{})
		ents.banner.Update(ctx.World, func(t *core.Transform) {
			t.Position = hullPos.Add(bannerOffset)
		})
		ents.readout.Update(ctx.World, func(t *core.Transform) {
			t.Position = hullPos.Add(readoutOffset)
		})

		bannerText, bannerColor, show := "", bannerMenu, false
		switch machine.Current() {
		case modeMenu:
			bannerText, bannerColor, show = "PRESS SPACE TO PLAY", bannerMenu, true
		case modeWon:
			bannerText, bannerColor, show = "YOU WIN", bannerWon, true
		case modeLost:
			bannerText, bannerColor, show = "GAME OVER", bannerLost, true
		}
		ents.banner.Update(ctx.World, func(s *text.Text) {
			s.Style.Hidden = !show
			s.Style.Color = bannerColor
			s.Size = BannerSize
			s.Content = bannerText
		})

		gun, _ := ents.turret.Component[gametime.Timer](ctx.World)
		ents.readout.Update(ctx.World, func(s *text.Text) {
			cooling := machine.Is(modePlaying) && gun.Running
			s.Style.Hidden = !cooling
			if cooling {
				s.Content = fmt.Sprintf("reloading %.1fs", (gun.Duration - gun.Elapsed).Seconds())
			}
		})
		return nil
	}
}

// --- shared helpers ---

func hullWorld(ctx *core.Context) core.WorldTransform {
	hull := core.Must(ctx.World.Resource[gameEntities]()).hull
	w, _ := core.WorldMatrix(ctx.World, hull)
	return w
}

func viewCenterHalf(ctx *core.Context, camera core.Entity) (center, half geom.Vector2) {
	cam, _ := camera.Component[render.Camera](ctx.World)
	if rect, ok := cam.VisibleRect(); ok {
		return rect.Center(), rect.Extents()
	}
	t, _ := camera.Component[core.Transform](ctx.World)
	return t.Position, geom.Vector2{}
}

func newCollider(radius float64, layer int, mask ...int) (collision.Collider, error) {
	collider, err := collision.NewCircleCollider(geom.Circle{Radius: radius})
	if err != nil {
		return collision.Collider{}, err
	}
	if collider.Layers, err = collision.Layers(layer); err != nil {
		return collision.Collider{}, err
	}
	collider.Mask, err = collision.Mask(mask...)
	return collider, err
}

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
	AssetMusic  = "audio/boss-fight.ogg"
	AssetSFX    = "audio/cannon-fire.ogg"
	AssetHull   = "sprites/T-34/ww2_top_view_hull4.png"
	AssetTurret = "sprites/T-34/ww2_top_view_turret4.png"
	AssetEnemy  = "sprites/Panzer 4/ww2_top_view_hull2.png"
	AssetFont   = builtin.Font
	ReadoutSize = 18.0
	BannerSize  = 28.0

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

var (
	dotColor    = &color.RGBA{R: 38, G: 43, B: 51, A: 255}
	padColor    = &color.RGBA{R: 57, G: 64, B: 77, A: 255}
	bulletColor = &color.RGBA{R: 255, G: 215, B: 94, A: 255}
	bannerMenu  = &color.RGBA{R: 232, G: 228, B: 218, A: 255}
	bannerWon   = &color.RGBA{R: 60, G: 210, B: 100, A: 255}
	bannerLost  = &color.RGBA{R: 225, G: 72, B: 77, A: 255}
)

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

func newGame() (*castrum.Game, error) {
	machine := state.New[mode]().WithInitial(modeMenu)
	g := castrum.New(
		castrum.WithTitle("your first game"),
		castrum.WithBindings(bindings()),
		castrum.WithFilesystem(files),
		castrum.WithState(machine),
	)

	music, err := audio.NewPlayer(audio.Track(AssetMusic), audio.Settings{
		Volume: 0.5,
		Bus:    musicBus,
		Loop:   audio.LoopTrack,
		Load:   audio.LoadStream,
	})
	if err != nil {
		return nil, err
	}
	g.World().NewEntity(music)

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

	playerCollider, err := newCollider(TankRadius, playerLayer, enemyLayer)
	if err != nil {
		return nil, err
	}
	hull := g.World().NewEntity(
		core.Transform{Position: SpawnPos},
		sprite.Sprite{Asset: AssetHull},
		playerCollider,
	)

	turret := g.World().NewEntity(
		core.Transform{},
		sprite.Sprite{Asset: AssetTurret, Style: sprite.Style{Layer: 1}},
		gametime.NewTimer(FireCooldown, false),
	)
	if err := turret.TryAddParent(g.World(), hull, false); err != nil {
		return nil, err
	}
	// A stopped cooldown means the gun is ready.
	turret.Update(g.World(), func(t *gametime.Timer) { t.Running = false })

	spawner := g.World().NewEntity(gametime.NewTimer(SpawnEvery, true))

	stats := g.World().NewEntity(game{})

	readout := g.World().NewEntity(
		core.Transform{Position: SpawnPos.Add(geom.Vector2{X: 0, Y: 72})},
		text.Text{
			Font: AssetFont, Size: ReadoutSize,
			TextLayout: text.TextLayout{AnchorX: text.AnchorXCenter, AnchorY: text.AnchorYTop},
		},
	)
	banner := g.World().NewEntity(
		core.Transform{Position: SpawnPos},
		text.Text{
			Font: AssetFont, Size: 24, Style: sprite.Style{Layer: 10},
			TextLayout: text.TextLayout{AnchorX: text.AnchorXCenter, AnchorY: text.AnchorYBottom},
		},
	)
	scoreHUD := g.World().NewEntity(
		core.Transform{},
		text.Text{
			Font: AssetFont, Size: 20,
			TextLayout: text.TextLayout{AnchorX: text.AnchorXLeft, AnchorY: text.AnchorYTop},
		},
	)
	if err := g.World().InsertResource(gameEntities{
		hull: hull, turret: turret, spawner: spawner, stats: stats,
		camera: g.MainCamera(), score: scoreHUD, banner: banner, readout: readout,
	}); err != nil {
		return nil, err
	}

	mainCamera := g.MainCamera()
	// Set the camera zoom before the follow system runs.
	mainCamera.Update(g.World(), func(c *core.Transform) {
		c.Scale = geom.Vector2{X: CameraZoom, Y: CameraZoom}
	})
	mainCamera.Update(g.World(), func(c *render.Camera) {
		c.Follow = hull
	})

	// Gameplay systems live in the "playing" group; the state hooks toggle it,
	// so systems never check the mode themselves.
	machine.OnEnter(modeMenu, func(ctx *core.Context) error {
		g.Schedule().SetGroupEnabled("playing", false)
		return nil
	})
	machine.OnEnter(modePlaying, func(ctx *core.Context) error {
		g.Schedule().SetGroupEnabled("playing", true)
		for entity := range core.NewQuery1[enemy](ctx.World).Execute() {
			ctx.Commands.Destroy(entity)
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
		mixer := ctx.World.MustResource[*audio.Mixer]()
		return mixer.Fade(musicBus, 1, duckOver)
	})
	machine.OnExit(modePlaying, func(ctx *core.Context) error {
		g.Schedule().SetGroupEnabled("playing", false)
		return nil
	})
	for _, result := range []mode{modeWon, modeLost} {
		machine.OnEnter(result, func(ctx *core.Context) error {
			mixer := ctx.World.MustResource[*audio.Mixer]()
			return mixer.Fade(musicBus, duckTo, duckOver)
		})
	}

	s := g.Schedule()
	s.Frame.Prepare.Add(controlsSystem())
	update := s.Tick.Update
	update.System("player.move", moveSystem()).InGroup("playing")
	update.System("player.turret", turretSystem()).InGroup("playing").After("player.move")
	update.System("player.fire", fireSystem()).InGroup("playing").After("player.turret")

	update.System("bullets.move", moveBulletsSystem(g.World())).InGroup("playing").After("player.fire")
	update.System("enemy.spawn", spawnSystem()).InGroup("playing").After("player.turret")
	update.System("enemies.move", enemiesSystem(g.World())).InGroup("playing").After("enemy.spawn")
	s.Tick.Resolve.System("bullets.hits", bulletHitsSystem(g.World())).InGroup("playing").After(collision.SystemName)
	s.Tick.Resolve.System("game.danger", dangerSystem()).InGroup("playing").After("bullets.hits")
	s.Tick.Complete.Add(hudSystem())
	return g, nil
}

func controlsSystem() core.SystemFunc {
	return func(ctx *core.Context) error {
		machine := ctx.World.MustResource[*state.Machine[mode]]()
		if machine.Is(modePlaying) {
			return nil
		}
		actions := ctx.World.MustResource[input.Actions]()
		if !actions.Pressed("start") {
			return nil
		}
		return machine.Request(modePlaying)
	}
}

func moveSystem() core.SystemFunc {
	return func(ctx *core.Context) error {
		hull := ctx.World.MustResource[gameEntities]().hull
		actions := ctx.World.MustResource[input.Actions]()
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
		ents := ctx.World.MustResource[gameEntities]()
		turret, hull, camera := ents.turret, ents.hull, ents.camera
		current := ctx.World.MustResource[*input.Snapshot]()
		cam, _ := camera.Component[render.Camera](ctx.World)
		world, framed := cam.ScreenToWorld(current.Cursor())
		if !framed {
			return nil
		}
		hullTransform, _ := hull.Component[core.Transform](ctx.World)
		aim := world.Sub(hullTransform.Position)
		turret.Update(ctx.World, func(t *core.Transform) {
			t.Rotation = math.Atan2(aim.X, -aim.Y) - hullTransform.Rotation
		})
		return nil
	}
}

func hudSystem() core.SystemFunc {
	return func(ctx *core.Context) error {
		ents := ctx.World.MustResource[gameEntities]()
		machine := ctx.World.MustResource[*state.Machine[mode]]()
		stats, camera, hull, turret := ents.stats, ents.camera, ents.hull, ents.turret
		score, banner, readout := ents.score, ents.banner, ents.readout
		run, _ := stats.Component[game](ctx.World)
		center, half := viewCenterHalf(ctx, camera)
		score.Update(ctx.World, func(t *core.Transform) {
			t.Position = center.Sub(half).Add(geom.Vector2{X: 80, Y: 24})
		})
		scoreText := fmt.Sprintf("SCORE %d / %d", run.Score, WinScore)
		if machine.Is(modeWon) || machine.Is(modeLost) {
			scoreText = "SPACE: restart"
		}
		score.Update(ctx.World, func(s *text.Text) { s.Content = scoreText })

		hullTransform, _ := hull.Component[core.Transform](ctx.World)
		banner.Update(ctx.World, func(t *core.Transform) {
			t.Position = hullTransform.Position.Add(geom.Vector2{X: 0, Y: -110})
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
		banner.Update(ctx.World, func(s *text.Text) {
			s.Style.Hidden = !show
			s.Style.Color = bannerColor
			s.Size = BannerSize
			s.Content = bannerText
		})

		gun, _ := turret.Component[gametime.Timer](ctx.World)
		worldTransform, _ := turret.Component[core.WorldTransform](ctx.World)
		readout.Update(ctx.World, func(t *core.Transform) {
			t.Position = worldTransform.MapPoint(geom.Vector2{}).Add(geom.Vector2{X: 0, Y: 72})
		})
		readout.Update(ctx.World, func(s *text.Text) {
			cooling := machine.Is(modePlaying) && gun.Running
			s.Style.Hidden = !cooling
			if cooling {
				s.Content = fmt.Sprintf("reloading %.1fs", (gun.Duration - gun.Elapsed).Seconds())
			}
		})
		return nil
	}
}

func viewCenterHalf(ctx *core.Context, camera core.Entity) (center, half geom.Vector2) {
	cam, _ := camera.Component[render.Camera](ctx.World)
	if rect, ok := cam.VisibleRect(); ok {
		return rect.Center(), rect.Extents()
	}
	t, _ := camera.Component[core.Transform](ctx.World)
	return t.Position, geom.Vector2{}
}

// Pressed is tick-latched, so taps between fixed ticks still fire.
func fireSystem() core.SystemFunc {
	return func(ctx *core.Context) error {
		turret := ctx.World.MustResource[gameEntities]().turret
		actions := ctx.World.MustResource[input.Actions]()
		if !actions.Pressed("fire") {
			return nil
		}
		gun, _ := turret.Component[gametime.Timer](ctx.World)
		if gun.Running {
			return nil
		}
		worldTransform, _ := turret.Component[core.WorldTransform](ctx.World)
		_, rotation, _ := geom.Transformation2D(worldTransform).FromMatrix()
		tip := worldTransform.MapPoint(geom.Vector2{X: 0, Y: -BarrelLength})
		if err := spawnBullet(&ctx.Commands, tip, rotation); err != nil {
			return err
		}
		turret.Update(ctx.World, func(t *gametime.Timer) { t.Restart() })
		_, err := audio.OneShot(ctx.World, audio.Track(AssetSFX), audio.Settings{
			Volume: 1, Pause: audio.PauseContinues,
		})
		return err
	}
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

func spawnBullet(commands *core.Commands, at geom.Vector2, rotation float64) error {
	collider, err := newCollider(BulletRadius, bulletLayer, enemyLayer)
	if err != nil {
		return err
	}
	commands.Spawn(
		core.Transform{Position: at, Rotation: rotation, Scale: geom.Vector2{X: 1, Y: 1}},
		primitive.Ellipse{
			Radii: geom.Vector2{X: BulletRadius, Y: BulletRadius},
			Style: sprite.Style{Color: bulletColor},
		},
		collider,
		bullet{},
	)
	return nil
}

func moveBulletsSystem(w *core.World) core.SystemFunc {
	live := core.NewQuery2[core.Transform, bullet](w)
	return func(ctx *core.Context) error {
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
func bulletHitsSystem(w *core.World) core.SystemFunc {
	live := core.NewQuery2[core.Transform, bullet](w)
	return func(ctx *core.Context) error {
		ents := ctx.World.MustResource[gameEntities]()
		camera, stats := ents.camera, ents.stats
		center, half := viewCenterHalf(ctx, camera)

		kills := 0
		for ent, row := range live.Execute() {
			contacts, hasContacts := ent.Component[collision.Contacts](ctx.World)
			if hasContacts && len(contacts.Current) > 0 {
				struck := false
				for _, hit := range contacts.Current {
					if _, ok := hit.Other.Component[enemy](ctx.World); !ok {
						continue
					}
					ctx.Commands.Destroy(hit.Other)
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
		stats.Update(ctx.World, func(s *game) { s.Score += kills })
		run, _ := stats.Component[game](ctx.World)
		if run.Score >= WinScore {
			return ctx.World.MustResource[*state.Machine[mode]]().Request(modeWon)
		}
		return nil
	}
}

func spawnSystem() core.SystemFunc {
	return func(ctx *core.Context) error {
		ents := ctx.World.MustResource[gameEntities]()
		spawner, hull, camera, stats := ents.spawner, ents.hull, ents.camera, ents.stats
		run, _ := stats.Component[game](ctx.World)
		interval := max(SpawnEvery-SpawnShave*time.Duration(run.Score), MinSpawnEvery)
		spawner.Update(ctx.World, func(t *gametime.Timer) { t.Duration = interval })

		waves, _ := spawner.Component[gametime.Timer](ctx.World)
		if !waves.JustCompleted(ctx.Tick) {
			return nil
		}

		hullTransform, _ := hull.Component[core.Transform](ctx.World)
		_, half := viewCenterHalf(ctx, camera)
		angle := rand.Float64() * 2 * math.Pi
		radius := math.Hypot(half.X, half.Y) + CullMargin
		at := hullTransform.Position.Add(geom.Vector2{
			X: math.Cos(angle) * radius,
			Y: math.Sin(angle) * radius,
		})
		return spawnEnemy(&ctx.Commands, at)
	}
}

// Enemies use one hull; separate turrets require entity hierarchies.
func spawnEnemy(commands *core.Commands, at geom.Vector2) error {
	collider, err := newCollider(EnemyRadius, enemyLayer, bulletLayer, playerLayer)
	if err != nil {
		return err
	}
	commands.Spawn(
		core.Transform{Position: at, Scale: geom.Vector2{X: 1, Y: 1}},
		sprite.Sprite{Asset: AssetEnemy},
		collider,
		enemy{},
	)
	return nil
}

func enemiesSystem(w *core.World) core.SystemFunc {
	targets := core.NewQuery2[core.Transform, enemy](w)
	return func(ctx *core.Context) error {
		hull := ctx.World.MustResource[gameEntities]().hull
		hullTransform, _ := hull.Component[core.Transform](ctx.World)
		dt := ctx.DeltaTime.Seconds()
		for _, row := range targets.Execute() {
			t := row.A
			aim := hullTransform.Position.Sub(t.Position)
			t.Rotation = math.Atan2(aim.X, -aim.Y)
			t.Position = t.Position.Add(aim.Normalize().Mul(EnemySpeed * dt))
			row.MarkChanged()
		}
		return nil
	}
}

func dangerSystem() core.SystemFunc {
	return func(ctx *core.Context) error {
		hull := ctx.World.MustResource[gameEntities]().hull
		contacts, has := hull.Component[collision.Contacts](ctx.World)
		if !has || len(contacts.Current) == 0 {
			return nil
		}
		return ctx.World.MustResource[*state.Machine[mode]]().Request(modeLost)
	}
}

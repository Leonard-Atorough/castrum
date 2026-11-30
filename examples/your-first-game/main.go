// Command your-first-game is the companion program to the getting-started
// tutorial. Drive the tank with the keyboard, aim with the mouse, and survive
// waves of Panzers that spawn ever faster as the score rises. Destroy 100
// enemies to win; letting one reach the tank ends the run. SPACE starts a
// run from the menu and restarts from the result screen.
//
// Run from this directory:
//
//	go run .
package main

import (
	"embed"
	"errors"
	"fmt"
	"image/color"
	"math"
	"math/rand/v2"
	"time"

	"github.com/Leonard-Atorough/castrum"
	"github.com/Leonard-Atorough/castrum/asset"
	"github.com/Leonard-Atorough/castrum/audio"
	"github.com/Leonard-Atorough/castrum/builtin"
	"github.com/Leonard-Atorough/castrum/collision"
	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/ebitrun"
	"github.com/Leonard-Atorough/castrum/gametime"
	"github.com/Leonard-Atorough/castrum/geom"
	"github.com/Leonard-Atorough/castrum/input"
	"github.com/Leonard-Atorough/castrum/render"
	"github.com/Leonard-Atorough/castrum/sprite"
	"github.com/Leonard-Atorough/castrum/state"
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

	// The pad marks home; the dot grid gives camera motion a reference.
	PadSize   = 160  // world units per side
	GridHalf  = 2400 // world units of grid in each direction from spawn
	dotRadius = 2.5  // world units

	CameraZoom = 1.5

	FireCooldown = 750 * time.Millisecond
	BarrelLength = 64  // turret center to muzzle, world units
	BulletSpeed  = 800 // world units per second
	BulletRadius = 4   // world units
	CullMargin   = 100 // world units past the view a bullet may fly

	// Collision masks let bullets hit enemies and enemies hit bullets
	// or the player, while excluding other pairs.
	bulletLayer = 1
	enemyLayer  = 2
	playerLayer = 3

	// The hit circle matches the visible hull, not its larger texture.
	TankRadius = 16 // world units, the hull's hit circle

	// Enemies move slower than the tank, so retreating opens distance.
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
	g, _, err := newGame()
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

func newGame() (*castrum.Game, *state.Machine[mode], error) {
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
		return nil, nil, err
	}
	if _, err := g.World().NewEntity(music); err != nil {
		return nil, nil, err
	}

	if _, err := g.World().NewEntity(
		core.Transform{Position: SpawnPos},
		sprite.Primitive{
			Shape: sprite.ShapeRect, Rect: geom.Vector2{X: PadSize, Y: PadSize},
			Style: sprite.Style{Color: padColor, SortOrder: -1},
		},
	); err != nil {
		return nil, nil, err
	}
	for x := -GridHalf; x <= GridHalf; x += PadSize {
		for y := -GridHalf; y <= GridHalf; y += PadSize {
			if _, err := g.World().NewEntity(
				core.Transform{Position: SpawnPos.Add(geom.Vector2{X: float64(x), Y: float64(y)})},
				sprite.Primitive{
					Shape: sprite.ShapeCircle, Radii: geom.Vector2{X: dotRadius, Y: dotRadius},
					Style: sprite.Style{Color: dotColor, SortOrder: -2},
				},
			); err != nil {
				return nil, nil, err
			}
		}
	}

	playerCollider, err := newCollider(TankRadius, playerLayer, enemyLayer)
	if err != nil {
		return nil, nil, err
	}
	hull, err := g.World().NewEntity(
		core.Transform{Position: SpawnPos},
		sprite.Sprite{Asset: AssetHull},
		playerCollider,
	)
	if err != nil {
		return nil, nil, err
	}

	turret, err := g.World().NewEntity(
		core.Transform{Position: SpawnPos},
		sprite.Sprite{Asset: AssetTurret, Style: sprite.Style{Layer: 1}},
		gametime.NewTimer(FireCooldown, false),
	)
	if err != nil {
		return nil, nil, err
	}
	// A stopped timer means the gun is ready to fire.
	if err := turret.Update(g.World(), func(t *gametime.Timer) { t.Running = false }); err != nil {
		return nil, nil, err
	}

	spawner, err := g.World().NewEntity(gametime.NewTimer(SpawnEvery, true))
	if err != nil {
		return nil, nil, err
	}

	stats, err := g.World().NewEntity(game{})
	if err != nil {
		return nil, nil, err
	}

	readout, err := g.World().NewEntity(
		core.Transform{Position: SpawnPos.Add(geom.Vector2{X: 0, Y: 72})},
		sprite.Text{Asset: AssetFont, TextSize: ReadoutSize},
	)
	if err != nil {
		return nil, nil, err
	}
	banner, err := g.World().NewEntity(
		core.Transform{Position: SpawnPos},
		sprite.Text{Asset: AssetFont, TextSize: 24, Style: sprite.Style{Layer: 10}},
	)
	if err != nil {
		return nil, nil, err
	}
	scoreHUD, err := g.World().NewEntity(
		core.Transform{},
		sprite.Text{Asset: AssetFont, TextSize: 20},
	)
	if err != nil {
		return nil, nil, err
	}

	// Missing assets fail here, before the first frame.
	loader := g.World().MustResource[*asset.Loader]()
	if _, err := loader.Load[asset.TextureData](AssetHull); err != nil {
		return nil, nil, err
	}
	if _, err := loader.Load[asset.TextureData](AssetTurret); err != nil {
		return nil, nil, err
	}
	if _, err := loader.Load[asset.TextureData](AssetEnemy); err != nil {
		return nil, nil, err
	}
	if err := builtin.Register(loader); err != nil {
		return nil, nil, err
	}

	// Set the camera zoom before the follow system runs.
	if err := g.MainCamera().Update(g.World(), func(c *core.Transform) {
		c.Scale = geom.Vector2{X: CameraZoom, Y: CameraZoom}
	}); err != nil {
		return nil, nil, err
	}

	machine.OnEnter(modePlaying, func(ctx *core.Context) error {
		if err := clearField(ctx.World); err != nil {
			return err
		}
		if err := hull.Update(ctx.World, func(t *core.Transform) {
			t.Position = SpawnPos
			t.Rotation = 0
		}); err != nil {
			return err
		}
		if err := turret.Update(ctx.World, func(t *gametime.Timer) { t.Running = false }); err != nil {
			return err
		}
		if err := stats.Update(ctx.World, func(s *game) { s.Score = 0 }); err != nil {
			return err
		}
		mixer := ctx.World.MustResource[*audio.Mixer]()
		return mixer.Fade(musicBus, 1, duckOver)
	})
	for _, result := range []mode{modeWon, modeLost} {
		machine.OnEnter(result, func(ctx *core.Context) error {
			mixer := ctx.World.MustResource[*audio.Mixer]()
			return mixer.Fade(musicBus, duckTo, duckOver)
		})
	}

	if err := g.AddSystem(core.PhaseFrame, "mode.controls", controlsSystem(machine)); err != nil {
		return nil, nil, err
	}
	if err := g.AddSystem(core.PhaseFixed, "player.hull.move", moveSystem(machine, hull)); err != nil {
		return nil, nil, err
	}
	if err := g.AddSystem(core.PhaseFixed, "player.turret", turretSystem(machine, turret, hull)); err != nil {
		return nil, nil, err
	}
	// The renderer interpolates the camera between fixed ticks, so the
	// follow system only records the tank's position.
	if err := g.AddSystem(core.PhaseFixed, "camera.follow", cameraSystem(g.MainCamera(), hull)); err != nil {
		return nil, nil, err
	}
	// The HUD runs after camera.follow so the score sits at the updated
	// top-left of the view.
	if err := g.AddSystem(core.PhaseFixed, "hud", hudSystem(
		machine, stats, g.MainCamera(), hull, turret, scoreHUD, banner, readout,
	)); err != nil {
		return nil, nil, err
	}
	if err := g.AddSystem(core.PhaseFixed, "player.fire", fireSystem(machine, turret)); err != nil {
		return nil, nil, err
	}
	if err := g.AddSystem(core.PhaseFixed, "bullets", bulletsSystem(machine, g.MainCamera(), stats)); err != nil {
		return nil, nil, err
	}
	if err := g.AddSystem(core.PhaseFixed, "enemy.spawn", spawnSystem(machine, spawner, hull, g.MainCamera(), stats)); err != nil {
		return nil, nil, err
	}
	if err := g.AddSystem(core.PhaseFixed, "enemies", enemiesSystem(machine, hull)); err != nil {
		return nil, nil, err
	}
	if err := g.AddSystem(core.PhaseFixed, "game.danger", dangerSystem(machine, hull)); err != nil {
		return nil, nil, err
	}
	// Audio codecs are registered when the runner binds, so audio loads
	// at startup, before the first frame but after construction. Without
	// a runner there are no codecs and no playback, so the load waits.
	if err := g.AddSystem(core.PhaseStartup, "load audio", func(ctx *core.Context) error {
		backend, err := ctx.World.Resource[*audio.Backend]()
		if err != nil {
			return err
		}
		if backend.Controller() == nil {
			return nil
		}
		_, err = ctx.World.MustResource[*asset.Loader]().Load[asset.AudioData](AssetSFX)
		return err
	}); err != nil {
		return nil, nil, err
	}
	return g, machine, nil
}

func controlsSystem(machine *state.Machine[mode]) core.SystemFunc {
	return func(ctx *core.Context) error {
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

func clearField(world *core.World) error {
	for _, query := range []*core.Query{
		core.NewQuery(world).With(enemy{}),
		core.NewQuery(world).With(bullet{}),
	} {
		var doomed []core.Entity
		for e := range query.Execute() {
			doomed = append(doomed, e.Entity())
		}
		if err := world.DestroyEntities(doomed); err != nil {
			return err
		}
	}
	return nil
}

func moveSystem(machine *state.Machine[mode], hull core.Entity) core.SystemFunc {
	return func(ctx *core.Context) error {
		if !machine.Is(modePlaying) {
			return nil
		}
		actions := ctx.World.MustResource[input.Actions]()
		dt := ctx.DeltaTime.Seconds()
		return hull.Update(ctx.World, func(t *core.Transform) {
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
	}
}

func turretSystem(machine *state.Machine[mode], turret, hull core.Entity) core.SystemFunc {
	return func(ctx *core.Context) error {
		if !machine.Is(modePlaying) {
			return nil
		}
		current := ctx.World.MustResource[*input.Snapshot]()
		view, err := ctx.World.Resource[*render.CameraView]()
		if errors.Is(err, core.ErrResourceNotRegistered) {
			return nil
		}
		if err != nil {
			return err
		}
		hullTransform, _ := hull.Component[core.Transform](ctx.World)
		win, err := ctx.World.Resource[render.Window]()
		if err != nil {
			return err
		}
		vp := win.Viewport()
		aim := view.ScreenToWorld(current.Cursor(), vp.LogicalWidth, vp.LogicalHeight).
			Sub(hullTransform.Position)
		return turret.Update(ctx.World, func(t *core.Transform) {
			t.Position = hullTransform.Position
			t.Rotation = math.Atan2(aim.X, -aim.Y)
		})
	}
}

func cameraSystem(camera, hull core.Entity) core.SystemFunc {
	return func(ctx *core.Context) error {
		hullTransform, _ := hull.Component[core.Transform](ctx.World)
		return camera.Update(ctx.World, func(t *core.Transform) {
			t.Position = hullTransform.Position
		})
	}
}

func hudSystem(machine *state.Machine[mode], stats, camera, hull, turret, score, banner, readout core.Entity) core.SystemFunc {
	return func(ctx *core.Context) error {
		run, _ := stats.Component[game](ctx.World)
		half, err := viewHalf(ctx, camera)
		if err != nil {
			return err
		}
		cameraTransform, _ := camera.Component[core.Transform](ctx.World)
		if err := score.Update(ctx.World, func(t *core.Transform) {
			t.Position = cameraTransform.Position.Sub(half).Add(geom.Vector2{X: 80, Y: 24})
		}); err != nil {
			return err
		}
		scoreText := fmt.Sprintf("SCORE %d / %d", run.Score, WinScore)
		if machine.Is(modeWon) || machine.Is(modeLost) {
			scoreText = "SPACE: restart"
		}
		if err := score.Update(ctx.World, func(s *sprite.Text) { s.Text = scoreText }); err != nil {
			return err
		}

		hullTransform, _ := hull.Component[core.Transform](ctx.World)
		if err := banner.Update(ctx.World, func(t *core.Transform) {
			t.Position = hullTransform.Position.Add(geom.Vector2{X: 0, Y: -110})
		}); err != nil {
			return err
		}
		bannerText, bannerColor, show := "", bannerMenu, false
		switch machine.Current() {
		case modeMenu:
			bannerText, bannerColor, show = "PRESS SPACE TO PLAY", bannerMenu, true
		case modeWon:
			bannerText, bannerColor, show = "YOU WIN", bannerWon, true
		case modeLost:
			bannerText, bannerColor, show = "GAME OVER", bannerLost, true
		}
		if err := banner.Update(ctx.World, func(s *sprite.Text) {
			s.Style.Hidden = !show
			s.Style.Color = bannerColor
			s.TextSize = BannerSize
			s.Text = bannerText
		}); err != nil {
			return err
		}

		gun, _ := turret.Component[gametime.Timer](ctx.World)
		turretTransform, _ := turret.Component[core.Transform](ctx.World)
		if err := readout.Update(ctx.World, func(t *core.Transform) {
			t.Position = turretTransform.Position.Add(geom.Vector2{X: 0, Y: 72})
		}); err != nil {
			return err
		}
		return readout.Update(ctx.World, func(s *sprite.Text) {
			cooling := machine.Is(modePlaying) && gun.Running
			s.Style.Hidden = !cooling
			if cooling {
				s.Text = fmt.Sprintf("reloading %.1fs", (gun.Duration - gun.Elapsed).Seconds())
			}
		})
	}
}

// viewHalf returns half the camera's visible extent in world units. It
// reports zero before a runner registers the window resource.
func viewHalf(ctx *core.Context, camera core.Entity) (geom.Vector2, error) {
	cameraTransform, _ := camera.Component[core.Transform](ctx.World)
	win, err := ctx.World.Resource[render.Window]()
	if errors.Is(err, core.ErrResourceNotRegistered) {
		return geom.Vector2{}, nil
	}
	if err != nil {
		return geom.Vector2{}, err
	}
	half := win.Viewport().Center()
	return geom.Vector2{
		X: half.X / cameraTransform.Scale.X,
		Y: half.Y / cameraTransform.Scale.Y,
	}, nil
}

// Pressed is tick-latched, so taps between fixed ticks still fire.
func fireSystem(machine *state.Machine[mode], turret core.Entity) core.SystemFunc {
	return func(ctx *core.Context) error {
		if !machine.Is(modePlaying) {
			return nil
		}
		actions := ctx.World.MustResource[input.Actions]()
		if !actions.Pressed("fire") {
			return nil
		}
		gun, _ := turret.Component[gametime.Timer](ctx.World)
		if gun.Running {
			return nil
		}
		transform, _ := turret.Component[core.Transform](ctx.World)
		tip := transform.Position.Add(geom.Vector2{X: 0, Y: -BarrelLength}.Rotate(transform.Rotation))
		if _, err := spawnBullet(ctx.World, tip, transform.Rotation); err != nil {
			return err
		}
		if err := turret.Update(ctx.World, func(t *gametime.Timer) { t.Restart() }); err != nil {
			return err
		}
		_, err := audio.OneShot(ctx.World, audio.Track(AssetSFX), audio.Settings{
			Volume: 1, Pause: audio.PauseContinues,
		})
		return err
	}
}

func newCollider(radius float64, layer int, mask ...int) (collision.Collider, error) {
	collider, err := collision.NewCollider(collision.Circle{Radius: radius})
	if err != nil {
		return collision.Collider{}, err
	}
	if collider.Layers, err = collision.Layers(layer); err != nil {
		return collision.Collider{}, err
	}
	collider.Mask, err = collision.Mask(mask...)
	return collider, err
}

func spawnBullet(world *core.World, at geom.Vector2, rotation float64) (core.Entity, error) {
	collider, err := newCollider(BulletRadius, bulletLayer, enemyLayer)
	if err != nil {
		return core.Entity{}, err
	}
	return world.NewEntity(
		core.Transform{Position: at, Rotation: rotation, Scale: geom.Vector2{X: 1, Y: 1}},
		sprite.Primitive{
			Shape: sprite.ShapeCircle, Radii: geom.Vector2{X: BulletRadius, Y: BulletRadius},
			Style: sprite.Style{Color: bulletColor},
		},
		collider,
		bullet{},
	)
}

// bulletsSystem moves projectiles and destroys them on impact or beyond the
// camera view. Hits are processed from the bullet side: an enemy's contacts
// also include the player, and scoring those would reward a ramming enemy.
// Structural changes are collected during the pass and applied after it.
func bulletsSystem(machine *state.Machine[mode], camera, stats core.Entity) core.SystemFunc {
	var live *core.Query
	return func(ctx *core.Context) error {
		if live == nil {
			live = core.NewQuery(ctx.World).With(core.Transform{}, bullet{})
		}
		if !machine.Is(modePlaying) {
			return nil
		}
		dt := ctx.DeltaTime.Seconds()
		half, err := viewHalf(ctx, camera)
		if err != nil {
			return err
		}
		cameraTransform, _ := camera.Component[core.Transform](ctx.World)

		var dead []core.Entity
		kills := 0
		for e := range live.Execute() {
			contacts, hasContacts := e.Entity().Component[collision.Contacts](ctx.World)
			if hasContacts && len(contacts.Current) > 0 {
				struck := false
				for _, hit := range contacts.Current {
					if _, ok := hit.Other.Component[enemy](ctx.World); !ok {
						continue
					}
					dead = append(dead, hit.Other)
					kills++
					struck = true
				}
				if struck {
					dead = append(dead, e.Entity())
				}
				continue
			}

			e.Update(func(t *core.Transform) {
				t.Position = t.Position.Add(geom.Vector2{X: 0, Y: -1}.Rotate(t.Rotation).Mul(BulletSpeed * dt))
			})

			p, _ := e.Component[core.Transform]()
			if math.Abs(p.Position.X-cameraTransform.Position.X) > half.X+CullMargin ||
				math.Abs(p.Position.Y-cameraTransform.Position.Y) > half.Y+CullMargin {
				dead = append(dead, e.Entity())
			}
		}
		if err := ctx.World.DestroyEntities(dead); err != nil {
			return err
		}
		if kills == 0 {
			return nil
		}
		if err := stats.Update(ctx.World, func(s *game) { s.Score += kills }); err != nil {
			return err
		}
		run, _ := stats.Component[game](ctx.World)
		if run.Score >= WinScore {
			return machine.Request(modeWon)
		}
		return nil
	}
}

func spawnSystem(machine *state.Machine[mode], spawner, hull, camera, stats core.Entity) core.SystemFunc {
	return func(ctx *core.Context) error {
		if !machine.Is(modePlaying) {
			return nil
		}
		run, _ := stats.Component[game](ctx.World)
		interval := max(SpawnEvery-SpawnShave*time.Duration(run.Score), MinSpawnEvery)
		if err := spawner.Update(ctx.World, func(t *gametime.Timer) { t.Duration = interval }); err != nil {
			return err
		}

		waves, _ := spawner.Component[gametime.Timer](ctx.World)
		if !waves.JustCompleted(ctx.Tick) {
			return nil
		}

		hullTransform, _ := hull.Component[core.Transform](ctx.World)
		half, err := viewHalf(ctx, camera)
		if err != nil {
			return err
		}
		angle := rand.Float64() * 2 * math.Pi
		radius := math.Hypot(half.X, half.Y) + CullMargin
		at := hullTransform.Position.Add(geom.Vector2{
			X: math.Cos(angle) * radius,
			Y: math.Sin(angle) * radius,
		})
		_, err = spawnEnemy(ctx.World, at)
		return err
	}
}

// Each enemy is a single hull entity; a separate turret would require
// entity hierarchies.
func spawnEnemy(world *core.World, at geom.Vector2) (core.Entity, error) {
	collider, err := newCollider(EnemyRadius, enemyLayer, bulletLayer, playerLayer)
	if err != nil {
		return core.Entity{}, err
	}
	return world.NewEntity(
		core.Transform{Position: at, Scale: geom.Vector2{X: 1, Y: 1}},
		sprite.Sprite{Asset: AssetEnemy},
		collider,
		enemy{},
	)
}

func enemiesSystem(machine *state.Machine[mode], hull core.Entity) core.SystemFunc {
	var targets *core.Query
	return func(ctx *core.Context) error {
		if targets == nil {
			targets = core.NewQuery(ctx.World).With(core.Transform{}, enemy{})
		}
		if !machine.Is(modePlaying) {
			return nil
		}
		hullTransform, _ := hull.Component[core.Transform](ctx.World)
		dt := ctx.DeltaTime.Seconds()
		for e := range targets.Execute() {
			e.Update(func(t *core.Transform) {
				aim := hullTransform.Position.Sub(t.Position)
				t.Rotation = math.Atan2(aim.X, -aim.Y)
				t.Position = t.Position.Add(aim.Normalize().Mul(EnemySpeed * dt))
			})
		}
		return nil
	}
}

func dangerSystem(machine *state.Machine[mode], hull core.Entity) core.SystemFunc {
	return func(ctx *core.Context) error {
		if !machine.Is(modePlaying) {
			return nil
		}
		contacts, has := hull.Component[collision.Contacts](ctx.World)
		if !has || len(contacts.Current) == 0 {
			return nil
		}
		return machine.Request(modeLost)
	}
}

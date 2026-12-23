// Command spatial demonstrates listener-relative playback with named attenuation curves.
// Run with go run .
package main

import (
	"image/color"

	"github.com/Leonard-Atorough/castrum"
	"github.com/Leonard-Atorough/castrum/audio"
	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/debug"
	"github.com/Leonard-Atorough/castrum/ebitrun"
	audioassets "github.com/Leonard-Atorough/castrum/examples/audio"
	"github.com/Leonard-Atorough/castrum/geom"
	"github.com/Leonard-Atorough/castrum/input"
	"github.com/Leonard-Atorough/castrum/primitive"
	"github.com/Leonard-Atorough/castrum/sprite"
)

const (
	moveSpeed   = 200
	sourceRange = 800
)

var attenuationCurves = []struct {
	key  input.Key
	name string
}{
	{input.Key1, "linear"},
	{input.Key2, "easeInQuad"},
	{input.Key3, "easeInOutCubic"},
}

func main() {
	if err := run(); err != nil {
		panic(err)
	}
}

func run() error {
	bindings := input.Bindings{
		"move_x": {
			input.KeyPairInput{Negative: input.KeyA, Positive: input.KeyD}.Binding(),
			input.KeyPairInput{Negative: input.KeyArrowLeft, Positive: input.KeyArrowRight}.Binding(),
		},
		"move_y": {
			input.KeyPairInput{Negative: input.KeyW, Positive: input.KeyS}.Binding(),
			input.KeyPairInput{Negative: input.KeyArrowUp, Positive: input.KeyArrowDown}.Binding(),
		},
	}
	g := castrum.New(
		castrum.WithTitle("castrum - spatial audio"),
		castrum.WithFilesystem(audioassets.Files),
		castrum.WithBindings(bindings),
	)

	start := geom.Vector2{X: -200}
	listenerEntity := g.World().NewEntity(
		core.Transform{Position: start},
		primitive.Ellipse{
			Radii: geom.Vector2{X: 20, Y: 20},
			Style: sprite.Style{Color: &color.RGBA{G: 200, B: 255, A: 255}},
		},
	)
	listener := core.Must(g.World().Resource[*audio.Listener]())
	listener.Range = sourceRange
	listener.Enabled = true
	listener.Mode = audio.FixedPosition
	listener.Position = start

	source, err := audio.NewPlayer(audio.Track(audioassets.Stage1), audio.Settings{
		Volume: 1, Spatial: true, Load: audio.LoadStream,
		Loop: audio.LoopTrack, Attenuation: attenuationCurves[0].name,
	})
	if err != nil {
		return err
	}
	sourceEntity := g.World().NewEntity(
		source,
		core.Transform{},
		primitive.Rectangle{
			Size:  geom.Vector2{X: 80, Y: 80},
			Style: sprite.Style{Color: &color.RGBA{R: 220, G: 100, A: 255}},
		},
	)

	panel := core.Must(g.World().Resource[*debug.Panel]())
	panel.Status("controls", "WASD/arrows: move the listener   1/2/3: attenuation curve   SPACE: spatial one-shot")
	g.Schedule().Tick.Update.Add(listenerSystem(listener, listenerEntity, sourceEntity))
	ebitrun.New(ebitrun.WithDebugOverlay()).Run(g)
	return nil
}

func listenerSystem(l *audio.Listener, listenerEntity, sourceEntity core.Entity) core.SystemFunc {
	return func(ctx *core.Context) error {
		actions := core.Must(ctx.World.Resource[input.Actions]())
		dir := geom.Vector2{X: actions.Axis("move_x"), Y: actions.Axis("move_y")}
		if !dir.IsZero() {
			dir = dir.Normalize()
		}
		var position geom.Vector2
		listenerEntity.Update(ctx.World, func(t *core.Transform) {
			t.Position = t.Position.Add(dir.Mul(moveSpeed * ctx.DeltaTime.Seconds()))
			position = t.Position
		})
		l.Position = position

		current := core.Must(ctx.World.Resource[*input.Snapshot]())
		for _, curve := range attenuationCurves {
			if !current.KeyPressed(curve.key) {
				continue
			}
			sourceEntity.Update(ctx.World, func(p *audio.Player) {
				p.Settings.Attenuation = curve.name
			})
			panel := core.Must(ctx.World.Resource[*debug.Panel]())
			panel.Status("attenuation", "attenuation: "+curve.name)
		}
		if current.KeyPressed(input.KeySpace) {
			if _, err := audio.OneShotAt(ctx.World, audio.Track(audioassets.Hit00),
				audio.Settings{Volume: 1, Spatial: true}, l.Position); err != nil {
				return err
			}
		}
		return nil
	}
}

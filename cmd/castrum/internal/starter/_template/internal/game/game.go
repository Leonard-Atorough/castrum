// Package game defines the starter game's world and systems.
package game

import (
	"image/color"
	"math"

	"github.com/Leonard-Atorough/castrum"
	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/geom"
	"github.com/Leonard-Atorough/castrum/input"
	"github.com/Leonard-Atorough/castrum/primitive"
	"github.com/Leonard-Atorough/castrum/sprite"
)

const playerSpeed = 240

// New creates the game world and registers the player's movement system.
func New() *castrum.Game {
	bindings := input.Bindings{
		"move_x": []input.Input{
			input.KeyPairInput{Negative: input.KeyA, Positive: input.KeyD}.Binding(),
		},
		"move_y": []input.Input{
			input.KeyPairInput{Negative: input.KeyW, Positive: input.KeyS}.Binding(),
		},
	}

	g := castrum.New(
		castrum.WithTitle("My Game"),
		castrum.WithBindings(bindings),
	)

	player := g.World().NewEntity(
		core.Transform{},
		primitive.Rectangle{Size: geom.Vector2{X: 48, Y: 48},
			Style: sprite.Style{Color: &color.RGBA{R: 80, G: 180, B: 240, A: 255}}},
	)

	g.Schedule().Tick.Update.Add(func(ctx *core.Context) error {
		actions := core.Must(ctx.World.Resource[input.Actions]())
		moveX := actions.Axis("move_x")
		moveY := actions.Axis("move_y")
		length := math.Hypot(moveX, moveY)
		if length > 1 {
			moveX /= length
			moveY /= length
		}
		if moveX == 0 && moveY == 0 {
			return nil
		}

		distance := playerSpeed * ctx.DeltaTime.Seconds()
		player.Update(ctx.World, func(t *core.Transform) {
			t.Position.X += moveX * distance
			t.Position.Y += moveY * distance
		})
		return nil
	})

	return g
}

// Command wander moves a sheet-backed sprite between random screen points.
//
// Run with go run .
package main

import (
	"embed"
	"math/rand"

	"github.com/Leonard-Atorough/castrum"
	"github.com/Leonard-Atorough/castrum/asset"
	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/ebitrun"
	"github.com/Leonard-Atorough/castrum/geom"
	spr "github.com/Leonard-Atorough/castrum/sprite"
)

//go:embed Dungeon_Character_2.png char.sheet.json
var files embed.FS

const (
	sheet  = "char.sheet.json"
	region = "char_0"
	speed  = 120 // world units per second

	screenW, screenH = 1280, 720
)

func main() {
	if err := run(); err != nil {
		panic(err)
	}
}

func run() error {
	g := castrum.New(castrum.WithTitle("castrum — wander"), castrum.WithFilesystem(files))

	sheetDoc, err := g.World().MustResource[*asset.Loader]().Load[asset.Sheet](sheet)
	if err != nil {
		return err
	}
	if _, err := sheetDoc.Region(region); err != nil {
		return err
	}

	camera := g.MainCamera()
	if err := camera.Update(g.World(), func(t *core.Transform) {
		t.Position = geom.Vector2{X: screenW / 2, Y: screenH / 2}
	}); err != nil {
		return err
	}

	sprite, err := g.World().NewEntity(
		spr.Sprite{Asset: sheet, Region: region},
		core.Transform{
			Position: geom.Vector2{X: screenW / 2, Y: screenH / 2},
			Scale:    geom.Vector2{X: 4, Y: 4},
		},
	)
	if err != nil {
		return err
	}

	// Fixed-tick movement is interpolated by the renderer.
	g.Schedule().Tick.Update.Add(wanderSystem(sprite, randomPoint))

	runner := ebitrun.New(ebitrun.WithDebugOverlay())

	runner.Run(g)
	return nil
}

func wanderSystem(sprite core.Entity, nextTarget func() geom.Vector2) core.SystemFunc {
	target := nextTarget()
	return func(ctx *core.Context) error {
		return sprite.Update(ctx.World, func(t *core.Transform) {
			delta := target.Sub(t.Position)
			distance := delta.Length()
			step := speed * ctx.DeltaTime.Seconds()
			if distance <= step {
				t.Position = target
				target = nextTarget()
			} else {
				t.Position = t.Position.Add(delta.Mul(step / distance))
			}
		})
	}
}

func randomPoint() geom.Vector2 {
	return geom.Vector2{
		X: rand.Float64() * screenW,
		Y: rand.Float64() * screenH,
	}
}

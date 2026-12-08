// Command spritesheets demonstrates grid-generated and hand-authored regions.
// Run with -author <file> to regenerate the metadata.
//
// Run with go run .
package main

import (
	"embed"
	"flag"
	"fmt"
	"slices"

	"github.com/Leonard-Atorough/castrum"
	"github.com/Leonard-Atorough/castrum/asset"
	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/debug"
	"github.com/Leonard-Atorough/castrum/ebitrun"
	"github.com/Leonard-Atorough/castrum/geom"
	"github.com/Leonard-Atorough/castrum/sprite"
)

//go:embed gopher_sheet.png gopher_sheet.json
var files embed.FS

const (
	texturePath = "gopher_sheet.png"
	sheetPath   = "gopher_sheet.json"

	// The grid contains four square cells in one row.
	cellSize   = 288
	gridFrames = 4

	// wideRegion spans two cells and is authored by hand.
	wideRegion = "gopher_wide"

	screenW, screenH = 1280, 720
)

var gridRegions = []string{"gopher_0", "gopher_1", "gopher_2", "gopher_3"}

func main() {
	output := flag.String("author", "", "write spritesheet metadata to this file without opening a window")
	flag.Parse()
	if *output != "" {
		if err := authorSheet(*output); err != nil {
			panic(err)
		}
		fmt.Printf("Saved spritesheet to %s\n", *output)
		return
	}
	if err := run(); err != nil {
		panic(err)
	}
}

func run() error {
	g, err := newGame()
	if err != nil {
		return err
	}

	ebitrun.New(ebitrun.WithDebugOverlay()).Run(g)
	return nil
}

func newGame() (*castrum.Game, error) {
	g := castrum.New(
		castrum.WithTitle("castrum - spritesheets"),
		castrum.WithFilesystem(files),
	)

	// Validate the metadata and regions before launching.
	loader := g.World().MustResource[*asset.Loader]()
	sheet, err := asset.FileSheet(sheetPath).Resolve(loader)
	if err != nil {
		return nil, err
	}
	texture, err := loader.Load[asset.TextureData](string(sheet.Texture))
	if err != nil {
		return nil, err
	}
	if err := sheet.ValidateBounds(texture.Image.Bounds()); err != nil {
		return nil, err
	}
	regions := append(slices.Clone(gridRegions), wideRegion)
	for _, name := range regions {
		if _, err := sheet.Region(name); err != nil {
			return nil, err
		}
	}

	camera := g.MainCamera()
	if err := camera.Update(g.World(), func(t *core.Transform) {
		t.Position = geom.Vector2{X: screenW / 2, Y: screenH / 2}
	}); err != nil {
		return nil, err
	}

	for i, name := range gridRegions {
		if _, err := g.World().NewEntity(
			sprite.Sprite{Asset: sheetPath, Region: name},
			core.Transform{Position: geom.Vector2{X: float64(208 + i*cellSize), Y: 300}},
		); err != nil {
			return nil, err
		}
	}

	if _, err := g.World().NewEntity(
		sprite.Sprite{Asset: sheetPath, Region: wideRegion},
		core.Transform{
			Position: geom.Vector2{X: screenW / 2, Y: 560},
			Scale:    geom.Vector2{X: 0.5, Y: 0.5},
		},
	); err != nil {
		return nil, err
	}

	panel := g.World().MustResource[*debug.Panel]()
	panel.Message(fmt.Sprintf("%s: %d grid cells of %dpx + %q spanning two cells", sheetPath, gridFrames, cellSize, wideRegion))
	panel.Message("regions resolve through the loader at collect time; metadata was validated at setup")
	panel.Message("run with -author <file> to regenerate the sheet document without a window")

	return g, nil
}

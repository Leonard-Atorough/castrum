// Command collision demonstrates layered contacts and trigger pickups.
// Bars damage the player; pickups restore health. Collisions report overlaps
// but do not stop or separate objects.
//
// Run with go run .
package main

import (
	"fmt"
	"image/color"
	"math/rand"

	"github.com/Leonard-Atorough/castrum"
	"github.com/Leonard-Atorough/castrum/collision"
	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/debug"
	"github.com/Leonard-Atorough/castrum/ebitrun"
	"github.com/Leonard-Atorough/castrum/geom"
	"github.com/Leonard-Atorough/castrum/input"
	"github.com/Leonard-Atorough/castrum/primitive"
	"github.com/Leonard-Atorough/castrum/sprite"
)

const (
	screenW, screenH = 1280, 720

	playerRadius = 20
	moveSpeed    = 400
	minMoveSpeed = 200
	maxHealth    = 100

	hitHealthLoss = 5
	hitSpeedLoss  = 5
	pickupHeal    = 2

	// The hazard layer distinguishes damaging bars from walls.
	playerLayer = 0
	pickupLayer = 1
	hazardLayer = 2

	wallThickness = 40

	barHalfLength = 160
	barHalfWidth  = 12
	barSpeed      = 0.02 // radians per fixed tick
	barSpacing    = screenW / 4

	pickupRadius = 14
	pickupCount  = 3

	margin = 60
)

// rotation is measured in radians per fixed tick.
type rotation float64

// pickupTag marks collectible entities so the pickup system can query them
// instead of receiving a handle slice.
type pickupTag struct{}

// gameScore is the shared score, provided as a world resource.
type gameScore struct {
	n int
}

type playerStats struct {
	maxHealth     int
	currentHealth int
	maxSpeed      int
	currentSpeed  int
}

func newPlayerStats(maxHealth, maxSpeed int) playerStats {
	return playerStats{
		maxHealth:     maxHealth,
		currentHealth: maxHealth,
		maxSpeed:      maxSpeed,
		currentSpeed:  maxSpeed,
	}
}

var (
	playerColor  = &color.RGBA{R: 120, G: 220, B: 120, A: 255}
	wallColor    = &color.RGBA{R: 90, G: 110, B: 140, A: 255}
	barColor     = &color.RGBA{R: 170, G: 130, B: 200, A: 255}
	pickupColor  = &color.RGBA{R: 240, G: 220, B: 90, A: 255}
	contactColor = &color.RGBA{R: 230, G: 90, B: 90, A: 255}
)

func main() {
	if err := run(); err != nil {
		panic(err)
	}
}

func run() error {
	bindings := input.Bindings{
		"up":    {input.KeyInput{Key: input.KeyW}.Binding(), input.KeyInput{Key: input.KeyArrowUp}.Binding()},
		"down":  {input.KeyInput{Key: input.KeyS}.Binding(), input.KeyInput{Key: input.KeyArrowDown}.Binding()},
		"left":  {input.KeyInput{Key: input.KeyA}.Binding(), input.KeyInput{Key: input.KeyArrowLeft}.Binding()},
		"right": {input.KeyInput{Key: input.KeyD}.Binding(), input.KeyInput{Key: input.KeyArrowRight}.Binding()},
	}

	g := castrum.New(
		castrum.WithTitle("castrum - collision"),
		castrum.WithBindings(bindings),
	)

	hazardMask, err := collision.Layers(hazardLayer)
	if err != nil {
		return err
	}

	camera := g.MainCamera()
	camera.Update(g.World(), func(t *core.Transform) {
		t.Position = geom.Vector2{X: screenW / 2, Y: screenH / 2}
	})

	// Collider constructors default to layer 0 and listen to every layer.
	playerCollider, err := collision.NewCircleCollider(geom.Circle{Radius: playerRadius})
	if err != nil {
		return err
	}
	stats := newPlayerStats(maxHealth, moveSpeed)
	player := g.World().NewEntity(
		core.Transform{Position: geom.Vector2{X: screenW / 2, Y: 0 + wallThickness*2}},
		primitive.Ellipse{Radii: geom.Vector2{X: playerRadius, Y: playerRadius},
			Style: sprite.Style{Color: playerColor}},
		playerCollider,
		stats,
	)

	// These colliders listen for player contacts; walls share a layer and contact each other.
	for _, wall := range []struct{ position, min, max geom.Vector2 }{
		{position: geom.Vector2{X: screenW / 2, Y: 0}, min: geom.Vector2{X: -screenW / 2, Y: 0}, max: geom.Vector2{X: screenW / 2, Y: wallThickness}},
		{position: geom.Vector2{X: screenW / 2, Y: screenH}, min: geom.Vector2{X: -screenW / 2, Y: -wallThickness}, max: geom.Vector2{X: screenW / 2, Y: 0}},
		{position: geom.Vector2{X: 0, Y: screenH / 2}, min: geom.Vector2{X: 0, Y: -screenH / 2}, max: geom.Vector2{X: wallThickness, Y: screenH / 2}},
		{position: geom.Vector2{X: screenW, Y: screenH / 2}, min: geom.Vector2{X: -wallThickness, Y: -screenH / 2}, max: geom.Vector2{X: 0, Y: screenH / 2}},
	} {
		if _, err := spawnRect(g.World(), wall.position, wall.min, wall.max, wallColor, playerLayer); err != nil {
			return err
		}
	}

	// Local-space box colliders rotate with the bars.
	for i := range 3 {
		barX := screenW/2 + float64(i-1)*barSpacing
		if _, err := spawnRect(g.World(),
			geom.Vector2{X: barX, Y: screenH / 2},
			geom.Vector2{X: -barHalfLength, Y: -barHalfWidth},
			geom.Vector2{X: barHalfLength, Y: barHalfWidth},
			barColor,
			hazardLayer,
			rotation(randomSpin()),
		); err != nil {
			return err
		}
	}

	// Pickups use triggers to distinguish their contacts from solid contacts.
	for range pickupCount {
		collider, err := collision.NewCircleCollider(geom.Circle{Radius: pickupRadius})
		if err != nil {
			return err
		}
		collider.Layers, err = collision.Layers(pickupLayer)
		if err != nil {
			return err
		}
		collider.Mask, err = collision.Layers(playerLayer)
		if err != nil {
			return err
		}
		collider.Trigger = true
		g.World().NewEntity(
			core.Transform{Position: randomPosition()},
			primitive.Ellipse{Radii: geom.Vector2{X: pickupRadius, Y: pickupRadius},
				Style: sprite.Style{Color: pickupColor}},
			collider,
			pickupTag{},
		)
	}

	if err := g.World().InsertResource(&gameScore{}); err != nil {
		return err
	}
	panel := g.World().MustResource[*debug.Panel]()
	panel.Message("WASD or arrows to move; the bars hit, the pickups heal")

	tick := g.Schedule().Tick
	tick.Update.Add(func(ctx *core.Context) error {
		actions := ctx.World.MustResource[input.Actions]()
		stats, _ := player.Component[playerStats](ctx.World)
		step := float64(stats.currentSpeed) * ctx.DeltaTime.Seconds()
		delta := geom.Vector2{
			X: axisValue(actions.Held("right")) - axisValue(actions.Held("left")),
			Y: axisValue(actions.Held("down")) - axisValue(actions.Held("up")),
		}
		player.Update(ctx.World, func(t *core.Transform) {
			t.Position = t.Position.Add(delta.Mul(step))
		})
		return nil
	})

	// Contacts reflect this tick's movement and collision pass.
	tick.Complete.Add(func(ctx *core.Context) error {
		tint := playerColor
		if contacts, ok := player.Component[collision.Contacts](ctx.World); ok && len(contacts.Current) > 0 {
			tint = pickupColor
			for _, hit := range contacts.Current {
				if !hit.Trigger {
					tint = contactColor
					break
				}
			}
		}
		player.SetComponent(ctx.World, primitive.Ellipse{Radii: geom.Vector2{X: playerRadius, Y: playerRadius},
			Style: sprite.Style{Color: tint}})
		return nil
	})

	// Apply damage on hazard contact entry, not every overlapping tick.
	tick.Complete.Add(hazardSystem(player, hazardMask))

	var spin *core.Query2[core.Transform, rotation]
	tick.Update.Add(func(ctx *core.Context) error {
		if spin == nil {
			spin = core.NewQuery2[core.Transform, rotation](ctx.World)
		}
		for _, comps := range spin.Execute() {
			comps.A.Rotation += float64(*comps.B)
			comps.MarkChanged()
		}
		return nil
	})

	// A new trigger contact collects and respawns a pickup.
	tick.Complete.Add(pickupSystem(g.World(), player))

	runner := ebitrun.New(ebitrun.WithDebugOverlay())

	runner.Run(g)
	return nil
}

func hazardSystem(player core.Entity, hazardMask uint32) core.SystemFunc {
	return func(ctx *core.Context) error {
		panel := ctx.World.MustResource[*debug.Panel]()
		contacts, ok := player.Component[collision.Contacts](ctx.World)
		if !ok {
			return nil
		}
		hits := 0
		for _, hit := range entered(contacts) {
			if hit.Trigger {
				continue
			}
			other, ok := hit.Other.Component[collision.Collider](ctx.World)
			if ok && other.Layers&hazardMask != 0 {
				hits++
			}
		}
		if hits == 0 {
			return nil
		}
		player.Update(ctx.World, func(s *playerStats) {
			s.currentHealth = max(s.currentHealth-hits*hitHealthLoss, 0)
			s.currentSpeed = max(s.currentSpeed-hits*hitSpeedLoss, minMoveSpeed)
			panel.Message(fmt.Sprintf("hazard hit: health %d/%d, speed %d",
				s.currentHealth, s.maxHealth, s.currentSpeed))
		})
		return nil
	}
}

func pickupSystem(w *core.World, player core.Entity) core.SystemFunc {
	pickups := core.NewQuery2[core.Transform, pickupTag](w)
	return func(ctx *core.Context) error {
		panel := ctx.World.MustResource[*debug.Panel]()
		score := ctx.World.MustResource[*gameScore]()
		for ent := range pickups.Execute() {
			contacts, ok := ent.Component[collision.Contacts](ctx.World)
			if !ok {
				continue
			}
			for _, hit := range entered(contacts) {
				if !hit.Trigger {
					continue
				}
				score.n++
				ent.SetComponent(ctx.World, core.Transform{Position: randomPosition()})
				player.Update(ctx.World, func(s *playerStats) {
					s.currentHealth = min(s.currentHealth+pickupHeal, s.maxHealth)
					panel.Message(fmt.Sprintf("pickup: score %d, health %d/%d",
						score.n, s.currentHealth, s.maxHealth))
				})
			}
		}
		return nil
	}
}

func spawnRect(world *core.World, position, min, max geom.Vector2, fill *color.RGBA, layer int, extra ...any) (core.Entity, error) {
	collider, err := collision.NewRectangleCollider(geom.RectFromMinMax(min, max))
	if err != nil {
		return core.Entity{}, err
	}
	collider.Layers, err = collision.Layers(layer)
	if err != nil {
		return core.Entity{}, err
	}
	collider.Mask, err = collision.Layers(playerLayer)
	if err != nil {
		return core.Entity{}, err
	}
	size := max.Sub(min)
	return world.NewEntity(append([]any{
		core.Transform{Position: position},
		primitive.Rectangle{Size: size, Style: sprite.Style{Color: fill}},
		collider,
	}, extra...)...), nil
}

func entered(contacts collision.Contacts) []collision.Contact {
	var edges []collision.Contact
	for _, hit := range contacts.Current {
		known := false
		for _, previous := range contacts.Previous {
			if previous.Other == hit.Other {
				known = true
				break
			}
		}
		if !known {
			edges = append(edges, hit)
		}
	}
	return edges
}

func axisValue(held bool) float64 {
	if held {
		return 1
	}
	return 0
}

func randomPosition() geom.Vector2 {
	return geom.Vector2{
		X: margin + rand.Float64()*(screenW-2*margin),
		Y: margin + rand.Float64()*(screenH-2*margin),
	}
}

func randomSpin() float64 {
	speed := barSpeed * (0.5 + rand.Float64())
	if rand.Intn(2) == 0 {
		speed = -speed
	}
	return speed
}

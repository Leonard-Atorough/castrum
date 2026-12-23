package collision

import (
	"testing"

	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/geom"
	"github.com/Leonard-Atorough/castrum/signal"
)

func TestSystem_EnteredSignals(t *testing.T) {
	h := newCollisionHarness(t)
	player, wall := playerAndWall(t, h.world)
	hub := core.Must(h.world.Resource[*signal.Hub]())
	entered := hub.NewReader[Entered]()
	exited := hub.NewReader[Exited]()

	if err := h.step(nil); err != nil {
		t.Fatalf("collision tick: %v", err)
	}

	var got []Entered
	for event, ok := entered.Next(); ok; event, ok = entered.Next() {
		got = append(got, event)
	}
	if len(got) != 2 {
		t.Fatalf("entered signals = %v, want two (one per perspective)", got)
	}
	wantPlayer := Entered{Entity: player, Other: wall,
		Point: geom.Vector2{X: 1, Y: 0}, Normal: geom.Vector2{X: 1, Y: 0},
		Penetration: 1, Tick: 1}
	wantWall := wantPlayer
	wantWall.Entity, wantWall.Other = wall, player
	wantWall.Normal = geom.Vector2{X: -1, Y: 0}
	if got[0] != wantPlayer && got[1] != wantPlayer {
		t.Fatalf("player's entered signal = %v, want %v", got, wantPlayer)
	}
	if got[0] != wantWall && got[1] != wantWall {
		t.Fatalf("wall's entered signal = %v, want %v", got, wantWall)
	}

	if err := h.step(nil); err != nil {
		t.Fatalf("collision tick: %v", err)
	}
	got = nil
	for event, ok := entered.Next(); ok; event, ok = entered.Next() {
		got = append(got, event)
	}
	if len(got) != 0 {
		t.Errorf("entered signals during stay = %v, want none", got)
	}
	var exits []Exited
	for event, ok := exited.Next(); ok; event, ok = exited.Next() {
		exits = append(exits, event)
	}
	if len(exits) != 0 {
		t.Errorf("exited signals while overlapping = %v, want none", exits)
	}
}

func TestSystem_ContainedCircleContactSignals(t *testing.T) {
	h := newCollisionHarness(t)
	circle, err := NewCircleCollider(geom.Circle{Radius: 0.5})
	if err != nil {
		t.Fatal(err)
	}
	box, err := NewRectangleCollider(geom.Rect{Min: geom.Vector2{X: -2, Y: -2}, Max: geom.Vector2{X: 2, Y: 2}})
	if err != nil {
		t.Fatal(err)
	}
	a := h.world.NewEntity(core.Transform{Position: geom.Vector2{X: 1}}, circle)
	b := h.world.NewEntity(core.Transform{}, box)
	reader := core.Must(h.world.Resource[*signal.Hub]()).NewReader[Entered]()
	tick(t, h, nil)
	ca, cb := contactsOf(t, h.world, a), contactsOf(t, h.world, b)
	if len(ca.Current) != 1 || len(cb.Current) != 1 {
		t.Fatalf("want symmetric contacts, got %v / %v", ca, cb)
	}
	hit, mirrored := ca.Current[0], cb.Current[0]
	if hit.Normal != (geom.Vector2{X: -1}) || mirrored.Normal != hit.Normal.Mul(-1) ||
		hit.Point != mirrored.Point || hit.Penetration != mirrored.Penetration {
		t.Fatalf("contained contacts not symmetric: %v / %v", hit, mirrored)
	}
	got := make(map[core.Entity]Entered)
	for event, ok := reader.Next(); ok; event, ok = reader.Next() {
		got[event.Entity] = event
	}
	if len(got) != 2 || got[a] != enteredSignal(a.ID(), hit, 1) || got[b] != enteredSignal(b.ID(), mirrored, 1) {
		t.Fatalf("entered signals do not match contact geometry: %v", got)
	}
}

func TestSystem_ExitedSignals(t *testing.T) {
	h := newCollisionHarness(t)
	player, wall := playerAndWall(t, h.world)
	hub := core.Must(h.world.Resource[*signal.Hub]())
	entered := hub.NewReader[Entered]()
	exited := hub.NewReader[Exited]()

	if err := h.step(nil); err != nil {
		t.Fatalf("collision tick: %v", err)
	}
	if err := h.step(func() {
		player.Update(h.world, func(tr *core.Transform) { tr.Position = geom.Vector2{X: -50} })
	}); err != nil {
		t.Fatalf("collision tick: %v", err)
	}

	var got []Exited
	for event, ok := exited.Next(); ok; event, ok = exited.Next() {
		got = append(got, event)
	}
	if len(got) != 2 {
		t.Fatalf("exited signals = %v, want two (one per perspective)", got)
	}
	wantPlayer := Exited{Entity: player, Other: wall, Tick: 2}
	wantWall := Exited{Entity: wall, Other: player, Tick: 2}
	if got[0] != wantPlayer && got[1] != wantPlayer {
		t.Fatalf("player's exited signal = %v, want %v", got, wantPlayer)
	}
	if got[0] != wantWall && got[1] != wantWall {
		t.Fatalf("wall's exited signal = %v, want %v", got, wantWall)
	}
	var entries []Entered
	for event, ok := entered.Next(); ok; event, ok = entered.Next() {
		entries = append(entries, event)
	}
	if len(entries) != 2 || entries[0].Tick != 1 || entries[1].Tick != 1 {
		t.Errorf("entered signals = %v, want only the two signals from tick 1", entries)
	}
}

func TestSystemSignalsFollowReplacedHub(t *testing.T) {
	h := newCollisionHarness(t)
	player, _ := playerAndWall(t, h.world)
	oldHub := core.Must(h.world.Resource[*signal.Hub]())

	if err := h.step(nil); err != nil {
		t.Fatalf("collision tick: %v", err)
	}
	oldEntered := oldHub.NewReader[Entered]()
	for {
		if _, ok := oldEntered.Next(); !ok {
			break
		}
	}

	newHub := signal.NewHub()
	if err := h.world.ReplaceResource(newHub); err != nil {
		t.Fatal(err)
	}
	exited := newHub.NewReader[Exited]()
	oldExited := oldHub.NewReader[Exited]()

	player.SetComponent(h.world, core.Transform{Position: geom.Vector2{X: 10, Y: 0}})
	if err := h.step(nil); err != nil {
		t.Fatalf("collision tick: %v", err)
	}
	if _, ok := exited.Next(); !ok {
		t.Fatal("replaced-in hub did not receive the Exited signal")
	}
	if _, ok := oldExited.Next(); ok {
		t.Fatal("original hub still received a signal after being replaced")
	}
}

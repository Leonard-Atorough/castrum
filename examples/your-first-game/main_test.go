package main

import (
	"testing"
	"time"

	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/geom"
)

func TestRestartClearsTheField(t *testing.T) {
	g, machine, err := newGame()
	if err != nil {
		t.Fatal(err)
	}
	if err := g.Startup(); err != nil {
		t.Fatal(err)
	}
	if err := g.Advance(17 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if !machine.Is(modeMenu) {
		t.Fatalf("initial mode = %q, want %q", machine.Current(), modeMenu)
	}

	// A run in progress leaves enemies, bullets, and a score behind.
	foe, err := spawnEnemy(g.World(), geom.Vector2{X: 100})
	if err != nil {
		t.Fatal(err)
	}
	shot, err := spawnBullet(g.World(), geom.Vector2{X: 200}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := score(g.World()).Entity().Update(g.World(), func(s *game) { s.Score = 5 }); err != nil {
		t.Fatal(err)
	}

	if err := machine.Request(modePlaying); err != nil {
		t.Fatal(err)
	}
	if err := g.Advance(17 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if !machine.Is(modePlaying) {
		t.Fatalf("mode = %q, want %q", machine.Current(), modePlaying)
	}
	if g.World().HasEntity(foe) || g.World().HasEntity(shot) {
		t.Fatal("restart left run entities alive")
	}
	if s, _ := score(g.World()).Component[game](); s.Score != 0 {
		t.Fatalf("restarted score = %d, want 0", s.Score)
	}
}

func score(world *core.World) core.Entry {
	entry, ok := core.NewQuery(world).Require(game{}).First()
	if !ok {
		panic("no stats entity")
	}
	return entry
}

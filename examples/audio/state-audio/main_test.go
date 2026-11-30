package main

import (
	"testing"
	"time"

	"github.com/Leonard-Atorough/castrum/audio"
	"github.com/Leonard-Atorough/castrum/core"
	audioassets "github.com/Leonard-Atorough/castrum/examples/audio"
)

func TestStateHooksSwapMusic(t *testing.T) {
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
	if current := music(t, g).Current(); current != audioassets.Stage1 {
		t.Fatalf("initial music = %q, want %q", current, audioassets.Stage1)
	}
	if err := machine.Request(combat); err != nil {
		t.Fatal(err)
	}
	if err := g.Advance(17 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if current := music(t, g).Current(); current != audioassets.BossFight {
		t.Fatalf("combat music = %q, want %q", current, audioassets.BossFight)
	}
	if err := machine.Request(explore); err != nil {
		t.Fatal(err)
	}
	if err := g.Advance(17 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if current := music(t, g).Current(); current != audioassets.Stage1 {
		t.Fatalf("restored music = %q, want %q", current, audioassets.Stage1)
	}
}

func music(t *testing.T, g interface {
	World() *core.World
}) audio.Player {
	t.Helper()
	entry, ok := core.NewQuery(g.World()).Require(audio.Player{}).First()
	if !ok {
		t.Fatal("no audio player was spawned")
	}
	p, ok := entry.Component[audio.Player]()
	if !ok {
		t.Fatal("player component is missing")
	}
	return p
}

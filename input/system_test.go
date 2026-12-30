package input

import (
	"testing"
	"time"

	"github.com/Leonard-Atorough/castrum/core"
)

func TestFrameSystemResolvesSnapshotResource(t *testing.T) {
	am, err := New(Bindings{
		"jump": {KeyInput{Key: KeySpace}.Binding()},
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	world := core.NewWorld()
	snapshot := &Snapshot{}
	snapshot.Keys[KeySpace] = State{Pressed: true, Held: true}
	world.Provide(func(*core.World) (*Snapshot, error) {
		return snapshot, nil
	})
	ctx := &core.Context{World: world, DeltaTime: time.Second}
	NewFrameSystem(am)(ctx)
	if !am.JustPressed("jump") {
		t.Fatal("frame system did not resolve the snapshot resource into actions")
	}
}

func TestFrameSystemMissingSnapshotPanics(t *testing.T) {
	am, err := New(Bindings{
		"jump": {KeyInput{Key: KeySpace}.Binding()},
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	ctx := &core.Context{World: core.NewWorld(), DeltaTime: time.Second}
	defer func() {
		if recover() == nil {
			t.Fatal("missing snapshot resource did not panic")
		}
	}()
	NewFrameSystem(am)(ctx)
}

func TestTickSystemDeliversLatchedEdges(t *testing.T) {
	am, err := New(Bindings{
		"jump": {KeyInput{Key: KeySpace}.Binding()},
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	world := core.NewWorld()
	snapshot := &Snapshot{}
	snapshot.Keys[KeySpace] = State{Pressed: true, Held: true}
	world.Provide(func(*core.World) (*Snapshot, error) {
		return snapshot, nil
	})
	ctx := &core.Context{World: world, DeltaTime: time.Second}
	NewFrameSystem(am)(ctx)
	if am.Pressed("jump") {
		t.Fatal("press latched before a tick")
	}
	NewTickSystem(am)(ctx)
	if !am.Pressed("jump") {
		t.Fatal("tick system did not latch the accumulated press")
	}
	NewTickSystem(am)(ctx)
	if am.Pressed("jump") {
		t.Fatal("tick edge survived a second tick")
	}
}

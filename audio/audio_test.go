package audio

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/Leonard-Atorough/castrum/asset"
	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/geom"
	"github.com/Leonard-Atorough/castrum/signal"
)

type fakeSync struct {
	entity core.EntityID
	source asset.ID
	want   Playback
}

type fakeController struct {
	syncs        []fakeSync
	live         bool
	liveByEntity map[core.EntityID]bool
	err          error
	sweepErr     error
	sweeps       int
}

func (f *fakeController) Sync(id core.EntityID, source asset.ID, want Playback) (bool, error) {
	f.syncs = append(f.syncs, fakeSync{entity: id, source: source, want: want})
	if live, ok := f.liveByEntity[id]; ok {
		return live, f.err
	}
	return f.live, f.err
}

func (f *fakeController) setLive(id core.EntityID, live bool) {
	if f.liveByEntity == nil {
		f.liveByEntity = make(map[core.EntityID]bool)
	}
	f.liveByEntity[id] = live
}

func (f *fakeController) Sweep() error {
	f.sweeps++
	return f.sweepErr
}

type harness struct {
	t            *testing.T
	world        *core.World
	hub          *signal.Hub
	mixer        *Mixer
	listener     *Listener
	controller   *fakeController
	ctx          *core.Context
	system       core.SystemFunc
	globalSystem core.SystemFunc
	syncStart    int
}

func newAudioHarness(t *testing.T) *harness {
	t.Helper()
	world := core.NewWorld()
	h := newAudioHarnessWithWorld(t, world)
	listener := &Listener{}
	if err := world.Provide(func(*core.World) (*Listener, error) { return listener, nil }); err != nil {
		t.Fatalf("provide listener: %v", err)
	}
	h.listener = listener
	return h
}

func newAudioHarnessWithWorld(t *testing.T, world *core.World) *harness {
	t.Helper()
	hub := signal.NewHub()
	if err := world.Provide(func(*core.World) (*signal.Hub, error) { return hub, nil }); err != nil {
		t.Fatalf("provide signal hub: %v", err)
	}
	mixer := NewMixer()
	if err := world.Provide(func(*core.World) (*Mixer, error) { return mixer, nil }); err != nil {
		t.Fatalf("provide mixer: %v", err)
	}
	controller := &fakeController{live: true}
	return &harness{
		t:            t,
		world:        world,
		hub:          hub,
		mixer:        mixer,
		controller:   controller,
		ctx:          &core.Context{World: world},
		system:       NewAudioSystem(controller),
		globalSystem: core.UpdateGlobalTransformSystem(),
	}
}

func (h *harness) spawn(source Source, settings Settings) core.Entity {
	h.t.Helper()
	player, err := NewPlayer(source, settings)
	if err != nil {
		h.t.Fatalf("new player: %v", err)
	}
	return h.world.NewEntity(player)
}

func mustPanic(t *testing.T, call string, fn func()) {
	t.Helper()
	defer func() {
		r := recover()
		if r == nil {
			t.Errorf("%s should panic", call)
			return
		}
		if msg, ok := r.(string); !ok || !strings.Contains(msg, call) {
			t.Errorf("panic = %v, want a message naming %q", r, call)
		}
	}()
	fn()
}

func (h *harness) step() error {
	h.t.Helper()
	h.syncStart = len(h.controller.syncs)
	if err := h.globalSystem(h.ctx); err != nil {
		return err
	}
	if err := h.system(h.ctx); err != nil {
		return err
	}
	// Mirror the scheduler: flush the flight's commands at the boundary.
	commands := h.ctx.Commands
	h.ctx.Commands = core.Commands{}
	return commands.Flush(h.world)
}

func (h *harness) update() {
	h.t.Helper()
	if err := h.step(); err != nil {
		h.t.Fatalf("audio update: %v", err)
	}
}

func (h *harness) player(entity core.Entity) Player {
	h.t.Helper()
	player, ok := entity.Component[Player](h.world)
	if !ok {
		h.t.Fatal("player component missing")
	}
	return player
}

func (h *harness) lastSync(id core.EntityID) fakeSync {
	h.t.Helper()
	for i := len(h.controller.syncs) - 1; i >= h.syncStart; i-- {
		if call := h.controller.syncs[i]; call.entity == id {
			return call
		}
	}
	h.t.Fatalf("entity %d was not synced in the last update", id)
	return fakeSync{}
}

func TestNewPlayerValidation(t *testing.T) {
	for _, tc := range []struct {
		name     string
		source   Source
		settings Settings
		wantErr  bool
	}{
		{name: "default settings", source: Track("sound"), settings: DefaultSettings()},
		{name: "empty source", settings: DefaultSettings(), wantErr: true},
		{name: "empty track ID", source: Tracks("a", ""), settings: DefaultSettings(), wantErr: true},
		{name: "zero volume", source: Track("sound")},
		{name: "negative volume", source: Track("sound"), settings: Settings{Volume: -0.1}, wantErr: true},
		{name: "nan volume", source: Track("sound"), settings: Settings{Volume: math.NaN()}, wantErr: true},
		{name: "infinite rate", source: Track("sound"), settings: Settings{Volume: 1, PlaybackMultiplier: math.Inf(1)}, wantErr: true},
		{name: "invalid loop", source: Track("sound"), settings: Settings{Volume: 1, Loop: LoopMode(99)}, wantErr: true},
		{name: "invalid balance", source: Track("sound"), settings: Settings{Volume: 1, Balance: 2}, wantErr: true},
		{name: "registered attenuation", source: Track("sound"), settings: Settings{Volume: 1, Attenuation: "easeInOutCubic"}},
		{name: "unknown attenuation", source: Track("sound"), settings: Settings{Volume: 1, Attenuation: "bogus"}, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewPlayer(tc.source, tc.settings)
			if (err != nil) != tc.wantErr {
				t.Fatalf("NewPlayer() error = %v, want error %t", err, tc.wantErr)
			}
		})
	}
}

func TestPlayerSelection(t *testing.T) {
	player, err := NewPlayer(Tracks("a", "b"), DefaultSettings())
	if err != nil {
		t.Fatal(err)
	}
	if player.Current() != "a" || player.Index != 0 {
		t.Fatalf("initial selection = %q at %d", player.Current(), player.Index)
	}
	player.Prev()
	if player.Current() != "b" || player.Index != 1 {
		t.Fatalf("previous selection = %q at %d", player.Current(), player.Index)
	}
	player.Next()
	if player.Current() != "a" || player.Index != 0 {
		t.Fatalf("next selection = %q at %d", player.Current(), player.Index)
	}
	player.Index = 1
	if player.Current() != "b" {
		t.Fatalf("field selection = %q, want b", player.Current())
	}
	player.Index = 2
	if player.Current() != "" {
		t.Fatalf("out-of-range selection = %q, want empty", player.Current())
	}
	player.Index = 1
	if err := player.SetSource(Source{}); err == nil || player.Current() != "b" {
		t.Fatalf("invalid source replacement: selection = %q, error = %v", player.Current(), err)
	}
	if err := player.SetSource(Track("c")); err != nil {
		t.Fatal(err)
	}
	if player.Current() != "c" || player.Index != 0 {
		t.Fatalf("replacement selection = %q at %d", player.Current(), player.Index)
	}
}

func TestZeroValuePlayerDoesNotPanic(t *testing.T) {
	var p Player
	if got := p.Current(); got != "" {
		t.Fatalf("zero-value Current = %q, want empty", got)
	}
	p.Next()
	p.Prev()
	if p.Index != 0 {
		t.Fatalf("zero-value Next/Prev moved the selection to %d", p.Index)
	}

	// A player whose selection is out of range (e.g. hand-built) reads empty.
	p.Source = Source{}
	p.Index = 3
	if got := p.Current(); got != "" {
		t.Fatalf("out-of-range Current = %q, want empty", got)
	}
}

func TestOneShotValidation(t *testing.T) {
	for _, mode := range []LoopMode{LoopTrack, LoopAll} {
		settings := DefaultSettings()
		settings.Loop = mode
		if _, err := OneShot(core.NewWorld(), Track("sound"), settings); err == nil {
			t.Errorf("OneShot accepted loop mode %v", mode)
		}
	}
	world := core.NewWorld()
	settings := Settings{Volume: 1, Spatial: true}
	if entity, err := OneShot(world, Track("sound"), settings); err == nil || entity != (core.Entity{}) {
		t.Fatalf("OneShot() = %v, %v; want spatial error", entity, err)
	}
	pos := geom.Vector2{X: 25, Y: 40}
	entity, err := OneShotAt(world, Track("sound"), settings, pos)
	if err != nil {
		t.Fatal(err)
	}
	transform, ok := entity.Component[core.Transform](world)
	if !ok || transform.Position != pos {
		t.Fatalf("transform = %+v, exists = %t", transform, ok)
	}
}

func TestPlayerJSONRoundTrip(t *testing.T) {
	settings := DefaultSettings()
	settings.Bus = "music"
	settings.Load = LoadStream
	settings.Attenuation = "easeInQuad"
	player, err := NewPlayer(Tracks("a", "b"), settings)
	if err != nil {
		t.Fatal(err)
	}
	player.Index = 1
	player.Paused = true
	data, err := json.Marshal(player)
	if err != nil {
		t.Fatal(err)
	}
	var restored Player
	if err := json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}
	if restored.Settings != settings {
		t.Fatalf("settings = %+v, want %+v", restored.Settings, settings)
	}
	if restored.Source.Len() != 2 || restored.Current() != "b" || restored.Index != 1 || !restored.Paused {
		t.Fatalf("restored = %+v, want two tracks with b selected and paused", restored)
	}
	if restored.Completed() {
		t.Fatal("runtime completion survived serialization")
	}
	for _, tc := range []struct{ name, payload string }{
		{"unknown attenuation", `{"settings":{"volume":1,"attenuation":"bogus"},"index":0,"source":["a"]}`},
		{"out of range index", `{"settings":{"volume":1},"index":5,"source":["a"]}`},
		{"empty tracks", `{"settings":{"volume":1},"index":0,"source":[]}`},
		{"invalid volume", `{"settings":{"volume":1.5},"index":0,"source":["a"]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var invalid Player
			if err := json.Unmarshal([]byte(tc.payload), &invalid); err != nil {
				t.Fatalf("UnmarshalJSON() = %v", err)
			}
			if err := invalid.Validate(); err == nil {
				t.Fatal("Validate accepted an invalid player")
			}
		})
	}
}

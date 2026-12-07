package text

import (
	"bytes"
	"io/fs"
	"log/slog"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Leonard-Atorough/castrum/asset"
	"github.com/Leonard-Atorough/castrum/builtin"
	"github.com/Leonard-Atorough/castrum/core"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
)

func systemWorld(t *testing.T, policy asset.CachePolicy) (*core.World, *asset.Loader, fstest.MapFS) {
	t.Helper()
	files := fstest.MapFS{"font.ttf": &fstest.MapFile{Data: goregular.TTF}}
	loader, err := asset.NewLoader(builtin.WithFilesystem(files), asset.LoaderOptions{CachePolicy: policy})
	if err != nil {
		t.Fatal(err)
	}
	world := core.NewWorld()
	if err := world.InsertResource(loader); err != nil {
		t.Fatal(err)
	}
	return world, loader, files
}

func computedOn(t *testing.T, world *core.World, entity core.Entity) ComputedText {
	t.Helper()
	computed, ok := entity.Component[ComputedText](world)
	if !ok {
		t.Fatalf("entity %d has no ComputedText", entity.ID())
	}
	return computed
}

func TestTextLayoutSystemReconciles(t *testing.T) {
	world, _, _ := systemWorld(t, asset.CacheReuse)
	ctx := &core.Context{World: world}
	first, err := world.NewEntity(Text{Font: "font.ttf", Size: 20, Content: "hello\nworld"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := world.NewEntity(Text{Font: "font.ttf", Size: 20, Content: "other"})
	if err != nil {
		t.Fatal(err)
	}
	existing, err := world.NewEntity(Text{Font: "font.ttf", Size: 20, Content: "fresh"}, ComputedText{})
	if err != nil {
		t.Fatal(err)
	}
	if err := TextLayoutSystem(ctx); err != nil {
		t.Fatal(err)
	}
	before := computedOn(t, world, first)
	if len(before.Lines) != 2 || before.Lines[0].Text != "hello" || before.Lines[1].Text != "world" {
		t.Fatalf("unexpected layout: %+v", before)
	}
	computedOn(t, world, second)
	if got := computedOn(t, world, existing); len(got.Lines) != 1 || got.Lines[0].Text != "fresh" {
		t.Fatalf("preexisting computed component was not initialized: %+v", got)
	}

	if err := first.Update(world, func(text *Text) { text.Style.Hidden = true }); err != nil {
		t.Fatal(err)
	}
	if err := TextLayoutSystem(ctx); err != nil {
		t.Fatal(err)
	}
	unchanged := computedOn(t, world, first)
	if len(unchanged.Lines) != len(before.Lines) || &before.Lines[0] != &unchanged.Lines[0] {
		t.Fatal("style-only edit recomputed layout")
	}

	for entity, row := range core.NewQuery1[Text](world).Execute() {
		if entity == first {
			row.A.Content = "changed"
		}
	}
	if err := TextLayoutSystem(ctx); err != nil {
		t.Fatal(err)
	}
	changed := computedOn(t, world, first)
	if len(changed.Lines) != 1 || changed.Lines[0].Text != "changed" {
		t.Fatalf("same-tick edit not reflected: %+v", changed)
	}

	if err := first.Update(world, func(text *Text) {
		text.Content = "changed\nagain"
		text.TextLayout.LineSpacing = 10
	}); err != nil {
		t.Fatal(err)
	}
	if err := TextLayoutSystem(ctx); err != nil {
		t.Fatal(err)
	}
	spaced := computedOn(t, world, first)
	if len(spaced.Lines) != 2 || spaced.Bounds.Height() <= changed.Bounds.Height()*2 {
		t.Fatalf("layout edit not reflected: %+v", spaced)
	}

	if err := first.Update(world, func(text *Text) { text.Content = "" }); err != nil {
		t.Fatal(err)
	}
	if err := second.RemoveComponent[Text](world); err != nil {
		t.Fatal(err)
	}
	if err := TextLayoutSystem(ctx); err != nil {
		t.Fatal(err)
	}
	if empty := computedOn(t, world, first); len(empty.Lines) != 0 || !empty.Bounds.IsEmpty() {
		t.Fatalf("empty text retained old layout: %+v", empty)
	}
	if second.HasComponent[ComputedText](world) {
		t.Fatal("orphaned ComputedText was not removed")
	}
}

func TestTextLayoutSystemSkipsEmptyWithoutLoadingFont(t *testing.T) {
	world, _, _ := systemWorld(t, asset.CacheReuse)
	var entities []core.Entity
	for _, src := range []Text{{}, {Font: "missing.ttf", Size: 20}} {
		entity, err := world.NewEntity(src)
		if err != nil {
			t.Fatal(err)
		}
		entities = append(entities, entity)
	}
	if err := TextLayoutSystem(&core.Context{World: world}); err != nil {
		t.Fatal(err)
	}
	for _, entity := range entities {
		if computed := computedOn(t, world, entity); len(computed.Lines) != 0 {
			t.Fatalf("inactive text has lines: %+v", computed)
		}
	}
}

func TestTextLayoutSystemDefaultFont(t *testing.T) {
	world, loader, files := systemWorld(t, asset.CacheReuse)
	files["font.ttf"].Data = gobold.TTF
	ctx := &core.Context{World: world}
	entity, err := world.NewEntity(Text{Content: "hello\nworld", Size: 20})
	if err != nil {
		t.Fatal(err)
	}
	if err := TextLayoutSystem(ctx); err != nil {
		t.Fatal(err)
	}
	got := computedOn(t, world, entity)
	font, err := loader.Load[asset.FontData](builtin.Font)
	if err != nil {
		t.Fatal(err)
	}
	width, _ := font.Measure(20, "hello")
	if len(got.Lines) != 2 || got.Lines[0].Text != "hello" || got.Lines[0].Width != width {
		t.Fatalf("default font layout = %+v", got)
	}
	src, ok := entity.Component[Text](world)
	if !ok || src.Font != "" {
		t.Fatalf("layout changed authored font: %+v", src)
	}
	if err := entity.Update(world, func(src *Text) { src.Font = "font.ttf" }); err != nil {
		t.Fatal(err)
	}
	if err := TextLayoutSystem(ctx); err != nil {
		t.Fatal(err)
	}
	if got := computedOn(t, world, entity); len(got.Lines) != 2 || got.Lines[0].Width == width {
		t.Fatalf("explicit font layout = %+v", got)
	}
}

func TestTextLayoutSystemRefreshesFont(t *testing.T) {
	for _, policy := range []asset.CachePolicy{asset.CacheReuse, asset.CacheBypass} {
		t.Run(map[asset.CachePolicy]string{asset.CacheReuse: "invalidate", asset.CacheBypass: "bypass"}[policy], func(t *testing.T) {
			world, loader, files := systemWorld(t, policy)
			ctx := &core.Context{World: world}
			entity, err := world.NewEntity(Text{Font: "font.ttf", Size: 20, Content: "layout width"})
			if err != nil {
				t.Fatal(err)
			}
			if err := TextLayoutSystem(ctx); err != nil {
				t.Fatal(err)
			}
			before := computedOn(t, world, entity).Bounds.Width()
			files["font.ttf"].Data = gobold.TTF
			if policy == asset.CacheReuse {
				loader.InvalidatePath("font.ttf")
			}
			if err := TextLayoutSystem(ctx); err != nil {
				t.Fatal(err)
			}
			font, err := loader.Load[asset.FontData]("font.ttf")
			if err != nil {
				t.Fatal(err)
			}
			want, _ := font.Measure(20, "layout width")
			if after := computedOn(t, world, entity).Bounds.Width(); after == before || after != want {
				t.Fatalf("font change width = %v, want %v (before %v)", after, want, before)
			}
		})
	}
}

func TestTextLayoutSystemRetriesFailedLayout(t *testing.T) {
	var log bytes.Buffer
	previousLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	defer slog.SetDefault(previousLogger)

	world, _, files := systemWorld(t, asset.CacheReuse)
	ctx := &core.Context{World: world}
	entity, err := world.NewEntity(Text{Font: "font.ttf", Size: 20, Content: "old"})
	if err != nil {
		t.Fatal(err)
	}

	if err := TextLayoutSystem(ctx); err != nil {
		t.Fatal(err)
	}
	if err := entity.Update(world, func(text *Text) {
		text.Font = "missing.ttf"
		text.Content = "new"
	}); err != nil {
		t.Fatal(err)
	}
	if err := TextLayoutSystem(ctx); err != nil {
		t.Fatal(err)
	}
	if got := computedOn(t, world, entity); len(got.Lines) != 0 || !got.Bounds.IsEmpty() {
		t.Fatalf("failed layout retained stale result: %+v", got)
	}
	if !strings.Contains(log.String(), "missing.ttf") || !strings.Contains(log.String(), "entity=") || !strings.Contains(log.String(), "error=") {
		t.Fatalf("font failure was not reported with context: %q", log.String())
	}
	files["missing.ttf"] = &fstest.MapFile{Data: goregular.TTF}
	if err := TextLayoutSystem(ctx); err != nil {
		t.Fatal(err)
	}
	if got := computedOn(t, world, entity); len(got.Lines) != 1 || got.Lines[0].Text != "new" {
		t.Fatalf("layout not retried: %+v", got)
	}
}

func TestTextLayoutSystemContinuesAfterFontFailure(t *testing.T) {
	world, _, files := systemWorld(t, asset.CacheReuse)
	bad, err := world.NewEntity(Text{Font: "missing.ttf", Size: 20, Content: "bad"})
	if err != nil {
		t.Fatal(err)
	}
	good, err := world.NewEntity(Text{Font: "font.ttf", Size: 20, Content: "good"})
	if err != nil {
		t.Fatal(err)
	}
	existing, err := world.NewEntity(Text{Font: "font.ttf", Size: 20, Content: "existing"}, ComputedText{})
	if err != nil {
		t.Fatal(err)
	}
	orphan, err := world.NewEntity(ComputedText{})
	if err != nil {
		t.Fatal(err)
	}
	if err := TextLayoutSystem(&core.Context{World: world}); err != nil {
		t.Fatal(err)
	}
	if bad.HasComponent[ComputedText](world) {
		t.Fatal("failed layout was attached")
	}
	if got := computedOn(t, world, good); len(got.Lines) != 1 || got.Lines[0].Text != "good" {
		t.Fatalf("new valid layout was not attached: %+v", got)
	}
	if got := computedOn(t, world, existing); len(got.Lines) != 1 || got.Lines[0].Text != "existing" {
		t.Fatalf("existing layout was not updated: %+v", got)
	}
	if orphan.HasComponent[ComputedText](world) {
		t.Fatal("orphaned layout was not removed")
	}
	files["missing.ttf"] = &fstest.MapFile{Data: goregular.TTF}
	if err := TextLayoutSystem(&core.Context{World: world}); err != nil {
		t.Fatal(err)
	}
	if got := computedOn(t, world, bad); len(got.Lines) != 1 || got.Lines[0].Text != "bad" {
		t.Fatalf("new layout was not retried: %+v", got)
	}
}

func TestTextLayoutSystemContinuesAfterInvalidText(t *testing.T) {
	world, _, _ := systemWorld(t, asset.CacheReuse)
	ctx := &core.Context{World: world}
	bad, err := world.NewEntity(Text{Font: "font.ttf", Size: 20, Content: "old"})
	if err != nil {
		t.Fatal(err)
	}
	if err := TextLayoutSystem(ctx); err != nil {
		t.Fatal(err)
	}
	for entity, row := range core.NewQuery1[Text](world).Execute() {
		if entity == bad {
			row.A.Size = -1
		}
	}
	good, err := world.NewEntity(Text{Font: "font.ttf", Size: 20, Content: "good"})
	if err != nil {
		t.Fatal(err)
	}
	if err := TextLayoutSystem(ctx); err == nil || !strings.Contains(err.Error(), "text size") {
		t.Fatalf("invalid text error = %v", err)
	}
	if got := computedOn(t, world, bad); len(got.Lines) != 0 || !got.Bounds.IsEmpty() {
		t.Fatalf("invalid text retained stale layout: %+v", got)
	}
	if got := computedOn(t, world, good); len(got.Lines) != 1 || got.Lines[0].Text != "good" {
		t.Fatalf("valid layout was not attached: %+v", got)
	}
}

type invalidatingFS struct {
	fs.FS
	invalidate func()
}

func (f *invalidatingFS) Open(name string) (fs.File, error) {
	file, err := f.FS.Open(name)
	if err == nil && f.invalidate != nil {
		invalidate := f.invalidate
		f.invalidate = nil
		invalidate()
	}
	return file, err
}

func TestTextLayoutSystemRetriesAfterLoaderInvalidation(t *testing.T) {
	files := &invalidatingFS{FS: builtin.WithFilesystem(fstest.MapFS{"font.ttf": &fstest.MapFile{Data: goregular.TTF}})}
	loader, err := asset.NewLoader(files, asset.LoaderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	world := core.NewWorld()
	if err := world.InsertResource(loader); err != nil {
		t.Fatal(err)
	}
	existing, err := world.NewEntity(Text{Size: 20, Content: "existing"}, ComputedText{})
	if err != nil {
		t.Fatal(err)
	}
	newEntity, err := world.NewEntity(Text{Size: 20, Content: "new"})
	if err != nil {
		t.Fatal(err)
	}
	files.invalidate = loader.InvalidateAll
	ctx := &core.Context{World: world}
	if err := TextLayoutSystem(ctx); err != nil {
		t.Fatal(err)
	}
	if got := computedOn(t, world, existing); len(got.Lines) != 0 || !got.Bounds.IsEmpty() {
		t.Fatalf("invalidated layout retained: %+v", got)
	}
	if newEntity.HasComponent[ComputedText](world) {
		t.Fatal("invalidated layout was attached")
	}
	if err := TextLayoutSystem(ctx); err != nil {
		t.Fatal(err)
	}
	if got := computedOn(t, world, existing); len(got.Lines) != 1 || got.Lines[0].Text != "existing" {
		t.Fatalf("existing layout was not retried: %+v", got)
	}
	if got := computedOn(t, world, newEntity); len(got.Lines) != 1 || got.Lines[0].Text != "new" {
		t.Fatalf("new layout was not retried: %+v", got)
	}
}

func TestTextLayoutSystemRequiresLoader(t *testing.T) {
	for name, src := range map[string]Text{
		"empty":   {},
		"content": {Font: "font.ttf", Size: 20, Content: "hello"},
	} {
		t.Run(name, func(t *testing.T) {
			world := core.NewWorld()
			entity, err := world.NewEntity(src)
			if err != nil {
				t.Fatal(err)
			}
			err = TextLayoutSystem(&core.Context{World: world})
			if err == nil || !strings.Contains(err.Error(), "loader") {
				t.Fatalf("missing loader error = %v", err)
			}
			if entity.HasComponent[ComputedText](world) {
				t.Fatal("layout was attached without a loader")
			}
		})
	}
}

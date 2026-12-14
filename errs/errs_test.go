package errs

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"testing"
)

func TestNewfRendersSingleLine(t *testing.T) {
	err := Newf("animation", "Track.Validate", "track %q fps must be finite and positive, got %v", "leg", -1)
	want := `package: animation, call: Track.Validate, message: track "leg" fps must be finite and positive, got -1`
	if got := err.Error(); got != want {
		t.Fatalf("Error() = %q, want %q", got, want)
	}
	if f := Chain(err); len(f) != 1 || f[0].Package != "animation" || f[0].Call != "Track.Validate" {
		t.Fatalf("Chain() = %+v, want one animation/Track.Validate frame", f)
	}
}

func TestWrapfChainsFramesOnSeparateLines(t *testing.T) {
	leaf := Newf("animation", "Track.Validate", "track %q fps must be finite and positive, got %v", "leg", -1)
	mid := Wrapf("animation", "State.Validate", leaf, "track %q", "leg")
	top := Wrapf("animation", "Set.Validate", mid, "state %q", "run")
	want := `package: animation, call: Set.Validate, message: state "run"
package: animation, call: State.Validate, message: track "leg"
package: animation, call: Track.Validate, message: track "leg" fps must be finite and positive, got -1`
	if got := top.Error(); got != want {
		t.Fatalf("Error() = %q, want %q", got, want)
	}
	if strings.HasSuffix(top.Error(), "\n") {
		t.Fatal("rendered error must not end with a newline")
	}
	frames := Chain(top)
	if len(frames) != 3 {
		t.Fatalf("Chain() returned %d frames, want 3", len(frames))
	}
	for i, wantCall := range []string{"Set.Validate", "State.Validate", "Track.Validate"} {
		if frames[i].Call != wantCall {
			t.Fatalf("frames[%d].Call = %q, want %q", i, frames[i].Call, wantCall)
		}
	}
}

func TestWrapWithoutMessageOmitsMessageField(t *testing.T) {
	err := Wrap("asset", "NewLoader", fs.ErrNotExist)
	want := "package: asset, call: NewLoader\nfile does not exist"
	if got := err.Error(); got != want {
		t.Fatalf("Error() = %q, want %q", got, want)
	}
}

func TestWrapNilReturnsNil(t *testing.T) {
	if err := Wrap("asset", "NewLoader", nil); err != nil {
		t.Fatalf("Wrap(nil) = %v, want nil", err)
	}
	if err := Wrapf("asset", "NewLoader", nil, "context"); err != nil {
		t.Fatalf("Wrapf(nil) = %v, want nil", err)
	}
}

func TestWrappingPreservesIdentity(t *testing.T) {
	sentinel := errors.New("resource is not registered")
	err := Wrapf("core", "World.Resource", Wrap("core", "resolve", sentinel), "entity %d", 7)
	if !errors.Is(err, sentinel) {
		t.Fatal("errors.Is lost the sentinel through the frame chain")
	}
	var f Frame
	if !errors.As(err, &f) {
		t.Fatal("errors.As did not find a Frame")
	}
	if f.Call != "World.Resource" || f.Message != "entity 7" {
		t.Fatalf("errors.As frame = %+v, want outermost World.Resource frame", f)
	}
	if errors.Is(err, fs.ErrNotExist) {
		t.Fatal("sanity check: unrelated sentinel matched")
	}
}

func TestChainStopsAtForeignError(t *testing.T) {
	err := Wrap("asset", "Loader.Load", fmt.Errorf("open file: %w", fs.ErrNotExist))
	frames := Chain(err)
	if len(frames) != 1 || frames[0].Call != "Loader.Load" {
		t.Fatalf("Chain() = %+v, want a single Loader.Load frame", frames)
	}
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("errors.Is lost the foreign error")
	}
}

func TestParseRoundTrip(t *testing.T) {
	leaf := Newf("audio", "Settings.Validate", "settings volume must be finite and in [0, 1], got %v", -2)
	top := Wrapf("audio", "Preferences.Validate", leaf, "master volume")
	for i, line := range strings.Split(top.Error(), "\n") {
		f, ok := Parse(line)
		if !ok {
			t.Fatalf("Parse(%q) failed", line)
		}
		want := Chain(top)[i]
		if f.Package != want.Package || f.Call != want.Call || f.Message != want.Message {
			t.Fatalf("Parse(%q) = %+v, want %+v", line, f, want)
		}
	}
	// A message containing the field separators must survive verbatim.
	if f, _ := Parse(`package: audio, call: Settings.Validate, message: in [0, 1], got -2`); f.Message != "in [0, 1], got -2" {
		t.Fatalf("message with delimiters = %q, want verbatim", f.Message)
	}
	if _, ok := Parse("not a frame"); ok {
		t.Fatal("Parse accepted a line without the package field")
	}
	if _, ok := Parse("package: audio"); ok {
		t.Fatal("Parse accepted a line without the call field")
	}
}

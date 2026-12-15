package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestModulePathFor(t *testing.T) {
	cases := []struct {
		dir  string
		want string
	}{
		{filepath.Join("some", "path", "mygame"), "mygame"},
		{filepath.Join("some", "path", "My Game!"), "my-game"},
		{"cool_project-2", "cool_project-2"},
		{"...", "mygame"},
	}
	for _, c := range cases {
		if got := modulePathFor(c.dir); got != c.want {
			t.Errorf("modulePathFor(%q) = %q, want %q", c.dir, got, c.want)
		}
	}
}

func TestNewProject(t *testing.T) {
	target := filepath.Join(t.TempDir(), "mygame")
	if err := newProject(target, "example.com/test"); err != nil {
		t.Fatalf("newProject: %v", err)
	}

	for _, name := range []string{"go.mod", "cmd/game/main.go", "internal/game/game.go", "README.md"} {
		if _, err := os.Stat(filepath.Join(target, filepath.FromSlash(name))); err != nil {
			t.Errorf("expected %s to exist: %v", name, err)
		}
	}

	gomod, err := os.ReadFile(filepath.Join(target, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(gomod), "module example.com/test") {
		t.Errorf("go.mod does not contain the module path:\n%s", gomod)
	}

	main, err := os.ReadFile(filepath.Join(target, "cmd", "game", "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(main), "example.com/test/internal/game") {
		t.Errorf("main.go does not import the rewritten module path:\n%s", main)
	}
	if strings.Contains(string(main), starterModule) {
		t.Errorf("main.go still contains the placeholder module path:\n%s", main)
	}

	if err := newProject(target, "example.com/again"); err == nil {
		t.Error("newProject on a non-empty directory should fail")
	}
}

func TestNewProjectRefusesFile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "occupied")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := newProject(file, "example.com/test"); err == nil {
		t.Error("newProject on an existing file should fail")
	}
}

func TestGoMod(t *testing.T) {
	got := goMod("example.com/test")
	if !strings.HasPrefix(got, "module example.com/test\n\ngo ") {
		t.Errorf("goMod missing module/go directives:\n%s", got)
	}
}

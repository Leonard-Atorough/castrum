package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestButlerArgs(t *testing.T) {
	cfg := Config{Itch: ItchConfig{
		User:     "leonard",
		Project:  "my-game",
		Channels: map[string]string{"web": "html5"},
	}}
	got := butlerArgs(cfg, "web", "dist/web")
	want := []string{"push", "dist/web", "leonard/my-game:html5"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("butlerArgs = %v, want %v", got, want)
	}
}

func TestRequireItch(t *testing.T) {
	full := Config{Itch: ItchConfig{
		User:     "leonard",
		Project:  "my-game",
		Channels: map[string]string{"web": "html5"},
	}}
	if err := requireItch(full, "web"); err != nil {
		t.Errorf("valid config rejected: %v", err)
	}
	if err := requireItch(Config{}, "web"); err == nil || !strings.Contains(err.Error(), "user and project") {
		t.Errorf("missing user/project: got %v", err)
	}
	noChannel := full
	noChannel.Itch.Channels = map[string]string{}
	if err := requireItch(noChannel, "web"); err == nil || !strings.Contains(err.Error(), `"web"`) {
		t.Errorf("missing channel: got %v", err)
	}
}

func TestPushTargetWithStubButler(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("stub butler is a shell script")
	}
	dir := t.TempDir()

	proj := filepath.Join(dir, "proj")
	if err := os.MkdirAll(filepath.Join(proj, "dist", "web"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(proj, "dist", "web", "index.html"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	config := "[itch]\nuser = \"leonard\"\nproject = \"my-game\"\n[itch.channels]\nweb = \"html5\"\n"
	if err := os.WriteFile(filepath.Join(proj, "castrum.toml"), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}

	argsFile := filepath.Join(dir, "args.txt")
	stubBin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(stubBin, 0o755); err != nil {
		t.Fatal(err)
	}
	stub := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"" + argsFile + "\"\n"
	if err := os.WriteFile(filepath.Join(stubBin, "butler"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", stubBin+string(os.PathListSeparator)+os.Getenv("PATH"))

	t.Chdir(proj)
	if err := pushTarget("web"); err != nil {
		t.Fatalf("pushTarget: %v", err)
	}
	data, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.TrimSpace(string(data)), "push\ndist/web\nleonard/my-game:html5"; got != want {
		t.Errorf("butler called with %q, want %q", got, want)
	}
}

func TestPushTargetMissingBuild(t *testing.T) {
	dir := t.TempDir()
	config := "[itch]\nuser = \"leonard\"\nproject = \"my-game\"\n[itch.channels]\nweb = \"html5\"\n"
	if err := os.WriteFile(filepath.Join(dir, "castrum.toml"), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	err := pushTarget("web")
	if err == nil || !strings.Contains(err.Error(), "castrum build web") {
		t.Errorf("expected missing-build error, got %v", err)
	}
}

func TestPushAllSkipsUnbuiltTargets(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("stub butler is a shell script")
	}
	dir := t.TempDir()

	proj := filepath.Join(dir, "proj")
	if err := os.MkdirAll(filepath.Join(proj, "dist", "web"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(proj, "dist", "web", "index.html"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	config := "[itch]\nuser = \"leonard\"\nproject = \"my-game\"\n[itch.channels]\nweb = \"html5\"\nwindows = \"windows\"\n"
	if err := os.WriteFile(filepath.Join(proj, "castrum.toml"), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}

	argsFile := filepath.Join(dir, "args.txt")
	stubBin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(stubBin, 0o755); err != nil {
		t.Fatal(err)
	}
	stub := "#!/bin/sh\nprintf '%s\n' \"$@\" >> \"" + argsFile + "\"\n"
	if err := os.WriteFile(filepath.Join(stubBin, "butler"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", stubBin+string(os.PathListSeparator)+os.Getenv("PATH"))

	t.Chdir(proj)
	if err := pushAll(); err != nil {
		t.Fatalf("pushAll: %v", err)
	}
	data, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.TrimSpace(string(data)), "push\ndist/web\nleonard/my-game:html5"; got != want {
		t.Errorf("butler called with %q, want only the web push %q", got, want)
	}
}

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "castrum.toml")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadConfig(t *testing.T) {
	path := writeConfig(t, `
[game]
title = "My Game"
main  = "./cmd/game"

[itch]
user    = "leonard"
project = "my-game"

[itch.channels]
web = "html5"
`)
	cfg, err := loadConfig(path)
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if cfg.Game.Title != "My Game" || cfg.Game.Main != "./cmd/game" {
		t.Errorf("game config = %+v", cfg.Game)
	}
	if cfg.Itch.User != "leonard" || cfg.Itch.Project != "my-game" {
		t.Errorf("itch config = %+v", cfg.Itch)
	}
	if cfg.Itch.Channels["web"] != "html5" {
		t.Errorf("channels = %v", cfg.Itch.Channels)
	}
}

func TestLoadConfigDefaults(t *testing.T) {
	cfg, err := loadConfig(writeConfig(t, ""))
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if cfg.Game.Main != defaultMainPkg || cfg.Game.Title != defaultTitle {
		t.Errorf("defaults not applied: %+v", cfg.Game)
	}
}

func TestLoadConfigUnknownKey(t *testing.T) {
	_, err := loadConfig(writeConfig(t, "[game]\ntitel = \"typo\"\n"))
	if err == nil || !strings.Contains(err.Error(), "unknown keys") {
		t.Errorf("expected unknown-keys error, got %v", err)
	}
}

func TestLoadConfigMissing(t *testing.T) {
	_, err := loadConfig(filepath.Join(t.TempDir(), "nope.toml"))
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected not-exist error, got %v", err)
	}
}

func TestConfigOrDefaultMissing(t *testing.T) {
	cfg, err := configOrDefault(filepath.Join(t.TempDir(), "nope.toml"))
	if err != nil {
		t.Fatalf("configOrDefault: %v", err)
	}
	if cfg.Game.Main != defaultMainPkg || cfg.Game.Title != defaultTitle {
		t.Errorf("defaults not applied: %+v", cfg.Game)
	}
}

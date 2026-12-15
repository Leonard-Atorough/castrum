package main

import (
	"strings"
	"testing"
)

func TestSelectTargets(t *testing.T) {
	all, err := selectTargets("")
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != len(desktopTargets) {
		t.Errorf("default matrix = %d targets, want %d", len(all), len(desktopTargets))
	}

	sub, err := selectTargets("windows, macos")
	if err != nil {
		t.Fatal(err)
	}
	if len(sub) != 3 { // windows/amd64 + darwin/amd64 + darwin/arm64
		t.Errorf("selectTargets(windows, macos) = %v", sub)
	}
	for _, tg := range sub {
		if tg.dir == "linux" {
			t.Errorf("linux should be filtered out: %v", sub)
		}
	}

	if _, err := selectTargets("amiga"); err == nil || !strings.Contains(err.Error(), "amiga") {
		t.Errorf("expected unknown-OS error, got %v", err)
	}
}

func TestDesktopBinaryName(t *testing.T) {
	if got := desktopBinaryName(buildTarget{goos: "windows", goarch: "amd64", dir: "windows"}); got != "game-amd64.exe" {
		t.Errorf("windows name = %q", got)
	}
	if got := desktopBinaryName(buildTarget{goos: "darwin", goarch: "arm64", dir: "macos"}); got != "game-arm64" {
		t.Errorf("darwin name = %q", got)
	}
}

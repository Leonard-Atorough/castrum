package main

import (
	"strings"
	"testing"
)

func TestRenderIndex(t *testing.T) {
	page, err := renderIndex(webOptions{Main: "./cmd/game", Out: "dist/web", Title: "My Game", Width: 960, Height: 540})
	if err != nil {
		t.Fatalf("renderIndex: %v", err)
	}
	for _, want := range []string{
		"<title>My Game</title>",
		`width="960"`,
		`height="540"`,
		`src="wasm_exec.js"`,
		`fetch("game.wasm")`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("index.html missing %q:\n%s", want, page)
		}
	}
}

func TestRenderIndexEscapesTitle(t *testing.T) {
	page, err := renderIndex(webOptions{Title: "<script>alert(1)</script>"})
	if err != nil {
		t.Fatalf("renderIndex: %v", err)
	}
	if strings.Contains(page, "<script>alert(1)</script>") {
		t.Errorf("title was not escaped:\n%s", page)
	}
}

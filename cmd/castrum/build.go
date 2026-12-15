package main

import (
	"fmt"
)

const (
	defaultMainPkg = "./cmd/game"
	defaultOut     = "dist/web"
	defaultTitle   = "Castrum Game"
	defaultWidth   = 1280
	defaultHeight  = 720
)

func cmdBuild(args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Print("Usage: castrum build <target> [flags]\n\nTargets:\n  web   Build the game for the browser (wasm + index.html)\n")
		if len(args) == 0 {
			return fmt.Errorf("no build target given")
		}
		return nil
	}
	switch args[0] {
	case "web":
		return cmdBuildWeb(args[1:])
	default:
		return fmt.Errorf("unknown build target %q", args[0])
	}
}

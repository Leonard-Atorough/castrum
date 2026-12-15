// Command castrum is the command-line tool for Castrum game projects.
package main

import (
	"fmt"
	"os"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "castrum:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		printUsage()
		return fmt.Errorf("no command given")
	}
	switch args[0] {
	case "new":
		return cmdNew(args[1:])
	case "build":
		return cmdBuild(args[1:])
	case "push":
		return cmdPush(args[1:])
	case "help", "-h", "--help":
		printUsage()
		return nil
	default:
		printUsage()
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func printUsage() {
	fmt.Print(`castrum - the Castrum game engine command-line tool

Usage:
  castrum <command> [flags]

Commands:
  new <directory>   Create a new Castrum game project from the starter template
  build web         Build the game for the browser (wasm + index.html)
  build desktop     Cross-compile for windows, linux and macos
  push web          Push dist/web to itch.io via butler (also: windows, linux, macos, all)
  help              Show this help

Run "castrum <command> -h" for command-specific flags.
`)
}

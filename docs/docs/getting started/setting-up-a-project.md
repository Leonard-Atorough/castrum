---
sidebar_position: 1
---

# Setting up a project

Before we can start coding anything we need to ensure we have some prerequisites installed, like Go and an IDE.

## The Go Programming Language

Castrum is built in Go. A basic knowledge of Go is recommended when using the engine. Fortunately, Go is a relatively easy language to pick up.

You can download Go from the official site, [here](https://go.dev) and follow the instructions. Castrum requires Go 1.27.2 or newer and we aim to always keep up with the latest Go releases.

Once Go is installed, you can verify it by running `go version` in your terminal.

On Linux and FreeBSD, you'll also need a graphical environment and runtime libraries. See the [Ebitengine installation guide](https://ebitengine.org/en/documents/install.html) for the platform-specific requirements.

### New to Go?

If you're new to Go we recommend checking out a few learning resources:

- [A Tour of Go](https://go.dev/tour/welcome/1)
- [Go by Example](https://gobyexample.com)
- [Effective Go](https://go.dev/doc/effective_go)
- [Official learning resources](https://go.dev/learn)

You don't need to be an expert or digest the full Go ecosystem to get started but understanding the memory model, pointers, and slices will prevent you from coding yourself into a conundrum. Fortunately, Go is also a fairly forgiving language. Its compiler gives helpful errors and its runtime checks help catch mistakes early.

## IDE

Castrum doesn't require a specific IDE, but using one with Go support will make development easier. Popular choices include VS Code, with the [Go extension](https://marketplace.visualstudio.com/items?itemName=golang.Go), and [GoLand](https://www.jetbrains.com/go/) for a more integrated experience. VS Code is lightweight, customisable and free but this comes at the cost of some advanced features found in GoLand. GoLand offers more built-in tools for Go development and debugging but is not free.

## Your first Castrum project

The fastest way to start is the `castrum` command-line tool, which scaffolds a ready-to-run project, builds it for the browser or desktop, and publishes it to itch.io.

### Install the castrum CLI

```bash
go install github.com/Leonard-Atorough/castrum/cmd/castrum@latest
```

To install a specific release, append its version, for example `@v0.5.0`. The command installs a binary named `castrum` into Go's bin directory, so make sure that directory is on your `PATH`:

- Unix/macOS: `export PATH="$PATH:$(go env GOPATH)/bin"`
- Windows (PowerShell): `$env:PATH += ";$env:USERPROFILE\go\bin"`

Verify the install with `castrum help`.

### Create a project with castrum new

```bash
castrum new mygame
cd mygame
go mod tidy
go run ./cmd/game
```

`castrum new` creates a project from the built-in starter template: a `cmd/game` entry point, an `internal/game` package with a small playable example, a generated `go.mod`, and a `castrum.toml` for build and publish settings. The blue square starts in the center of the window; move it with **WASD**. Close the window to stop the program.

Use `--module` to set a different Go module path, for example `castrum new --module github.com/you/mygame mygame` (flags come before the directory). Run `castrum new -h` for all flags.

### Setting up manually

If you prefer not to use the CLI, create the project by hand. Make an empty directory, initialize a Go module, and add Castrum:

```bash
mkdir castrumProject && cd castrumProject
go mod init castrumProject
go get github.com/Leonard-Atorough/castrum
```

Then create a file called `main.go` at the root of your project:

```go
package main

import (
	"github.com/Leonard-Atorough/castrum"
	"github.com/Leonard-Atorough/castrum/ebitrun"
)

func main() {
	g := castrum.New(castrum.WithTitle("Hello World"))
	// You can add systems, configure the world, or set up other game settings here before running the game.
	ebitrun.New().Run(g)
}
```

Don't worry too much about the syntax right now. Run `go mod tidy` from the project root to download the remaining dependencies, then run the program with `go run .`. An empty window titled "Hello World" should open. Close it to stop the program.

That's it. We have now set up a basic Castrum project. Next, we'll talk about the main entry points of every castrum project: the `Game` and `World` structs.

package main

import (
	"flag"
	"fmt"
	"html/template"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// defaultMainPkg is the game's main package in the starter layout.
const (
	defaultMainPkg = "./cmd/game"
	defaultOut     = "dist/web"
	defaultTitle   = "Castrum Game"
	defaultWidth   = 1280
	defaultHeight  = 720
)

type webOptions struct {
	Main   string
	Out    string
	Title  string
	Width  int
	Height int
}

func cmdBuildWeb(args []string) error {
	flags := flag.NewFlagSet("build web", flag.ContinueOnError)
	main := flags.String("main", defaultMainPkg, "game main package to build")
	out := flags.String("out", defaultOut, "output directory for the web build")
	title := flags.String("title", defaultTitle, "page title of the generated index.html")
	width := flags.Int("width", defaultWidth, "canvas width in pixels")
	height := flags.Int("height", defaultHeight, "canvas height in pixels")
	flags.Usage = func() {
		fmt.Fprint(flags.Output(), "Usage: castrum build web [flags]\n\nBuilds the game for the browser as a wasm binary plus an index.html shell.\n\nFlags:\n")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		return err
	}
	o := webOptions{Main: *main, Out: *out, Title: *title, Width: *width, Height: *height}
	if flags.NArg() != 0 {
		flags.Usage()
		return fmt.Errorf("expected no positional arguments")
	}
	if o.Width <= 0 || o.Height <= 0 {
		return fmt.Errorf("canvas size %dx%d is not positive", o.Width, o.Height)
	}
	if err := buildWeb(o); err != nil {
		return fmt.Errorf("build web: %w", err)
	}
	fmt.Printf("Web build written to %s\nServe that directory over HTTP and open index.html in a browser, e.g.:\n  cd %s && python -m http.server\n", o.Out, o.Out)
	return nil
}

// buildWeb compiles the game to wasm and writes game.wasm, wasm_exec.js, and
// index.html into o.Out.
func buildWeb(o webOptions) error {
	if err := os.MkdirAll(o.Out, 0o755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}

	wasm := filepath.Join(o.Out, "game.wasm")
	build := exec.Command("go", "build", "-o", wasm, o.Main)
	build.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm")
	build.Stdout, build.Stderr = os.Stdout, os.Stderr
	if err := build.Run(); err != nil {
		return fmt.Errorf("compile %s: %w", o.Main, err)
	}

	if err := copyWasmExec(o.Out); err != nil {
		return err
	}

	page, err := renderIndex(o)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(o.Out, "index.html"), []byte(page), 0o644); err != nil {
		return fmt.Errorf("write index.html: %w", err)
	}
	return nil
}

// copyWasmExec copies the Go runtime's wasm_exec.js loader into out.
func copyWasmExec(out string) error {
	goroot, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		return fmt.Errorf("go env GOROOT: %w", err)
	}
	src := filepath.Join(strings.TrimSpace(string(goroot)), "lib", "wasm", "wasm_exec.js")
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("open %s: %w", src, err)
	}
	defer in.Close()
	dst, err := os.Create(filepath.Join(out, "wasm_exec.js"))
	if err != nil {
		return fmt.Errorf("create wasm_exec.js: %w", err)
	}
	defer dst.Close()
	if _, err := io.Copy(dst, in); err != nil {
		return fmt.Errorf("copy wasm_exec.js: %w", err)
	}
	return nil
}

// indexTemplate is the HTML shell for the web build. Ebitengine drives the
// canvas; the shell only loads wasm_exec.js and starts the binary.
var indexTemplate = template.Must(template.New("index").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}}</title>
<style>
  html, body { margin: 0; height: 100%; background: #000; display: flex; align-items: center; justify-content: center; }
  canvas { background: #000; }
</style>
</head>
<body>
<canvas id="canvas" width="{{.Width}}" height="{{.Height}}"></canvas>
<script src="wasm_exec.js"></script>
<script>
  const go = new Go();
  WebAssembly.instantiateStreaming(fetch("game.wasm"), go.importObject).then((result) => {
    go.run(result.instance);
  }).catch((err) => {
    document.body.innerHTML = "<p>Failed to load the game: " + err + "</p>";
  });
</script>
</body>
</html>
`))

func renderIndex(o webOptions) (string, error) {
	var b strings.Builder
	if err := indexTemplate.Execute(&b, o); err != nil {
		return "", fmt.Errorf("render index.html: %w", err)
	}
	return b.String(), nil
}

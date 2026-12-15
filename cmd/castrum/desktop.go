package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// buildTarget is one desktop build: a GOOS/GOARCH pair plus the dist/
// directory it lands in (macos, not darwin, to match itch vocabulary).
type buildTarget struct {
	goos   string
	goarch string
	dir    string
}

// desktopTargets is the default cross-compile matrix for `build desktop`.
// Builds run with CGO_ENABLED=0, which Ebitengine supports, so no cross
// toolchain is needed.
var desktopTargets = []buildTarget{
	{goos: "windows", goarch: "amd64", dir: "windows"},
	{goos: "linux", goarch: "amd64", dir: "linux"},
	{goos: "darwin", goarch: "amd64", dir: "macos"},
	{goos: "darwin", goarch: "arm64", dir: "macos"},
}

func cmdBuildDesktop(args []string) error {
	flags := flag.NewFlagSet("build desktop", flag.ContinueOnError)
	main := flags.String("main", "", "game main package (default: castrum.toml [game] main, else ./cmd/game)")
	only := flags.String("targets", "", "comma-separated OS names to build (default: windows,linux,macos)")
	flags.Usage = func() {
		fmt.Fprint(flags.Output(), "Usage: castrum build desktop [flags]\n\nCross-compiles the game into dist/<os>/ for each target OS.\n\nFlags:\n")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		flags.Usage()
		return fmt.Errorf("expected no positional arguments")
	}

	cfg, err := configOrDefault(configPath)
	if err != nil {
		return err
	}
	mainPkg := cfg.Game.Main
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "main" {
			mainPkg = *main
		}
	})

	targets, err := selectTargets(*only)
	if err != nil {
		return err
	}
	for _, t := range targets {
		out, err := buildDesktop(mainPkg, t)
		if err != nil {
			return fmt.Errorf("build %s/%s: %w", t.goos, t.goarch, err)
		}
		fmt.Println("built", out)
	}
	return nil
}

func selectTargets(only string) ([]buildTarget, error) {
	if only == "" {
		return desktopTargets, nil
	}
	want := map[string]bool{}
	for _, name := range strings.Split(only, ",") {
		switch name = strings.TrimSpace(name); name {
		case "windows", "linux", "macos":
			want[name] = true
		default:
			return nil, fmt.Errorf("unknown target OS %q (want windows, linux or macos)", name)
		}
	}
	var out []buildTarget
	for _, t := range desktopTargets {
		if want[t.dir] {
			out = append(out, t)
		}
	}
	return out, nil
}

func desktopBinaryName(t buildTarget) string {
	name := "game-" + t.goarch
	if t.goos == "windows" {
		name += ".exe"
	}
	return name
}

func buildDesktop(mainPkg string, t buildTarget) (string, error) {
	dir := filepath.Join("dist", t.dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create output directory: %w", err)
	}
	out := filepath.Join(dir, desktopBinaryName(t))
	cmd := exec.Command("go", "build", "-o", out, mainPkg)
	cmd.Env = append(os.Environ(), "GOOS="+t.goos, "GOARCH="+t.goarch, "CGO_ENABLED=0")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("compile %s: %w", mainPkg, err)
	}
	return out, nil
}

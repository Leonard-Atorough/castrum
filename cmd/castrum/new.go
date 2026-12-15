package main

import (
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/Leonard-Atorough/castrum/cmd/castrum/internal/starter"
)

// starterModule is the placeholder module path in the starter template,
// replaced with the new project's module path on scaffold.
const starterModule = "example.com/mygame"

// templateRoot is the embedded template's root directory inside
// [starter.FS].
const templateRoot = "_template"

func cmdNew(args []string) error {
	flags := flag.NewFlagSet("new", flag.ContinueOnError)
	module := flags.String("module", "", "Go module path for the new project (default: derived from the directory name)")
	flags.Usage = func() {
		fmt.Fprint(flags.Output(), "Usage: castrum new [--module path] <directory>\n\nCreates a new Castrum game project in <directory> from the starter template.\n\nFlags:\n")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 1 {
		flags.Usage()
		return fmt.Errorf("expected exactly one directory argument")
	}

	dir := flags.Arg(0)
	mod := *module
	if mod == "" {
		mod = modulePathFor(dir)
	}
	if err := newProject(dir, mod); err != nil {
		return fmt.Errorf("create project: %w", err)
	}

	fmt.Printf("Created Castrum project in %s (module %s)\n\nNext steps:\n  cd %s\n  go mod tidy\n  go run ./cmd/game\n", dir, mod, dir)
	return nil
}

// newProject writes the embedded starter template into dir and generates a
// go.mod for module. dir must not exist or be an empty directory.
func newProject(dir, module string) error {
	if info, err := os.Stat(dir); err == nil {
		if !info.IsDir() {
			return fmt.Errorf("%s exists and is not a directory", dir)
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return fmt.Errorf("read %s: %w", dir, err)
		}
		if len(entries) > 0 {
			return fmt.Errorf("directory %s is not empty", dir)
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("stat %s: %w", dir, err)
	}

	err := fs.WalkDir(starter.FS, templateRoot, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(templateRoot, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		target := filepath.Join(dir, filepath.FromSlash(rel))
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := starter.FS.ReadFile(path)
		if err != nil {
			return err
		}
		if filepath.ToSlash(rel) == "cmd/game/main.go" {
			data = []byte(strings.ReplaceAll(string(data), starterModule, module))
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		return fmt.Errorf("write template: %w", err)
	}

	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(goMod(module)), 0o644); err != nil {
		return fmt.Errorf("write go.mod: %w", err)
	}
	return nil
}

// goMod renders the go.mod for a scaffolded project. Only the module path and
// a floor go directive are written; `go mod tidy` resolves the castrum
// dependency and raises the go directive to whatever the engine requires.
func goMod(module string) string {
	return "module " + module + "\n\ngo 1.21\n"
}

// modulePathFor derives a Go module path from a target directory: the base
// name of the directory, lowercased, with characters invalid in a module path
// element replaced by '-'. A directory of "." falls back to the working
// directory's base name.
func modulePathFor(dir string) string {
	base := filepath.Base(filepath.Clean(dir))
	if base == "." || base == string(filepath.Separator) {
		if wd, err := os.Getwd(); err == nil {
			base = filepath.Base(wd)
		}
	}
	name := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '.', r == '_':
			return r
		default:
			return '-'
		}
	}, strings.ToLower(base))
	name = strings.Trim(name, "-.")
	if name == "" {
		name = "mygame"
	}
	return name
}

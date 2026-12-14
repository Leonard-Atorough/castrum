package starter

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// TestTemplateInSyncWithStarter fails when the embedded copy of the starter
// template drifts from templates/starter. go.mod and go.sum are excluded: the
// CLI generates go.mod and `go mod tidy` produces go.sum.
func TestTemplateInSyncWithStarter(t *testing.T) {
	diskRoot := filepath.Join("..", "..", "..", "..", "templates", "starter")
	if _, err := os.Stat(diskRoot); err != nil {
		t.Skipf("templates/starter not found at %s: %v", diskRoot, err)
	}

	disk := map[string]string{}
	err := filepath.WalkDir(diskRoot, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(diskRoot, path)
		if err != nil {
			return err
		}
		switch filepath.ToSlash(rel) {
		case "go.mod", "go.sum":
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		disk[filepath.ToSlash(rel)] = string(data)
		return nil
	})
	if err != nil {
		t.Fatalf("walk templates/starter: %v", err)
	}

	embedded := map[string]string{}
	err = fs.WalkDir(FS, templateRootForTest(), func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(templateRootForTest(), path)
		if err != nil {
			return err
		}
		data, err := FS.ReadFile(path)
		if err != nil {
			return err
		}
		embedded[filepath.ToSlash(rel)] = string(data)
		return nil
	})
	if err != nil {
		t.Fatalf("walk embedded FS: %v", err)
	}

	for name, want := range disk {
		got, ok := embedded[name]
		if !ok {
			t.Errorf("templates/starter/%s is missing from the embedded template", name)
			continue
		}
		if got != want {
			t.Errorf("templates/starter/%s differs from the embedded copy; update cmd/castrum/internal/starter/_template", name)
		}
	}
	for name := range embedded {
		if _, ok := disk[name]; !ok {
			t.Errorf("embedded template file %s does not exist in templates/starter; remove it from cmd/castrum/internal/starter/_template", name)
		}
	}
}

func templateRootForTest() string { return "_template" }

package spritesheet

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Leonard-Atorough/castrum/asset"
)

func TestFromAesprite(t *testing.T) {
	tests := []struct {
		name    string
		fixture string
		parse   func(asset.ID, io.Reader) (*asset.Sheet, error)
		regions map[string]asset.SheetRegion
		empty   string
	}{
		{
			name:    "hash",
			fixture: filepath.Join("testdata", "aseprite-hash.json"),
			parse:   FromAespriteJSON,
			empty:   `{"frames": {}}`,
			regions: map[string]asset.SheetRegion{
				"walk 0.aseprite": {X: 0, Y: 0, W: 16, H: 24},
				"walk 1.aseprite": {X: 16, Y: 0, W: 16, H: 24},
			},
		},
		{
			name:    "array",
			fixture: filepath.Join("testdata", "aseprite-array.json"),
			parse:   FromAespriteArray,
			empty:   `{"frames": []}`,
			regions: map[string]asset.SheetRegion{
				"walk 0.aseprite": {X: 0, Y: 0, W: 16, H: 24},
				"walk 1.aseprite": {X: 16, Y: 0, W: 16, H: 24},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, err := os.ReadFile(tt.fixture)
			if err != nil {
				t.Fatal(err)
			}

			t.Run("valid", func(t *testing.T) {
				got, err := tt.parse("sprites/walk.png", strings.NewReader(string(data)))
				if err != nil {
					t.Fatal(err)
				}
				if got == nil || got.Texture != "sprites/walk.png" || !reflect.DeepEqual(got.Regions, tt.regions) {
					t.Fatalf("got sheet %#v, want texture %q and regions %#v", got, "sprites/walk.png", tt.regions)
				}
			})

			if tt.name == "array" {
				t.Run("empty filename uses index", func(t *testing.T) {
					input := strings.Replace(string(data), `"filename": "walk 0.aseprite"`, `"filename": ""`, 1)
					got, err := tt.parse("sprites/walk.png", strings.NewReader(input))
					if err != nil {
						t.Fatal(err)
					}
					if _, ok := got.Regions["0"]; !ok || len(got.Regions) != 2 {
						t.Fatalf("got regions %#v, want index 0 and the named frame", got.Regions)
					}
				})
				t.Run("duplicate filenames", func(t *testing.T) {
					input := strings.Replace(string(data), `"filename": "walk 1.aseprite"`, `"filename": "walk 0.aseprite"`, 1)
					if got, err := tt.parse("sprites/walk.png", strings.NewReader(input)); err == nil || got != nil {
						t.Fatalf("got sheet %#v and error %v, want nil sheet and error", got, err)
					}
				})
			}

			for _, invalid := range []struct {
				name    string
				data    string
				message string
			}{
				{"negative width", strings.Replace(string(data), `"w": 16`, `"w": -16`, 1), "dimensions"},
				{"negative height", strings.Replace(string(data), `"h": 24`, `"h": -24`, 1), "dimensions"},
				{"negative x", strings.Replace(string(data), `"frame": { "x": 0`, `"frame": { "x": -1`, 1), "coordinates"},
				{"negative y", strings.Replace(string(data), `"frame": { "x": 0, "y": 0`, `"frame": { "x": 0, "y": -1`, 1), "coordinates"},
				{"empty frames", tt.empty, ""},
				{"malformed JSON", `{"frames":`, ""},
				{"additional JSON", string(data) + ` {}`, ""},
				{"trailing garbage", string(data) + ` garbage`, ""},
			} {
				t.Run(invalid.name, func(t *testing.T) {
					got, err := tt.parse("sprites/walk.png", strings.NewReader(invalid.data))
					if err == nil || got != nil {
						t.Fatalf("got sheet %#v and error %v, want nil sheet and error", got, err)
					}
					if invalid.message != "" && !strings.Contains(err.Error(), invalid.message) {
						t.Fatalf("got error %q, want %q", err, invalid.message)
					}
				})
			}

			for _, texture := range []asset.ID{"", "../walk.png"} {
				t.Run("invalid texture "+string(texture), func(t *testing.T) {
					got, err := tt.parse(texture, strings.NewReader(string(data)))
					if err == nil || got != nil {
						t.Fatalf("got sheet %#v and error %v, want nil sheet and error", got, err)
					}
				})
			}
		})
	}
}

func TestAespriteDecodeErrors(t *testing.T) {
	tests := []struct {
		name     string
		parse    func(asset.ID, io.Reader) (*asset.Sheet, error)
		input    string
		guidance string
	}{
		{"hash given array", FromAespriteJSON, `{"frames":[]}`, "FromAespriteArray"},
		{"array given hash", FromAespriteArray, `{"frames":{}}`, "FromAespriteJSON"},
		{"hash unrelated type", FromAespriteJSON, `{"meta":{"image":1}}`, ""},
		{"array unrelated type", FromAespriteArray, `{"meta":{"image":1}}`, ""},
		{"hash invalid frames", FromAespriteJSON, `{"frames":1}`, ""},
		{"array invalid frames", FromAespriteArray, `{"frames":1}`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := tt.parse("sprites/walk.png", strings.NewReader(tt.input))
			var typeErr *json.UnmarshalTypeError
			if !errors.As(err, &typeErr) {
				t.Fatalf("got %v, want an UnmarshalTypeError", err)
			}
			if tt.guidance != "" && !strings.Contains(err.Error(), tt.guidance) {
				t.Fatalf("got %q, want guidance mentioning %s", err, tt.guidance)
			}
			if tt.guidance == "" && err != typeErr {
				t.Fatalf("got wrapped error %q, want original error", err)
			}
		})
	}
}

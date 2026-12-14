package spritesheet

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"

	"github.com/Leonard-Atorough/castrum/asset"
	"github.com/Leonard-Atorough/castrum/errs"
)

// FromAespriteJSON creates a sheet from Aseprite JSON Hash frame rectangles.
// Region names are the frame keys. Texture is a root-relative asset ID; the
// image is not loaded. Other frame and metadata fields are not retained.
// Data must contain one JSON value followed only by whitespace.
func FromAespriteJSON(texture asset.ID, data io.Reader) (*asset.Sheet, error) {
	var doc aespriteJSON
	if err := decodeAesprite(data, &doc); err != nil {
		return nil, err
	}

	regions, err := frameRegionsJSON(doc)
	if err != nil {
		return nil, err
	}

	sheet, err := asset.NewSheet(texture, regions)
	if err != nil {
		return nil, err
	}
	return sheet, nil
}

// FromAespriteArray creates a sheet from Aseprite JSON Array frame rectangles.
// Region names are frame filenames, or zero-based decimal indices when
// filenames are empty. Duplicate region names return an error. Texture is a
// root-relative asset ID; the image is not loaded. Other frame and metadata
// fields are not retained. Data must contain one JSON value followed only by
// whitespace.
func FromAespriteArray(texture asset.ID, data io.Reader) (*asset.Sheet, error) {
	var doc aespriteArray
	if err := decodeAesprite(data, &doc); err != nil {
		return nil, err
	}

	regions, err := frameRegionsArray(doc)
	if err != nil {
		return nil, err
	}

	sheet, err := asset.NewSheet(texture, regions)
	if err != nil {
		return nil, err
	}
	return sheet, nil
}

type aespriteFrame struct {
	// Filename is the exported frame name in JSON Array data.
	Filename string `json:"filename"`
	// Frame is the rectangle in the exported sheet.
	Frame rectJSON `json:"frame"`
	// Rotated reports whether the frame was rotated.
	Rotated bool `json:"rotated"`
	// Trimmed reports whether the frame was trimmed.
	Trimmed bool `json:"trimmed"`
	// SpriteSourceSize is the frame rectangle within the original sprite.
	SpriteSourceSize rectJSON `json:"spriteSourceSize"`
	// SourceSize is the original sprite size.
	SourceSize sizeJSON `json:"sourceSize"`
	// Duration is the frame duration in milliseconds.
	Duration int `json:"duration"`
}

type aespriteMeta struct {
	// App identifies the exporting application.
	App string `json:"app"`
	// Version is the exporter version.
	Version string `json:"version"`
	// Image is the exported sheet image name.
	Image string `json:"image"`
	// Format is the sheet pixel format.
	Format string `json:"format"`
	// Size is the sheet image size in pixels.
	Size sizeJSON `json:"size"`
	// Scale is the export scale.
	Scale string `json:"scale"`
}

type aespriteJSON struct {
	// Frames maps exported frame names to their data.
	Frames map[string]aespriteFrame `json:"frames"`
	// Meta holds information about the export.
	Meta aespriteMeta `json:"meta"`
}

func frameRegionsJSON(doc aespriteJSON) (map[string]asset.SheetRegion, error) {
	regions := make(map[string]asset.SheetRegion)
	var errList []error
	i := 0
	for name, frame := range doc.Frames {
		var err error
		if err = frame.Frame.validate(); err != nil {
			err = errs.Wrapf("spritesheet", "frameRegionsJSON", err, "frame %s", name)
			errList = append(errList, err)
			continue
		}
		regions[name] = asset.SheetRegion{
			X: frame.Frame.X,
			Y: frame.Frame.Y,
			W: frame.Frame.W,
			H: frame.Frame.H,
		}
		i++
	}
	return regions, errors.Join(errList...)
}

type aespriteArray struct {
	// Frames holds the exported frames in order.
	Frames []aespriteFrame `json:"frames"`
	// Meta holds information about the export.
	Meta aespriteMeta `json:"meta"`
}

func frameRegionsArray(doc aespriteArray) (map[string]asset.SheetRegion, error) {
	regions := make(map[string]asset.SheetRegion)
	var errList []error
	for i, frame := range doc.Frames {
		var err error
		if err = frame.Frame.validate(); err != nil {
			err = errs.Wrapf("spritesheet", "frameRegionsArray", err, "frame %d", i)
			errList = append(errList, err)
			continue
		}
		name := frame.Filename
		if name == "" {
			name = fmt.Sprintf("%d", i)
		}
		if _, exists := regions[name]; exists {
			errList = append(errList, errs.Newf("spritesheet", "frameRegionsArray", "frame %d: duplicate region name %q", i, name))
			continue
		}
		regions[name] = asset.SheetRegion{
			X: frame.Frame.X,
			Y: frame.Frame.Y,
			W: frame.Frame.W,
			H: frame.Frame.H,
		}
	}
	return regions, errors.Join(errList...)
}

type rectJSON struct {
	// X is the left coordinate in pixels.
	X int `json:"x"`
	// Y is the top coordinate in pixels.
	Y int `json:"y"`
	// W is the width in pixels.
	W int `json:"w"`
	// H is the height in pixels.
	H int `json:"h"`
}

func (r rectJSON) validate() error {
	if r.X < 0 || r.Y < 0 {
		return errs.Newf("spritesheet", "rectJSON.validate", "negative coordinates (%d, %d)", r.X, r.Y)
	}
	if r.W <= 0 || r.H <= 0 {
		return errs.Newf("spritesheet", "rectJSON.validate", "non-positive dimensions (%d, %d)", r.W, r.H)
	}
	return nil
}

type sizeJSON struct {
	// W is the width in pixels.
	W int `json:"w"`
	// H is the height in pixels.
	H int `json:"h"`
}

func decodeAesprite(data io.Reader, doc any) error {
	decoder := json.NewDecoder(data)
	if err := decoder.Decode(doc); err != nil {
		return wrapDecodeError(err)
	}
	var extra json.RawMessage
	if err := decoder.Decode(&extra); err != io.EOF {
		if err != nil {
			return err
		}
		return errs.Newf("spritesheet", "decodeAesprite", "unexpected additional JSON value")
	}
	return nil
}

func wrapDecodeError(err error) error {
	var typeErr *json.UnmarshalTypeError
	if errors.As(err, &typeErr) && typeErr.Field == "frames" {
		switch {
		case typeErr.Value == "array" && typeErr.Type.Kind() == reflect.Map:
			return errs.Wrapf("spritesheet", "wrapDecodeError", err, "frames use json-array; use FromAespriteArray or export as json-hash")
		case typeErr.Value == "object" && typeErr.Type.Kind() == reflect.Slice:
			return errs.Wrapf("spritesheet", "wrapDecodeError", err, "frames use json-hash; use FromAespriteJSON or export as json-array")
		}
	}
	return err
}

package render

import (
	"image"
	"image/color"

	"github.com/Leonard-Atorough/castrum/asset"
	"github.com/Leonard-Atorough/castrum/geom"
	"github.com/Leonard-Atorough/castrum/text"
	"github.com/Leonard-Atorough/castrum/visual"
)

// TextureItem describes a texture or sheet region to draw.
type TextureItem struct {
	// Transformation is the world transform.
	Transformation geom.Transformation2D
	// Tint is the texture tint; nil means no tint.
	Tint color.Color
	// Opacity multiplies the tint's opacity in [0, 1]; 0 is transparent.
	Opacity float64
	// Texture identifies the source texture.
	Texture asset.ID
	// Rect selects a source region; an empty rectangle selects the full texture.
	Rect image.Rectangle
	// FlipH mirrors the texture horizontally.
	FlipH bool
	// FlipV mirrors the texture vertically.
	FlipV bool
	// Blend specifies the blending mode for the texture.
	Blend visual.Blend
	// Filter specifies the texture filtering mode.
	Filter visual.Filter
}

// TextItem describes measured text to draw.
type TextItem struct {
	// Transformation is the interpolated world transform.
	Transformation geom.Transformation2D
	// Color is the text color.
	Color color.Color
	// Lines contains positioned lines in anchor-relative local pixels.
	Lines []text.TextLine
	// Font identifies the source font.
	Font asset.ID
	// Size is the font size in pixels before scaling.
	Size float64
	// Bounds is the anchor-relative logical layout box before scaling; glyph
	// ink may extend beyond it.
	Bounds geom.Rect
	// Blend specifies the blending mode for the text.
	Blend visual.Blend
}

// ShapeStyle describes a shape's color and stroke.
type ShapeStyle struct {
	// Color is the premultiplied shape color.
	Color color.RGBA
	// Outline selects a stroked border for non-line shapes.
	Outline bool
	// StrokeWidth is the line or outline width in world units.
	StrokeWidth float64
	// Blend specifies the blending mode for the shape.
	Blend visual.Blend
}

// RectangleItem describes a rectangle to draw.
type RectangleItem struct {
	// Transformation is the interpolated world transform.
	Transformation geom.Transformation2D
	// Size is the width and height in local space.
	Size geom.Vector2
	// Style is the shape's color and stroke.
	Style ShapeStyle
}

// EllipseItem describes an ellipse to draw.
type EllipseItem struct {
	// Transformation is the interpolated world transform.
	Transformation geom.Transformation2D
	// Radii are the horizontal and vertical radii in local space.
	Radii geom.Vector2
	// Style is the shape's color and stroke.
	Style ShapeStyle
}

// LineItem describes a line to draw.
type LineItem struct {
	// Transformation is the interpolated world transform.
	Transformation geom.Transformation2D
	// From is the start point in local space.
	From geom.Vector2
	// To is the end point in local space.
	To geom.Vector2
	// Style is the shape's color and stroke.
	Style ShapeStyle
}

const (
	// BucketTexture identifies a texture item.
	BucketTexture uint8 = iota
	// BucketText identifies a text item.
	BucketText
	// BucketRectangle identifies a rectangle item.
	BucketRectangle
	// BucketEllipse identifies an ellipse item.
	BucketEllipse
	// BucketLine identifies a line item.
	BucketLine
)

// OrderKey identifies an item and its ordering attributes.
type OrderKey struct {
	// Layer orders items from back to front.
	Layer uint8
	// SortOrder orders items within a layer.
	SortOrder int8
	// WorldY breaks ties after layer and sort order.
	WorldY float64
	// Bucket identifies the item's slice.
	Bucket uint8
	// Index identifies the item within its slice.
	Index uint32
}

// Frame contains the collected items and their draw order.
type Frame struct {
	// Textures contains texture items.
	Textures []TextureItem
	// Texts contains text items.
	Texts []TextItem
	// Rectangles contains rectangle items.
	Rectangles []RectangleItem
	// Ellipses contains ellipse items.
	Ellipses []EllipseItem
	// Lines contains line items.
	Lines []LineItem
	// Order references each item once in draw order.
	Order []OrderKey
}

// NewFrame creates an empty frame with capacity reserved for each slice.
func NewFrame(cap int) Frame {
	return Frame{
		Textures:   make([]TextureItem, 0, cap),
		Texts:      make([]TextItem, 0, cap),
		Rectangles: make([]RectangleItem, 0, cap),
		Ellipses:   make([]EllipseItem, 0, cap),
		Lines:      make([]LineItem, 0, cap),
		Order:      make([]OrderKey, 0, cap),
	}
}

// Reset empties the frame while retaining its buffers.
func (f *Frame) Reset() {
	clear(f.Textures)
	clear(f.Texts)
	f.Textures = f.Textures[:0]
	f.Texts = f.Texts[:0]
	f.Rectangles = f.Rectangles[:0]
	f.Ellipses = f.Ellipses[:0]
	f.Lines = f.Lines[:0]
	f.Order = f.Order[:0]
}

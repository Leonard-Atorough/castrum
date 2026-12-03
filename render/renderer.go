package render

// Renderer draws a [Frame] with a [Camera] to a [Target].
type Renderer interface {
	// Render draws frame using camera to target.
	Render(frame *Frame, camera Camera, target Target) error
}

// Target represents a render destination and reports its logical size.
type Target interface {
	// LogicalSize returns the target's width and height in logical pixels.
	LogicalSize() (width, height int)
}

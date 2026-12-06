// Package text provides types and functions that measure and position lines
// of text in local pixel coordinates.
//
// Give an entity a [Text] component. The engine runs [TextLayoutSystem] after
// frame and fixed updates to maintain its [ComputedText]. In a standalone
// world, run the system after text edits and before consuming the layout.
// To measure text without a world, pass a loaded font to [ComputeText].
package text

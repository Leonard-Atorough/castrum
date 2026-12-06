// Package text provides types and functions that measures and positions lines
// of text in local pixel coordinates.
//
// Give an entity a [Text] component and run [TextLayoutSystem] before systems
// that read its [ComputedText]. To measure text without a world, pass a loaded
// font to [ComputeText]. Neither operation draws the text.
package text

// Package render separates resolving game-world visuals from drawing them.
//
// A collector gathers visible world state into an ordered frame and resolves
// camera framing. A renderer draws that frame to a target. Window and viewport
// APIs describe the presentation surface and translate between logical render
// coordinates and window pixels.
package render

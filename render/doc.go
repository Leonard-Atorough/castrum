// Package render defines cameras and a backend-independent representation of
// a game's visible world.
//
// Most games do not need to collect or draw frames themselves. Add visual
// components such as sprites, primitives, or text, together with a
// core.Transform, to world entities. The ebitrun runner collects and draws
// them each frame. The engine maintains text layout before collection; a
// standalone world must run text.TextLayoutSystem itself.
package render

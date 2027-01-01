// Package animation provides state-based sprite animation.
//
// Define a [Set] of named [State] values, each containing one or more
// [Track] layers of sprite-sheet regions. Build a validated [Sets] collection
// with [NewSets] and provide it as a world resource. Give an entity an
// [Animator] to select a set and desired state, and a transform for rendering.
// Change Animator.State to request another animation; a state can also name
// its own automatic successor and configure an enter blend.
//
// The game registers the system returned by [NewAnimationSystem] in Tick.Update.
// It advances animators using fixed-step time and emits [Started] and
// [Completed] signals through the world's signal hub. The first track of a
// state drives completion and automatic transitions. For custom drawing,
// [Animator.Frames] returns the current weighted layers.
package animation

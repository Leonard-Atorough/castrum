// Package primitive provides geometric drawables for the renderer.
//
// Attach a component to an entity with [core.Transform] to draw geometry
// relative to that entity. Centered shapes use the entity's local origin;
// line endpoints are local coordinates. The render collector applies the
// transform and emits a separate draw item for each component. Components use
// [visual.Style] for visibility, appearance, and draw ordering.
//
// Each component implements [core.Validatable]. Entity APIs validate geometry
// and style when adding or updating components; see [core.Validatable] for
// operations that bypass validation.
package primitive

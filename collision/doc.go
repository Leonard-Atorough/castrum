// Package collision detects overlaps between entity colliders and records
// them in [Contacts]. [Collider] supports local-space rectangles and circles.
// Create colliders with [NewRectangleCollider] or [NewCircleCollider], then
// attach them to entities with a [core.Transform]. Castrum registers the
// collision system in Tick.Resolve. Read overlap lifecycle from [Contacts]
// or listen for [Entered] and [Exited].
//
// The package detects collisions but does not resolve them. [Queries]
// provides raycasts against the latest synchronized collider state. Collision
// geometry expects world transforms without scale, reflection, or shear;
// see [Collider].
package collision

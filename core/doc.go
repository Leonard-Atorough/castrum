// Package core provides Castrum's entity-component world.
//
// A [World] owns entities, components, and resources. Systems access it through
// [Context]. Use [World.NewEntity] and [Entity] methods for individual
// entities, or typed queries such as [NewQuery2] to iterate matching rows.
// Query row pointers are valid only during a pass. For change detection, keep
// queries between passes and mark row writes; see [TrackChanges].
//
// Do not create or destroy entities or add or remove components during query
// iteration. Use [Context.Commands] to defer structural changes until the
// end of the system's flight; see [Commands.Flush].
//
// Register resources with [World.InsertResource] or [World.Provide], and
// retrieve them with [World.Resource]. A world is not safe for concurrent
// use; see [World].
package core

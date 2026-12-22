// Package core provides the entity-component system used by Castrum games.
//
// A [World] owns entities, their components, and shared resources. A game
// provides its world to each [SystemFunc] through a [Context]; [NewWorld]
// also creates a standalone world. Create entities with [World.NewEntity]
// and use their [Entity] handles to read or update individual components.
// Direct operations panic on invalid input or invalid entity state; when
// components come from runtime data, validate them with [ValidateComponents]
// or [ValidateComponent] first and return the error instead. A system can
// return an error to stop the schedule; the scheduler does not convert panics
// into errors.
//
// Typed queries, created with functions such as [NewQuery2], select entities
// by their component types. Execute a query to iterate over entities and rows
// of component pointers. Row pointers are valid only during the pass. Call
// the row's MarkChanged method after writing through a pointer when change
// detection matters; see [TrackChanges]. Keep change-filtered queries between
// passes to retain their watermarks.
//
// Do not create or destroy entities or add or remove components during query
// iteration. Systems can queue these changes with [Context.Commands]; the
// scheduler applies them at the end of the current flight, before the next
// flight runs. [Commands.Spawn] returns a [SpawnTicket] for retrieving the
// entity after a successful flush. See [Commands.Flush] for failure behavior.
//
// Resources hold shared data independent of any entity. Register them with
// [World.InsertResource] or [World.Provide] and retrieve them with
// [World.Resource] or [World.MustResource]. A world is not safe for concurrent
// use; see [World] for its access rules.
package core

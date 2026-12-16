package core

import "time"

// Context gives systems access to the world, command buffer, and timing for
// the current phase. The game populates its fields; systems should not replace
// them. The world itself remains writable.
type Context struct {
	// World is the game world.
	World *World
	// Commands queues structural operations for the current system. The
	// scheduler flushes them at the end of their flight.
	Commands Commands
	// Tick counts fixed simulation steps since startup.
	Tick uint64
	// DeltaTime is capped elapsed frame time in frame stages, or the fixed
	// tick interval in tick stages.
	DeltaTime time.Duration
}

// SystemFunc runs game logic during a schedule phase.
//
// A non-nil error stops the schedule and is returned by the game.
type SystemFunc func(ctx *Context) error

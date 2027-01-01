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

// System runs game logic against one world. The scheduler calls Init once per
// registration, immediately before its first enabled Run. When running a
// system directly, call Init before Run.
//
// Panics from either method propagate to the caller.
type System interface {
	// Init prepares the system for w.
	Init(w *World)
	// Run executes the system for the current phase.
	Run(ctx *Context)
}

// SystemFunc adapts a function to [System]. The function may capture state.
type SystemFunc func(ctx *Context)

// Init implements [System]; it does nothing.
func (f SystemFunc) Init(w *World) {}

// Run implements [System] by calling f.
func (f SystemFunc) Run(ctx *Context) { f(ctx) }

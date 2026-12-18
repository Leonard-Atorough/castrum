package core

import "github.com/Leonard-Atorough/castrum/errs"

// Command is an operation applied to a [World] by [Commands.Flush].
type Command interface {
	// Apply executes the operation on w and returns an error if it cannot be
	// completed.
	Apply(*World) error
}

type destroyCommand struct {
	entity Entity
}

func (c destroyCommand) Apply(w *World) error {
	return w.TryDestroyEntity(c.entity)
}

type addCommand[T any] struct {
	entity Entity
	value  T
}

func (c addCommand[T]) Apply(w *World) error {
	return c.entity.TryAddComponent(w, c.value)
}

type removeCommand[T any] struct {
	entity Entity
}

func (c removeCommand[T]) Apply(w *World) error {
	return c.entity.TryRemoveComponent[T](w)
}

type spawnResult struct {
	entity   Entity
	resolved bool
}

type spawnCommand struct {
	components []any
	result     *spawnResult
}

func (c spawnCommand) Apply(w *World) error {
	entity, err := w.TryNewEntity(c.components...)
	if err != nil {
		return err
	}
	c.result.entity = entity
	c.result.resolved = true
	return nil
}

// Commands queues operations on a [World] until [Commands.Flush] applies them.
// The zero value is ready to use.
//
// Note: Commands is not safe for concurrent access.
type Commands struct {
	pending []Command
}

// SpawnTicket reports the result of a queued entity creation. Copies of a
// ticket refer to the same spawn result.
//
// Note: SpawnTicket is not safe for concurrent access.
type SpawnTicket struct {
	result *spawnResult
}

// Entity returns the created entity and true after its spawn command succeeds.
// It returns the zero entity and false while the spawn is pending or if it was
// discarded or failed.
func (t SpawnTicket) Entity() (Entity, bool) {
	if t.result == nil || !t.result.resolved {
		return Entity{}, false
	}
	return t.result.entity, true
}

// Add queues adding or replacing a component on entity.
// Validation errors are returned by [Commands.Flush].
func (c *Commands) Add[T any](entity Entity, value T) {
	c.pending = append(c.pending, addCommand[T]{entity: entity, value: value})
}

// Spawn queues creating an entity with components and returns a ticket for it.
// Spawn copies the variadic components slice but does not deep-copy its values.
// The ticket resolves after its command succeeds during [Commands.Flush].
// Validation and creation errors are returned by [Commands.Flush].
func (c *Commands) Spawn(components ...any) SpawnTicket {
	result := &spawnResult{}
	copied := append([]any(nil), components...)
	c.pending = append(c.pending, spawnCommand{components: copied, result: result})
	return SpawnTicket{result: result}
}

// Remove queues removal of component T from entity.
// Errors are returned by [Commands.Flush].
func (c *Commands) Remove[T any](entity Entity) {
	c.pending = append(c.pending, removeCommand[T]{entity: entity})
}

// Destroy queues removal of entity and all its components.
// Errors are returned by [Commands.Flush].
func (c *Commands) Destroy(entity Entity) {
	c.pending = append(c.pending, destroyCommand{entity: entity})
}

// Enqueue queues a custom [Command], letting packages outside core define
// their own deferred operations. Errors are returned by [Commands.Flush].
func (c *Commands) Enqueue(cmd Command) {
	c.pending = append(c.pending, cmd)
}

// HasPending reports whether the buffer contains operations waiting to be flushed.
func (c *Commands) HasPending() bool {
	return len(c.pending) != 0
}

// Flush applies queued operations in order. The scheduler calls it at flight
// boundaries; scheduled systems should not call it themselves. When managing a
// buffer manually, call Flush only after active query passes have returned. If
// an operation fails, Flush returns its error; earlier operations remain
// applied, and the failed and remaining operations are discarded.
func (c *Commands) Flush(w *World) error {
	if len(c.pending) == 0 {
		return nil
	}
	pending := c.pending
	c.pending = nil
	defer func() {
		clear(pending)
		if len(c.pending) == 0 {
			c.pending = pending[:0]
		}
	}()

	for i, cmd := range pending {
		if err := cmd.Apply(w); err != nil {
			return errs.Wrapf("core", "Commands.Flush", err, "command %d (%T)", i, cmd)
		}
	}
	return nil
}

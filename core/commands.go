package core

import (
	"fmt"
	"log/slog"

	"github.com/Leonard-Atorough/castrum/errs"
)

// Command is an operation that can be queued with [Commands.Enqueue] and
// applied to a [World] by [Commands.Flush].
type Command interface {
	// Apply performs the operation. Report recoverable failures by logging
	// with [slog.Warn]; a panic propagates out of Flush.
	Apply(*World)
}

type destroyCommand struct {
	entity Entity
}

func (c destroyCommand) Apply(w *World) {
	if !w.HasEntity(c.entity) {
		skipCommand(c, errs.Newf("core", "destroyCommand.Apply", "entity %d is not live", c.entity.ID()))
		return
	}
	w.DestroyEntity(c.entity)
}

type addCommand[T any] struct {
	entity Entity
	value  T
}

func (c addCommand[T]) Apply(w *World) {
	if err := ValidateComponent(c.value); err != nil {
		skipCommand(c, errs.Wrap("core", "addCommand.Apply", err))
		return
	}
	c.entity.AddComponent(w, c.value)
}

type removeCommand[T any] struct {
	entity Entity
}

func (c removeCommand[T]) Apply(w *World) {
	if !w.HasEntity(c.entity) {
		skipCommand(c, errs.Newf("core", "removeCommand.Apply", "entity %d is not live", c.entity.ID()))
		return
	}
	c.entity.RemoveComponent[T](w)
}

type spawnResult struct {
	entity   Entity
	resolved bool
}

type spawnCommand struct {
	components []any
	result     *spawnResult
}

func (c spawnCommand) Apply(w *World) {
	if err := ValidateComponents(c.components...); err != nil {
		skipCommand(c, errs.Wrap("core", "spawnCommand.Apply", err))
		return
	}
	c.result.entity = w.NewEntity(c.components...)
	c.result.resolved = true
}

// Commands buffers entity operations until [Commands.Flush] applies them.
// Systems can use [Context.Commands] to defer structural changes until their
// flight ends, including changes requested during query iteration. If a
// system returns an error, the scheduler discards commands queued in that
// flight. The zero value is ready to use.
//
// Commands is not safe for concurrent use.
type Commands struct {
	pending []Command
}

// SpawnTicket reports the result of a queued entity creation. Copies of a
// ticket refer to the same spawn result. The zero ticket is unresolved.
//
// SpawnTicket is not safe for concurrent use.
type SpawnTicket struct {
	result *spawnResult
}

// Entity returns the created entity and true after its spawn command succeeds.
// It returns the zero entity and false while the spawn is pending or if it was
// discarded or failed. A resolved ticket remains resolved even if the entity
// is later destroyed; use [World.HasEntity] to check whether it is live.
func (t SpawnTicket) Entity() (Entity, bool) {
	if t.result == nil || !t.result.resolved {
		return Entity{}, false
	}
	return t.result.entity, true
}

// Add queues [Entity.AddComponent] for entity. A value rejected by
// [ValidateComponent] is logged and skipped during [Commands.Flush]. The
// operation panics if entity is not live or adding the component otherwise
// fails.
func (c *Commands) Add[T any](entity Entity, value T) {
	c.pending = append(c.pending, addCommand[T]{entity: entity, value: value})
}

// Spawn queues creating an entity with components and returns a ticket for it.
// Spawn copies the variadic components slice but does not deep-copy its values.
// The ticket resolves after its command succeeds during [Commands.Flush].
// Components rejected by [ValidateComponents] are logged and skipped during
// Flush, leaving the ticket unresolved. Other creation failures panic; see
// [World.NewEntity].
func (c *Commands) Spawn(components ...any) SpawnTicket {
	result := &spawnResult{}
	copied := append([]any(nil), components...)
	c.pending = append(c.pending, spawnCommand{components: copied, result: result})
	return SpawnTicket{result: result}
}

// Remove queues [Entity.RemoveComponent] for entity. A non-live entity is
// logged and skipped during [Commands.Flush]. Other removal failures panic.
func (c *Commands) Remove[T any](entity Entity) {
	c.pending = append(c.pending, removeCommand[T]{entity: entity})
}

// Destroy queues [World.DestroyEntity] for entity. A non-live entity is
// logged and skipped during [Commands.Flush]. Other destruction failures panic.
func (c *Commands) Destroy(entity Entity) {
	c.pending = append(c.pending, destroyCommand{entity: entity})
}

// Enqueue queues cmd for application by [Commands.Flush]. The command must
// not be nil. See [Command.Apply] for failure handling.
func (c *Commands) Enqueue(cmd Command) {
	c.pending = append(c.pending, cmd)
}

// HasPending reports whether the buffer contains operations waiting to be flushed.
func (c *Commands) HasPending() bool {
	return len(c.pending) != 0
}

// Flush applies queued operations to w in order. The scheduler calls it at
// flight boundaries; scheduled systems should not call it themselves. When
// managing a buffer manually, call Flush only after active query passes have
// returned.
//
// Built-in commands log and skip certain invalid operations; later commands
// still run. A panic propagates and discards the remaining commands from this
// flush. Earlier changes are not rolled back. Operations queued on this buffer
// during a flush remain pending for a later flush.
func (c *Commands) Flush(w *World) {
	if len(c.pending) == 0 {
		return
	}
	pending := c.pending
	c.pending = nil
	defer func() {
		clear(pending)
		if len(c.pending) == 0 {
			c.pending = pending[:0]
		}
	}()

	for _, cmd := range pending {
		cmd.Apply(w)
	}
}

func skipCommand(cmd Command, err error) {
	slog.Warn("core: command failed; skipping", "type", fmt.Sprintf("%T", cmd), "error", err)
}

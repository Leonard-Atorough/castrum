package core

import (
	"testing"
)

type commandTestValue struct {
	value int
}

func TestContextCommands(t *testing.T) {
	w := NewWorld()
	entity := w.NewEntity()

	ctx := Context{World: w}
	ctx.Commands.Add(entity, commandTestValue{value: 1})
	if entity.HasComponent[commandTestValue](w) {
		t.Fatal("command changed the world before Flush")
	}
	ctx.Commands.Flush(w)
	if got, ok := entity.Component[commandTestValue](w); !ok || got.value != 1 {
		t.Fatalf("component after Flush = %+v, %t; want {value:1}, true", got, ok)
	}
}

func TestCommandsSpawnTicketResolvesAfterFlush(t *testing.T) {
	w := NewWorld()
	var commands Commands
	components := []any{commandTestValue{value: 1}}
	ticket := commands.Spawn(components...)
	components[0] = commandTestValue{value: 2}

	if _, ok := ticket.Entity(); ok {
		t.Fatal("ticket resolved before Flush")
	}
	commands.Flush(w)
	entity, ok := ticket.Entity()
	if !ok {
		t.Fatal("ticket did not resolve after Flush")
	}
	if got, ok := entity.Component[commandTestValue](w); !ok || got.value != 1 {
		t.Fatalf("spawned component = %+v, %t; want {value:1}, true", got, ok)
	}
}

func TestCommandsSpawnTicketStaysUnresolvedOnFailure(t *testing.T) {
	w := NewWorld()
	var commands Commands
	var component *commandTestValue
	ticket := commands.Spawn(component)

	commands.Flush(w)
	if _, ok := ticket.Entity(); ok {
		t.Fatal("ticket resolved after its spawn failed")
	}
}

func TestCommandsFlushesInOrder(t *testing.T) {
	w := NewWorld()
	entity := w.NewEntity(commandTestValue{value: 0})

	var commands Commands
	commands.Flush(w)
	commands.Add(entity, commandTestValue{value: 1})
	commands.Remove[commandTestValue](entity)
	commands.Add(entity, commandTestValue{value: 2})

	if got, ok := entity.Component[commandTestValue](w); !ok || got.value != 0 {
		t.Fatalf("component before Flush = %+v, %t; want {value:0}, true", got, ok)
	}
	commands.Flush(w)
	if got, ok := entity.Component[commandTestValue](w); !ok || got.value != 2 {
		t.Fatalf("component after Flush = %+v, %t; want {value:2}, true", got, ok)
	}

	commands.Destroy(entity)
	if !w.HasEntity(entity) {
		t.Fatal("Destroy changed the world before Flush")
	}
	commands.Flush(w)
	if w.HasEntity(entity) {
		t.Fatal("entity still exists after Flush")
	}
}

func TestCommandsFlushSkipsFailedCommandAndContinues(t *testing.T) {
	w := NewWorld()
	first := w.NewEntity()
	last := w.NewEntity()

	var commands Commands
	commands.Destroy(first)
	commands.Destroy(NewEntity(999)) // fails: not live; logged and skipped
	commands.Add(last, commandTestValue{value: 1})

	commands.Flush(w)
	if w.HasEntity(first) {
		t.Fatal("operation before the failure was not applied")
	}
	if got, ok := last.Component[commandTestValue](w); !ok || got.value != 1 {
		t.Fatal("operation after the failure was skipped")
	}

	commands.Flush(w)
	if w.HasEntity(first) || !last.HasComponent[commandTestValue](w) {
		t.Fatal("a failed command must not remain queued")
	}

	commands.Add(last, commandTestValue{value: 2})
	commands.Flush(w)
	if got, ok := last.Component[commandTestValue](w); !ok || got.value != 2 {
		t.Fatalf("component after reusing commands = %+v, %t; want {value:2}, true", got, ok)
	}
}

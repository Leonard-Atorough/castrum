package core

import (
	"strings"
	"testing"
)

type commandTestValue struct {
	value int
}

func TestContextCommands(t *testing.T) {
	w := NewWorld()
	entity, err := w.NewEntity()
	if err != nil {
		t.Fatalf("NewEntity: %v", err)
	}

	ctx := Context{World: w}
	ctx.Commands.Add(entity, commandTestValue{value: 1})
	if entity.HasComponent[commandTestValue](w) {
		t.Fatal("command changed the world before Flush")
	}
	if err := ctx.Commands.Flush(w); err != nil {
		t.Fatalf("Flush: %v", err)
	}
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
	if err := commands.Flush(w); err != nil {
		t.Fatalf("Flush: %v", err)
	}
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

	if err := commands.Flush(w); err == nil {
		t.Fatal("Flush accepted a pointer component")
	}
	if _, ok := ticket.Entity(); ok {
		t.Fatal("ticket resolved after its spawn failed")
	}
}

func TestCommandsFlushesInOrder(t *testing.T) {
	w := NewWorld()
	entity, err := w.NewEntity(commandTestValue{value: 0})
	if err != nil {
		t.Fatalf("NewEntity: %v", err)
	}

	var commands Commands
	if err := commands.Flush(w); err != nil {
		t.Fatalf("Flush empty commands: %v", err)
	}
	commands.Add(entity, commandTestValue{value: 1})
	commands.Remove[commandTestValue](entity)
	commands.Add(entity, commandTestValue{value: 2})

	if got, ok := entity.Component[commandTestValue](w); !ok || got.value != 0 {
		t.Fatalf("component before Flush = %+v, %t; want {value:0}, true", got, ok)
	}
	if err := commands.Flush(w); err != nil {
		t.Fatalf("Flush: %v", err)
	}
	if got, ok := entity.Component[commandTestValue](w); !ok || got.value != 2 {
		t.Fatalf("component after Flush = %+v, %t; want {value:2}, true", got, ok)
	}

	commands.Destroy(entity)
	if !w.HasEntity(entity) {
		t.Fatal("Destroy changed the world before Flush")
	}
	if err := commands.Flush(w); err != nil {
		t.Fatalf("Flush destroy: %v", err)
	}
	if w.HasEntity(entity) {
		t.Fatal("entity still exists after Flush")
	}
}

func TestCommandsFlushStopsAtFirstErrorAndDiscardsRemainder(t *testing.T) {
	w := NewWorld()
	first, err := w.NewEntity()
	if err != nil {
		t.Fatalf("NewEntity first: %v", err)
	}
	last, err := w.NewEntity()
	if err != nil {
		t.Fatalf("NewEntity last: %v", err)
	}

	var commands Commands
	commands.Destroy(first)
	commands.Destroy(NewEntity(999))
	commands.Add(last, commandTestValue{value: 1})

	err = commands.Flush(w)
	if err == nil || !strings.Contains(err.Error(), "command 1") {
		t.Fatalf("Flush error = %v, want failure at command 1", err)
	}
	if w.HasEntity(first) {
		t.Fatal("operation before the failure was not applied")
	}
	if last.HasComponent[commandTestValue](w) {
		t.Fatal("operation after the failure was applied")
	}

	if err := commands.Flush(w); err != nil {
		t.Fatalf("Flush after failed batch: %v", err)
	}
	if last.HasComponent[commandTestValue](w) {
		t.Fatal("operation after the failure remained queued")
	}

	commands.Add(last, commandTestValue{value: 2})
	if err := commands.Flush(w); err != nil {
		t.Fatalf("Flush reused commands: %v", err)
	}
	if got, ok := last.Component[commandTestValue](w); !ok || got.value != 2 {
		t.Fatalf("component after reusing commands = %+v, %t; want {value:2}, true", got, ok)
	}
}

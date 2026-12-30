// Package state provides generic state machines whose transitions are driven
// by scheduled system updates.
package state

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/errs"
	"github.com/Leonard-Atorough/castrum/signal"
)

// ErrTransitionPending reports that a machine already has a different
// transition request waiting to be processed.
var ErrTransitionPending = errors.New("state transition already pending")

// Initialized is a signal emitted the first time a machine's initial enter
// hooks have run successfully. It contains the initial state whose enter hooks
// completed.
type Initialized[S comparable] struct {
	// State is the initial state whose enter hooks completed.
	State S
}

// Changed is a signal emitted when a transition or restart is applied.
// It is emitted after exit hooks succeed and before enter hooks run. For a
// restart, From and To are equal.
type Changed[S comparable] struct {
	// From is the state the machine left.
	From S
	// To is the machine's new current state.
	To S
}

// Machine tracks a comparable state value and queues transitions for its
// system to process. Its zero value starts in S's zero state.
// Access a machine only from the game loop's goroutine.
type Machine[S comparable] struct {
	current        S
	pending        S
	hasPending     bool
	pendingRestart bool
	initialized    bool
	entryHooks     map[S][]core.Func
	exitHooks      map[S][]core.Func
}

// New returns a machine starting in S's zero state.
func New[S comparable]() *Machine[S] {
	return &Machine[S]{
		entryHooks: make(map[S][]core.Func),
		exitHooks:  make(map[S][]core.Func),
	}
}

// WithInitial returns a new machine starting in initial, with a copy of m's
// registered hooks. It leaves m unchanged and carries over neither pending
// requests nor initialization progress.
func (m *Machine[S]) WithInitial(initial S) *Machine[S] {
	copyHooks := func(hooks map[S][]core.Func) map[S][]core.Func {
		result := maps.Clone(hooks)
		for value, entries := range result {
			result[value] = slices.Clone(entries)
		}
		return result
	}
	return &Machine[S]{
		current:    initial,
		pending:    initial,
		entryHooks: copyHooks(m.entryHooks),
		exitHooks:  copyHooks(m.exitHooks),
	}
}

// Current returns the machine's current state.
func (m *Machine[S]) Current() S {
	return m.current
}

// Is reports whether value is the current state.
func (m *Machine[S]) Is(value S) bool {
	return m.current == value
}

// Pending returns the accepted destination waiting to be processed, if any.
func (m *Machine[S]) Pending() (S, bool) {
	return m.pending, m.hasPending
}

// OnEnter registers a hook for entering value, including initial entry.
// Hooks run in registration order. A nil hook panics when it is run.
func (m *Machine[S]) OnEnter(value S, hook core.Func) {
	if m.entryHooks == nil {
		m.entryHooks = make(map[S][]core.Func)
	}
	m.entryHooks[value] = append(m.entryHooks[value], hook)
}

// OnExit registers a hook for leaving value, including on restart.
// Hooks run in registration order. A nil hook panics when it is run.
func (m *Machine[S]) OnExit(value S, hook core.Func) {
	if m.exitHooks == nil {
		m.exitHooks = make(map[S][]core.Func)
	}
	m.exitHooks[value] = append(m.exitHooks[value], hook)
}

// Request queues a transition to next without running hooks. A request for
// the current state is a no-op, even if another destination is pending.
// Repeated requests for the pending destination coalesce; a different
// destination returns an error wrapping [ErrTransitionPending].
// A successful request does not mean the transition has completed.
func (m *Machine[S]) Request(next S) error {
	if m.current == next {
		return nil
	}
	if m.hasPending {
		if m.pending == next {
			return nil
		}
		return errs.Wrapf("state", "Machine.Request", ErrTransitionPending, "pending %v, requested %v", m.pending, next)
	}
	m.pending = next
	m.hasPending = true
	m.pendingRestart = false
	return nil
}

// Restart queues an exit and re-entry of the current state. Repeated restart
// requests coalesce. If another destination is pending, Restart returns an
// error wrapping [ErrTransitionPending].
// A successful request does not mean the restart has completed.
func (m *Machine[S]) Restart() error {
	if m.hasPending {
		if m.pending == m.current {
			return nil
		}
		return errs.Wrapf("state", "Machine.Restart", ErrTransitionPending, "pending %v", m.pending)
	}
	m.pending = m.current
	m.hasPending = true
	m.pendingRestart = true
	return nil
}

func (m *Machine[S]) apply(ctx *core.Context, hub *signal.Hub) {
	if !m.initialized {
		m.initialized = true
		runHooks("enter", m.current, m.entryHooks[m.current], ctx)
		hub.Emit(Initialized[S]{State: m.current})
		return
	}
	if !m.hasPending {
		return
	}
	next := m.pending
	m.hasPending = false
	m.pendingRestart = false
	runHooks("exit", m.current, m.exitHooks[m.current], ctx)
	previous := m.current
	m.current = next
	if m.hasPending && m.pending == m.current && !m.pendingRestart {
		m.hasPending = false
	}
	hub.Emit(Changed[S]{From: previous, To: next})
	runHooks("enter", m.current, m.entryHooks[m.current], ctx)
}

func runHooks[S comparable](action string, value S, hooks []core.Func, ctx *core.Context) {
	for _, hook := range hooks {
		if hook == nil {
			panic(errs.Newf("state", "runHooks", "%s hook for %v: hook must not be nil", action, value))
		}
		func() {
			defer func() {
				if r := recover(); r != nil {
					err, ok := r.(error)
					if !ok {
						err = fmt.Errorf("%v", r)
					}
					panic(errs.Wrapf("state", "runHooks", err, "%s hook for %v", action, value))
				}
			}()
			hook(ctx)
		}()
	}
}

// SystemName names the state system in Startup and Frame.Prepare.
const SystemName = "state"

// NewSystem returns a system that processes machine's initial entry and
// queued transitions. It panics if machine is nil.
//
// The first run invokes the initial state's enter hooks and emits
// [Initialized]; later runs apply pending transitions or restarts, emitting
// [Changed] between exit and enter hooks. Requests made by hooks are not
// applied in the same run. The world must have a *[signal.Hub] resource;
// the system resolves it on each run and panics if it is absent.
//
// Hook panics stop the remaining hooks and propagate. A failed exit leaves
// the current state unchanged; a failed enter occurs after the state changes
// and [Changed] is emitted. Failed hooks are not retried and their side effects
// are not rolled back. A failed initial entry does not emit [Initialized].
//
// Register the system in Startup and Frame.Prepare to process initial entry
// before startup scene operations and transitions before frame scene operations.
func NewSystem[S comparable](machine *Machine[S]) core.Func {
	if machine == nil {
		panic(errs.Newf("state", "NewSystem", "machine must not be nil"))
	}
	return func(ctx *core.Context) {
		hub := core.Must(ctx.World.Resource[*signal.Hub]())
		machine.apply(ctx, hub)
	}
}

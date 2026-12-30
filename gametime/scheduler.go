package gametime

import (
	"container/heap"
	"math"

	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/errs"
)

type entry struct {
	name     string
	dueTick  uint64
	seq      uint64
	action   core.Func
	interval uint64 // zero for one-time entries
}

type entryHeap []*entry

func (h entryHeap) Len() int { return len(h) }

func (h entryHeap) Less(i, j int) bool {
	if h[i].dueTick == h[j].dueTick {
		return h[i].seq < h[j].seq
	}
	return h[i].dueTick < h[j].dueTick
}

func (h entryHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }

func (h *entryHeap) Push(x any) {
	*h = append(*h, (x.(*entry)))
}

func (h *entryHeap) Pop() any {
	old := *h
	n := len(old)
	x := old[n-1]
	*h = old[0 : n-1]
	return x
}

// Scheduler schedules one-time and recurring callbacks against a world's
// fixed tick. Entries are named so they can be inspected or cancelled.
//
// The game's scheduler system runs due entries in Tick.Prepare.
//
// Like the world, the Scheduler is not concurrency-safe and should be
// accessed from a single goroutine only.
type Scheduler struct {
	entries *entryHeap
	byName  map[string]*entry
	world   *core.World
	nextSeq uint64
}

// NewScheduler creates a new Scheduler associated with the given world.
// The world's tick will be used as the reference for scheduling entries.
func NewScheduler(world *core.World) *Scheduler {
	return &Scheduler{
		entries: &entryHeap{},
		byName:  make(map[string]*entry),
		world:   world,
	}
}

// Once schedules sys to run once after delay ticks relative to the world's
// current tick. It returns an error if name is empty or already registered,
// sys is nil, or the due tick would overflow.
func (s *Scheduler) Once(name string, delay uint64, sys core.Func) error {
	if err := s.validate(name, sys, "scheduler.Once"); err != nil {
		return err
	}
	now := s.world.Tick()
	if delay > math.MaxUint64-now {
		return errs.Newf("gametime", "Scheduler.Once", "delay too large")
	}
	s.insert(&entry{name: name, dueTick: now + delay, seq: s.nextSeq, action: sys})
	return nil
}

// Every schedules sys to run at intervals of interval ticks, starting interval
// ticks after the world's current tick. It returns an error if name is empty
// or already registered, sys is nil, interval is zero, or the first due tick
// would overflow.
func (s *Scheduler) Every(name string, interval uint64, sys core.Func) error {
	if err := s.validate(name, sys, "scheduler.Every"); err != nil {
		return err
	}
	if interval == 0 {
		return errs.Newf("gametime", "Scheduler.Every", "interval must be positive")
	}

	now := s.world.Tick()
	if interval > math.MaxUint64-now {
		return errs.Newf("gametime", "Scheduler.Every", "interval too large")
	}
	s.insert(&entry{name: name, dueTick: now + interval, seq: s.nextSeq, action: sys, interval: interval})
	return nil
}

// AtTick schedules sys to run once at tick. It returns an error if name is
// empty or already registered, sys is nil, or tick is in the past.
func (s *Scheduler) AtTick(name string, tick uint64, sys core.Func) error {
	if err := s.validate(name, sys, "scheduler.AtTick"); err != nil {
		return err
	}
	now := s.world.Tick()
	if tick < now {
		return errs.Newf("gametime", "Scheduler.AtTick", "tick is in the past")
	}
	s.insert(&entry{name: name, dueTick: tick, seq: s.nextSeq, action: sys})
	return nil
}

// Cancel removes the named entry. It returns an error if name is not registered.
func (s *Scheduler) Cancel(name string) error {
	e, exists := s.byName[name]
	if !exists {
		return errs.Newf("gametime", "Scheduler.Cancel", "scheduler Cancel: unknown entry %q", name)
	}

	for i, entry := range *s.entries {
		if entry == e {
			heap.Remove(s.entries, i)
			break
		}
	}
	delete(s.byName, name)
	return nil
}

// NextDue returns the named entry's due tick, or false if it is not registered.
func (s *Scheduler) NextDue(name string) (uint64, bool) {
	e, ok := s.byName[name]
	if !ok {
		return 0, false
	}
	return e.dueTick, true
}

func (s *Scheduler) validate(name string, sys core.Func, source string) error {
	if name == "" {
		return errs.Newf("gametime", "Scheduler.validate", "%s: name must not be empty", source)
	}
	if sys == nil {
		return errs.Newf("gametime", "Scheduler.validate", "%s: system must not be nil", source)
	}
	if _, exists := s.byName[name]; exists {
		return errs.Newf("gametime", "Scheduler.validate", "%s: duplicate entry name", source)
	}
	return nil
}

func (s *Scheduler) insert(e *entry) {
	s.nextSeq++
	e.seq = s.nextSeq
	heap.Push(s.entries, e)
	s.byName[e.name] = e
}

// SchedulerSystemName is the name used to register the scheduler system in
// Tick.Prepare.
const SchedulerSystemName = "engine.scheduler"

// System returns the system that executes due entries from the scheduler.
// Register it in Tick.Prepare as [SchedulerSystemName] so entries run before
// Tick.Update. Due entries run in tick order, with registration order breaking
// ties. A recurring entry runs once for each elapsed interval; entries scheduled
// for the current tick during a callback also run in the same pass.
//
// A callback panic propagates and the panicking entry is not rescheduled.
func (s *Scheduler) System() core.Func {
	return func(ctx *core.Context) {
		for s.entries.Len() > 0 && (*s.entries)[0].dueTick <= ctx.Tick {
			e := heap.Pop(s.entries).(*entry)
			if s.byName[e.name] != e {
				continue
			}
			func() {
				defer func() {
					if r := recover(); r != nil {
						delete(s.byName, e.name)
						panic(r)
					}
				}()
				e.action(ctx)
			}()
			if s.byName[e.name] != e {
				continue
			}
			if e.interval > 0 {
				if e.dueTick > math.MaxUint64-e.interval {
					delete(s.byName, e.name)
					continue
				}
				e.dueTick += e.interval
				heap.Push(s.entries, e)
			} else {
				delete(s.byName, e.name)
			}
		}
	}
}

package collision

import (
	"cmp"
	"slices"

	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/errs"
	"github.com/Leonard-Atorough/castrum/signal"
)

// cellSize is the broad-phase grid's cell edge in world units. It
// trades scan cost against index size and never affects which pairs
// collide: the grid only supplies candidates, the narrow phase
// decides.
const cellSize = 50.0

// SystemName is the name castrum.New registers the collision system
// under in Tick.Resolve.
const SystemName = "engine.collision"

// The spare buffer is two ticks old, so building this tick cannot overwrite
// either slice currently exposed through Contacts.
type contactBuffers struct {
	current  []Contact
	previous []Contact
	spare    []Contact
}

type pairKey struct {
	a, b core.EntityID
}

func canonicalPair(x, y core.EntityID) pairKey {
	if x < y {
		return pairKey{x, y}
	}
	return pairKey{y, x}
}

// NewCollisionSystem returns the collision detector, which records overlaps in
// [Contacts].
//
// castrum.New registers it in Tick.Resolve under [SystemName]. Movement made
// in Tick.Update is visible to collision detection in the same tick. Read
// the resulting contacts in Tick.Complete or order a Tick.Resolve system after
// it. When registering it manually, provide *[Queries] and *[signal.Hub]
// resources and update world transforms before running it.
//
// The system attaches [Contacts] to entities with both a [Collider] and a
// [core.WorldTransform] and retains existing pairs long enough to report when
// a contact ends. It panics if a required resource is missing or collider
// synchronization fails.
func NewCollisionSystem() core.System {
	return &collisionSystem{
		contacts:       make(map[core.EntityID]*contactBuffers),
		tested:         make(map[pairKey]struct{}),
		nearby:         make([]core.EntityID, 0, 16),
		attachEntities: make([]core.Entity, 0, 16),
	}
}

// collisionSystem detects contacts and updates the [Queries] resource.
// Create one with [NewCollisionSystem]; its zero value is not ready for use.
type collisionSystem struct {
	ensure         *core.Query2[Collider, core.WorldTransform]
	orphanNoTransf *core.Query2[Contacts, Collider]
	orphanNoColl   *core.Query1[Contacts]

	contacts       map[core.EntityID]*contactBuffers
	tested         map[pairKey]struct{}
	candidates     []pairKey
	nearby         []core.EntityID
	attachEntities []core.Entity
}

// Init prepares the system's queries. The scheduler calls it before the first
// run; call it explicitly when running the system without a scheduler.
func (s *collisionSystem) Init(w *core.World) {
	s.ensure = core.NewQuery2[Collider, core.WorldTransform](w).Exclude[Contacts]()
	s.orphanNoTransf = core.NewQuery2[Contacts, Collider](w).Exclude[core.WorldTransform]()
	s.orphanNoColl = core.NewQuery1[Contacts](w).Exclude[Collider]()
}

// Run updates [Contacts] and emits [Entered] and [Exited] signals for one
// fixed tick. It panics if a required resource is missing or spatial
// synchronization fails.
func (s *collisionSystem) Run(ctx *core.Context) {
	queries := core.Must(ctx.World.Resource[*Queries]())
	s.resetTick()
	s.reconcileContacts(ctx.World)

	changedIDs, err := queries.broadphase.Sync(ctx.World, ctx.Tick)
	if err != nil {
		panic(errs.Wrap("collision", "collisionSystem.Run", err))
	}
	s.collectCandidates(changedIDs, queries)
	s.narrowPhase(queries)
	s.writeContacts(ctx.World, ctx.Tick)
}

func (s *collisionSystem) resetTick() {
	for _, buffers := range s.contacts {
		buffers.spare = buffers.spare[:0]
	}
	clear(s.tested)
	s.candidates = s.candidates[:0]
}

// reconcileContacts removes stale contact state so removing and later
// re-adding a collider or transform cannot preserve an old contact.
func (s *collisionSystem) reconcileContacts(world *core.World) {
	s.attachEntities = s.attachEntities[:0]
	for e := range s.ensure.Execute() {
		s.attachEntities = append(s.attachEntities, e)
	}
	for _, entity := range s.attachEntities {
		entity.AddComponent(world, Contacts{})
		delete(s.contacts, entity.ID())
	}

	s.attachEntities = s.attachEntities[:0]
	for e := range s.orphanNoTransf.Execute() {
		s.attachEntities = append(s.attachEntities, e)
	}
	for e := range s.orphanNoColl.Execute() {
		s.attachEntities = append(s.attachEntities, e)
	}
	{
		for _, entity := range s.attachEntities {
			entity.RemoveComponent[Contacts](world)
			delete(s.contacts, entity.ID())
		}
	}
}

func (s *collisionSystem) collectCandidates(changedIDs []core.EntityID, queries *Queries) {
	bp := queries.broadphase
	for _, id := range changedIDs {
		p := bp.proxies[id]
		if p == nil {
			continue
		}
		s.nearby = bp.grid.QueryOverlapsInto(p.bounds, s.nearby[:0])
		for _, neighbor := range s.nearby {
			if neighbor == id {
				continue
			}
			other := bp.proxies[neighbor]
			if other == nil || !p.collider.CanCollideWith(other.collider) {
				continue
			}
			s.addCandidate(canonicalPair(id, neighbor))
		}
	}
	for id, buffers := range s.contacts {
		for _, c := range buffers.current {
			if id < c.Other.ID() {
				s.addCandidate(pairKey{id, c.Other.ID()})
			}
		}
	}
}

func (s *collisionSystem) addCandidate(pair pairKey) {
	if _, ok := s.tested[pair]; ok {
		return
	}
	s.tested[pair] = struct{}{}
	s.candidates = append(s.candidates, pair)
}

func (s *collisionSystem) narrowPhase(queries *Queries) {
	proxies := queries.broadphase.proxies
	for _, pair := range s.candidates {
		a, okA := proxies[pair.a]
		b, okB := proxies[pair.b]
		if !okA || !okB || !a.collider.CanCollideWith(b.collider) {
			continue
		}
		hit := contactBetween(a.shape, b.shape)
		if !hit.collided {
			continue
		}
		trigger := a.collider.Trigger || b.collider.Trigger
		s.appendContact(pair.a, Contact{
			Other:       core.NewEntity(pair.b),
			Point:       hit.point,
			Normal:      hit.normal,
			Penetration: hit.penetration,
			Trigger:     trigger,
		})
		s.appendContact(pair.b, Contact{
			Other:       core.NewEntity(pair.a),
			Point:       hit.point,
			Normal:      hit.normal.Mul(-1),
			Penetration: hit.penetration,
			Trigger:     trigger,
		})
	}
}

func (s *collisionSystem) appendContact(id core.EntityID, c Contact) {
	buffers := s.contacts[id]
	if buffers == nil {
		buffers = &contactBuffers{}
		s.contacts[id] = buffers
	}
	buffers.spare = append(buffers.spare, c)
}

func (s *collisionSystem) writeContacts(world *core.World, tick uint64) {
	hub := core.Must(world.Resource[*signal.Hub]())

	for id, buffers := range s.contacts {
		entity := core.NewEntity(id)
		if !entity.HasComponent[Contacts](world) {
			delete(s.contacts, id)
			continue
		}
		slices.SortFunc(buffers.spare, func(x, y Contact) int {
			return cmp.Compare(x.Other.ID(), y.Other.ID())
		})
		current, previous := buffers.spare, buffers.current
		if slices.Equal(current, buffers.current) && slices.Equal(previous, buffers.previous) {
			continue
		}
		entity.SetComponent(world, Contacts{Current: current, Previous: previous})
		emitEdges(id, current, previous, tick, hub)
		buffers.spare = buffers.previous
		buffers.previous, buffers.current = previous, current
		if len(current) == 0 && len(previous) == 0 {
			delete(s.contacts, id)
		}
	}
}

func emitEdges(id core.EntityID, current, previous []Contact, tick uint64, hub *signal.Hub) {
	i, j := 0, 0
	for i < len(current) && j < len(previous) {
		switch {
		case current[i].Other.ID() < previous[j].Other.ID():
			hub.Emit(enteredSignal(id, current[i], tick))
			i++
		case current[i].Other.ID() > previous[j].Other.ID():
			hub.Emit(Exited{Entity: core.NewEntity(id), Other: previous[j].Other, Tick: tick})
			j++
		default:
			i++
			j++
		}
	}
	for ; i < len(current); i++ {
		hub.Emit(enteredSignal(id, current[i], tick))
	}
	for ; j < len(previous); j++ {
		hub.Emit(Exited{Entity: core.NewEntity(id), Other: previous[j].Other, Tick: tick})
	}
}

func enteredSignal(id core.EntityID, c Contact, tick uint64) Entered {
	return Entered{
		Entity:      core.NewEntity(id),
		Other:       c.Other,
		Point:       c.Point,
		Normal:      c.Normal,
		Penetration: c.Penetration,
		Trigger:     c.Trigger,
		Tick:        tick,
	}
}

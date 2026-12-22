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

// NewSystem returns the collision detector, which records overlaps in
// [Contacts].
//
// castrum.New registers it in Tick.Resolve under [SystemName]. Movement made
// in Tick.Update is visible to collision detection in the same tick. Read
// the resulting contacts in Tick.Cleanup. When registering it manually,
// provide [Queries] and a [signal.Hub] to the world.
//
// The system attaches [Contacts] to entities with both a [Collider] and a
// [core.WorldTransform], applies the full world transform including scale, and
// retains existing pairs long enough to report when a contact ends.
func NewSystem() core.SystemFunc {
	return newSystem().Update
}

func newSystem() *system {
	return &system{
		contacts:       make(map[core.EntityID]*contactBuffers),
		tested:         make(map[pairKey]struct{}),
		nearby:         make([]core.EntityID, 0, 16),
		attachEntities: make([]core.Entity, 0, 16),
	}
}

// system owns contact detection state. The [Queries] resource owns the
// broadphase shared with on-demand spatial queries.
type system struct {
	ensure         *core.Query2[Collider, core.WorldTransform]
	orphanNoTransf *core.Query2[Contacts, Collider]
	orphanNoColl   *core.Query1[Contacts]

	queries        *Queries
	contacts       map[core.EntityID]*contactBuffers
	tested         map[pairKey]struct{}
	candidates     []pairKey
	nearby         []core.EntityID
	attachEntities []core.Entity
	hub            *signal.Hub
}

// Update runs one fixed tick of collision detection: reconcile the
// Contacts components with who is a collider, sync the broad-phase
// index with changed colliders, collect and test candidate pairs,
// and write each entity's Contacts.
func (s *system) Update(ctx *core.Context) error {
	if s.ensure == nil {
		s.ensure = core.NewQuery2[Collider, core.WorldTransform](ctx.World).Exclude[Contacts]()
		s.orphanNoTransf = core.NewQuery2[Contacts, Collider](ctx.World).Exclude[core.WorldTransform]()
		s.orphanNoColl = core.NewQuery1[Contacts](ctx.World).Exclude[Collider]()
	}
	hub, err := ctx.World.Resource[*signal.Hub]()
	if err != nil {
		return errs.Wrapf("collision", "system.Update", err, "resolve signal hub; provide *signal.Hub to the world, typically signal.NewHub() through World.Provide, or construct the game with castrum.New")
	}
	s.hub = hub
	queries, err := ctx.World.Resource[*Queries]()
	if err != nil {
		return errs.Wrapf("collision", "system.Update", err, "resolve queries; provide *collision.Queries using collision.NewQueries, or construct the game with castrum.WithCollision")
	}
	s.queries = queries
	s.resetTick()

	if err := s.reconcileContacts(ctx.World); err != nil {
		return err
	}
	changedIDs, err := s.queries.sync(ctx.World, ctx.Tick)
	if err != nil {
		return err
	}
	s.collectCandidates(changedIDs)
	s.narrowPhase()
	return s.writeContacts(ctx.World, ctx.Tick)
}

func (s *system) resetTick() {
	for _, buffers := range s.contacts {
		buffers.spare = buffers.spare[:0]
	}
	clear(s.tested)
	s.candidates = s.candidates[:0]
}

// reconcileContacts removes stale contact state so removing and later
// re-adding a collider or transform cannot preserve an old contact.
func (s *system) reconcileContacts(world *core.World) error {
	s.attachEntities = s.attachEntities[:0]
	for e := range s.ensure.Execute() {
		s.attachEntities = append(s.attachEntities, e)
	}
	for _, entity := range s.attachEntities {
		if err := core.TryVoid(func() { entity.AddComponent(world, Contacts{}) }); err != nil {
			return errs.Wrapf("collision", "system.reconcileContacts", err, "attach contacts to entity %d", entity.ID())
		}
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
			if err := core.TryVoid(func() { entity.RemoveComponent[Contacts](world) }); err != nil {
				return errs.Wrapf("collision", "system.reconcileContacts", err, "detach contacts from entity %d", entity.ID())
			}
			delete(s.contacts, entity.ID())
		}
	}
	return nil
}

func (s *system) collectCandidates(changedIDs []core.EntityID) {
	bp := s.queries.broadphase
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

func (s *system) addCandidate(pair pairKey) {
	if _, ok := s.tested[pair]; ok {
		return
	}
	s.tested[pair] = struct{}{}
	s.candidates = append(s.candidates, pair)
}

func (s *system) narrowPhase() {
	proxies := s.queries.broadphase.proxies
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

func (s *system) appendContact(id core.EntityID, c Contact) {
	buffers := s.contacts[id]
	if buffers == nil {
		buffers = &contactBuffers{}
		s.contacts[id] = buffers
	}
	buffers.spare = append(buffers.spare, c)
}

func (s *system) writeContacts(world *core.World, tick uint64) error {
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
		if err := core.TryVoid(func() { entity.SetComponent(world, Contacts{Current: current, Previous: previous}) }); err != nil {
			return errs.Wrapf("collision", "system.writeContacts", err, "write contacts to entity %d", id)
		}
		s.emitEdges(id, current, previous, tick)
		buffers.spare = buffers.previous
		buffers.previous, buffers.current = previous, current
		if len(current) == 0 && len(previous) == 0 {
			delete(s.contacts, id)
		}
	}
	return nil
}

func (s *system) emitEdges(id core.EntityID, current, previous []Contact, tick uint64) {
	i, j := 0, 0
	for i < len(current) && j < len(previous) {
		switch {
		case current[i].Other.ID() < previous[j].Other.ID():
			s.hub.Emit(enteredSignal(id, current[i], tick))
			i++
		case current[i].Other.ID() > previous[j].Other.ID():
			s.hub.Emit(Exited{Entity: core.NewEntity(id), Other: previous[j].Other, Tick: tick})
			j++
		default:
			i++
			j++
		}
	}
	for ; i < len(current); i++ {
		s.hub.Emit(enteredSignal(id, current[i], tick))
	}
	for ; j < len(previous); j++ {
		s.hub.Emit(Exited{Entity: core.NewEntity(id), Other: previous[j].Other, Tick: tick})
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

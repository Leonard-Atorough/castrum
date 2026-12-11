package collision

import (
	"fmt"

	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/geom"
	"github.com/Leonard-Atorough/castrum/internal/spatial"
)

type proxy struct {
	collider Collider
	position geom.Vector2
	rotation float64
	shape    worldShape
	bounds   geom.Rect
}

type proxyChange struct {
	id    core.EntityID
	value proxy
}

type broadphase struct {
	grid    *spatial.Grid
	proxies map[core.EntityID]*proxy
	world   *core.World
	query   *core.Query2[Collider, core.Transform]
	seen    map[core.EntityID]struct{}

	updates    []proxyChange
	changes    []spatial.Change
	changedIDs []core.EntityID
	tick       uint64
}

func newBroadphase() (*broadphase, error) {
	grid, err := spatial.NewGrid(cellSize)
	if err != nil {
		return nil, fmt.Errorf("collision: create spatial index: %w", err)
	}
	return &broadphase{
		grid:    grid,
		proxies: make(map[core.EntityID]*proxy),
		seen:    make(map[core.EntityID]struct{}),
	}, nil
}

// Sync stages the changed collider state before changing the index. A
// validation or grid-batch error leaves the published proxies and tick intact.
func (b *broadphase) Sync(world *core.World, tick uint64) ([]core.EntityID, error) {
	if b.world != nil && b.world != world {
		return nil, fmt.Errorf("collision: Queries resource is already bound to another world")
	}
	if b.query == nil {
		b.world = world
		b.query = core.NewQuery2[Collider, core.Transform](world).Changed()
	}

	clear(b.seen)
	b.updates = b.updates[:0]
	b.changes = b.changes[:0]
	b.changedIDs = b.changedIDs[:0]

	for e, row := range b.query.Execute() {
		id := e.ID()
		collider := *row.A
		if !collider.Active {
			b.stageRemoval(id)
			continue
		}
		transform := *row.B
		shape := transformShape(collider.shape, collider.Offset, transform)
		if shape.shape == nil || !shape.bounds.IsValid() {
			b.query.Rewind()
			return nil, fmt.Errorf("collision: entity %d has no usable collider shape", id)
		}

		next := proxy{
			collider: collider,
			position: transform.Position,
			rotation: transform.Rotation,
			shape:    shape.shape,
			bounds:   shape.bounds,
		}
		if current := b.proxies[id]; current == nil || current.bounds != next.bounds {
			b.changes = append(b.changes, spatial.Change{
				EntityID: id,
				Bounds:   next.bounds,
			})
		}
		b.updates = append(b.updates, proxyChange{id: id, value: next})
		b.changedIDs = append(b.changedIDs, id)
	}

	for _, r := range world.Removals[Collider]() {
		b.stageRemoval(r.Entity.ID())
	}
	for _, r := range world.Removals[core.Transform]() {
		b.stageRemoval(r.Entity.ID())
	}

	if err := b.grid.ApplyBatch(b.changes); err != nil {
		b.query.Rewind()
		return nil, fmt.Errorf("collision: apply spatial index changes: %w", err)
	}
	for _, update := range b.updates {
		if current := b.proxies[update.id]; current != nil {
			*current = update.value
		} else {
			value := update.value
			b.proxies[update.id] = &value
		}
	}
	for _, change := range b.changes {
		if change.Remove {
			delete(b.proxies, change.EntityID)
		}
	}
	b.tick = tick
	return b.changedIDs, nil
}

func (b *broadphase) stageRemoval(id core.EntityID) {
	if _, staged := b.seen[id]; staged {
		return
	}
	if _, has := b.proxies[id]; !has {
		return
	}
	b.seen[id] = struct{}{}
	b.changes = append(b.changes, spatial.Change{EntityID: id, Remove: true})
}

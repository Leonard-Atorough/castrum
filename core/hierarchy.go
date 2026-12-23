package core

import (
	"slices"

	"github.com/Leonard-Atorough/castrum/errs"
	"github.com/Leonard-Atorough/castrum/geom"
)

// Parent links an entity to its parent. Use [Entity.AddParent] and
// [Entity.RemoveParent] to keep the parent's [Children] in sync.
type Parent struct {
	// Entity is the parent entity.
	Entity Entity `json:"entity"`
	// NoCascade keeps this entity and its descendants when
	// [Commands.DestroyTree] reaches it; the entity is detached instead.
	NoCascade bool `json:"no_cascade"`
}

// Children lists an entity's children. Use [Entity.AddParent] and
// [Entity.RemoveParent] to maintain the links.
type Children struct {
	// Entities lists the child entities.
	Entities []Entity `json:"entities"`
}

// AddParent attaches e to parent, replacing any existing parent and updating
// both parents' [Children] components. It leaves e's local [Transform]
// unchanged, so its world pose can change. If noCascade is true,
// [Commands.DestroyTree] detaches e instead of destroying its subtree.
//
// AddParent panics if either entity is not live, the link would form a cycle,
// or updating the hierarchy fails. Use [Commands.Attach] to defer the
// operation.
func (e Entity) AddParent(w *World, parent Entity, noCascade bool) {
	if !w.HasEntity(e) || !w.HasEntity(parent) || e == parent {
		fail("Entity.AddParent", errs.Newf("core", "Entity.AddParent", "invalid attach %d -> %d", e.id, parent.id))
	}
	for p := parent; w.HasEntity(p); {
		par, ok := p.Component[Parent](w)
		if !ok {
			break
		}
		if par.Entity == e {
			fail("Entity.AddParent", errs.Newf("core", "Entity.AddParent", "cycle detected %d -> %d", e.id, parent.id))
		}
		p = par.Entity
	}
	addChild(w, parent, e)
	e.AddComponent(w, Parent{Entity: parent, NoCascade: noCascade})
}

// RemoveParent detaches e from its parent and removes e from the parent's
// [Children]. It leaves e's local [Transform] unchanged, so its world pose
// can change. An entity without a [Parent], including a non-live entity,
// is unchanged.
//
// RemoveParent panics if updating the hierarchy fails. Use
// [Commands.Detach] to defer the operation.
func (e Entity) RemoveParent(w *World) {
	old, ok := e.Component[Parent](w)
	if !ok {
		return
	}
	removeChild(w, old.Entity, e)
	e.RemoveComponent[Parent](w)
}

func addChild(w *World, parent, child Entity) {
	if old, ok := child.Component[Parent](w); ok {
		removeChild(w, old.Entity, child)
	}
	if _, ok := parent.Component[Children](w); !ok {
		parent.AddComponent(w, Children{Entities: []Entity{child}})
		return
	}
	parent.Update(w, func(c *Children) {
		if !slices.Contains(c.Entities, child) {
			c.Entities = append(c.Entities, child)
		}
	})
}

func removeChild(w *World, parent, child Entity) {
	if !parent.HasComponent[Children](w) {
		return
	}
	parent.Update(w, func(c *Children) {
		if i := slices.Index(c.Entities, child); i >= 0 {
			c.Entities = slices.Delete(c.Entities, i, i+1)
		}
	})
}

// Attach queues [Entity.AddParent] for child. If either entity is not live,
// the command is logged and skipped during [Commands.Flush]. Other attachment
// failures panic.
func (c *Commands) Attach(child, parent Entity, noCascade bool) {
	c.pending = append(c.pending, attachCommand{child: child, parent: parent, noCascade: noCascade})
}

// Detach queues [Entity.RemoveParent] for child. A child without a parent,
// including a non-live entity, is unchanged. Detachment failures panic.
func (c *Commands) Detach(child Entity) {
	c.pending = append(c.pending, detachCommand{child: child})
}

// DestroyTree queues destruction of entity and its descendants. Descendants
// with [Parent.NoCascade] are detached along with their subtrees; their world
// transform is decomposed into their local [Transform], if present. A
// non-live entity is ignored. Destruction failures panic.
func (c *Commands) DestroyTree(entity Entity) {
	c.pending = append(c.pending, destroyTreeCommand{entity: entity})
}

type attachCommand struct {
	child     Entity
	parent    Entity
	noCascade bool
}

func (c attachCommand) Apply(w *World) {
	if !w.HasEntity(c.child) || !w.HasEntity(c.parent) {
		skipCommand(c, errs.Newf("core", "attachCommand.Apply", "attach %d -> %d: both entities must be live", c.child.ID(), c.parent.ID()))
		return
	}
	c.child.AddParent(w, c.parent, c.noCascade)
}

type detachCommand struct {
	child Entity
}

func (c detachCommand) Apply(w *World) {
	c.child.RemoveParent(w)
}

type destroyTreeCommand struct {
	entity Entity
}

func (c destroyTreeCommand) Apply(w *World) {
	if w.HasEntity(c.entity) {
		w.DestroyTree(c.entity)
	}
}

// DestroyTree destroys entity and its descendants. A non-live entity is
// ignored. A child whose [Parent.NoCascade] is true is detached instead, with
// its world transform baked into its local [Transform]; its subtree is
// retained. DestroyTree panics on failure; earlier changes are not rolled back.
func (w *World) DestroyTree(entity Entity) {
	if !w.HasEntity(entity) {
		return
	}
	if children, ok := entity.Component[Children](w); ok {
		for _, child := range slices.Clone(children.Entities) {
			if !w.HasEntity(child) {
				continue
			}
			if p, ok := child.Component[Parent](w); ok && p.NoCascade {
				orphanChild(w, child)
			} else {
				w.DestroyTree(child)
			}
		}
	}
	w.DestroyEntity(entity)
}

func orphanChild(w *World, child Entity) {
	m, ok := WorldMatrix(w, child)
	if !ok {
		child.RemoveParent(w)
		return
	}
	pos, rot, scale := geom.Transformation2D(m).FromMatrix()

	if child.HasComponent[PrevTransform](w) {
		child.RemoveComponent[PrevTransform](w)
	}
	child.AddComponent(w, Transform{Position: pos, Rotation: rot, Scale: scale})
	child.RemoveParent(w)
}

// HierarchyPropagationSystemName is the engine's transform propagation system
// name.
const HierarchyPropagationSystemName = "engine.hierarchy-propagation"

// NewTransformPropagationSystem returns a system that updates each entity's
// [WorldTransform] from its local [Transform] and ancestor transforms. It
// reports an error if a resulting world transform is invalid; earlier updates
// remain applied. The system binds to the world of its first call.
//
// The engine registers it in Tick.Resolve under
// [HierarchyPropagationSystemName].
func NewTransformPropagationSystem() SystemFunc {
	var flat *Query2[WorldTransform, Transform]
	var nested *Query3[Parent, Transform, WorldTransform]
	return func(ctx *Context) error {
		if flat == nil {
			flat = NewQuery2[WorldTransform, Transform](ctx.World).Exclude[Parent]()
			nested = NewQuery3[Parent, Transform, WorldTransform](ctx.World)
		}
		for entity, row := range flat.Execute() {
			next := WorldTransform(row.B.Matrix())
			if err := next.Validate(); err != nil {
				return errs.Wrapf("core", "NewTransformPropagationSystem", err, "entity %d", entity.ID())
			}
			if next != *row.A {
				*row.A = next
				row.MarkChangedT[WorldTransform]()
			}
		}
		for entity, row := range nested.Execute() {
			next, _ := WorldMatrix(ctx.World, entity)
			if err := next.Validate(); err != nil {
				return errs.Wrapf("core", "NewTransformPropagationSystem", err, "entity %d", entity.ID())
			}
			if next != *row.C {
				*row.C = next
				row.MarkChangedT[WorldTransform]()
			}
		}
		return nil
	}
}

// WorldMatrix computes e's world transform from its local [Transform] and
// those of its live ancestors. Entities without a Transform contribute the
// identity, and traversal stops at a non-live parent. It reports false if e
// is not live. It computes the result directly rather than reading or
// updating [WorldTransform].
func WorldMatrix(w *World, e Entity) (WorldTransform, bool) {
	if !w.HasEntity(e) {
		return WorldTransform{}, false
	}
	m := geom.Identity()
	if tr, ok := e.Component[Transform](w); ok {
		m = tr.Matrix()
	}
	for p, ok := e.Component[Parent](w); ok && w.HasEntity(p.Entity); {
		if pt, ok := p.Entity.Component[Transform](w); ok {
			m = m.Concat(pt.Matrix())
		}
		p, ok = p.Entity.Component[Parent](w)
	}
	return WorldTransform(m), true
}

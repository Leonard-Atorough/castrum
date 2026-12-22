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
// or updating the hierarchy fails. Use [Entity.TryAddParent] to handle errors
// or [Commands.Attach] to defer the operation.
func (e Entity) AddParent(w *World, parent Entity, noCascade bool) {
	must("Entity.AddParent", e, e.TryAddParent(w, parent, noCascade))
}

// TryAddParent is [Entity.AddParent] with an error return instead of a panic.
// Hierarchy changes made before an error are not rolled back.
func (e Entity) TryAddParent(w *World, parent Entity, noCascade bool) error {
	if !w.HasEntity(e) || !w.HasEntity(parent) || e == parent {
		return errs.Newf("core", "Entity.TryAddParent", "invalid attach %d -> %d", e.id, parent.id)
	}
	for p := parent; w.HasEntity(p); {
		par, ok := p.Component[Parent](w)
		if !ok {
			break
		}
		if par.Entity == e {
			return errs.Newf("core", "Entity.TryAddParent", "cycle detected %d -> %d", e.id, parent.id)
		}
		p = par.Entity
	}
	if err := addChild(w, parent, e); err != nil {
		return errs.Wrap("core", "Entity.TryAddParent", err)
	}
	return errs.Wrap("core", "Entity.TryAddParent", e.TryAddComponent(w, Parent{Entity: parent, NoCascade: noCascade}))
}

// RemoveParent detaches e from its parent and removes e from the parent's
// [Children]. It leaves e's local [Transform] unchanged, so its world pose
// can change. An entity without a [Parent], including a non-live entity,
// is unchanged.
//
// RemoveParent panics if updating the hierarchy fails. Use
// [Entity.TryRemoveParent] to handle errors or [Commands.Detach] to defer
// the operation.
func (e Entity) RemoveParent(w *World) {
	must("Entity.RemoveParent", e, e.TryRemoveParent(w))
}

// TryRemoveParent is [Entity.RemoveParent] with an error return instead of a
// panic. Hierarchy changes made before an error are not rolled back.
func (e Entity) TryRemoveParent(w *World) error {
	old, ok := e.Component[Parent](w)
	if !ok {
		return nil
	}
	if err := removeChild(w, old.Entity, e); err != nil {
		return errs.Wrap("core", "Entity.TryRemoveParent", err)
	}
	return errs.Wrap("core", "Entity.TryRemoveParent", e.TryRemoveComponent[Parent](w))
}

func addChild(w *World, parent, child Entity) error {
	if old, ok := child.Component[Parent](w); ok {
		if err := removeChild(w, old.Entity, child); err != nil {
			return err
		}
	}
	if _, ok := parent.Component[Children](w); !ok {
		return parent.TryAddComponent(w, Children{Entities: []Entity{child}})
	}
	return parent.TryUpdate(w, func(c *Children) {
		if !slices.Contains(c.Entities, child) {
			c.Entities = append(c.Entities, child)
		}
	})
}

func removeChild(w *World, parent, child Entity) error {
	if !parent.HasComponent[Children](w) {
		return nil
	}
	return parent.TryUpdate(w, func(c *Children) {
		if i := slices.Index(c.Entities, child); i >= 0 {
			c.Entities = slices.Delete(c.Entities, i, i+1)
		}
	})
}

// Attach queues [Entity.AddParent] for child. Errors are returned by
// [Commands.Flush].
func (c *Commands) Attach(child, parent Entity, noCascade bool) {
	c.pending = append(c.pending, attachCommand{child: child, parent: parent, noCascade: noCascade})
}

// Detach queues [Entity.RemoveParent] for child. Errors are returned by
// [Commands.Flush].
func (c *Commands) Detach(child Entity) {
	c.pending = append(c.pending, detachCommand{child: child})
}

// DestroyTree queues destruction of entity and its descendants. Descendants
// with [Parent.NoCascade] are detached along with their subtrees; their world
// transform is decomposed into their local [Transform], if present. A
// non-live entity is ignored. Errors are returned by [Commands.Flush].
func (c *Commands) DestroyTree(entity Entity) {
	c.pending = append(c.pending, destroyTreeCommand{entity: entity})
}

type attachCommand struct {
	child     Entity
	parent    Entity
	noCascade bool
}

func (c attachCommand) Apply(w *World) error {
	return c.child.TryAddParent(w, c.parent, c.noCascade)
}

type detachCommand struct {
	child Entity
}

func (c detachCommand) Apply(w *World) error {
	return c.child.TryRemoveParent(w)
}

type destroyTreeCommand struct {
	entity Entity
}

func (c destroyTreeCommand) Apply(w *World) error {
	return w.TryDestroyTree(c.entity)
}

// DestroyTree destroys entity and its descendants, panicking on error. See
// [World.TryDestroyTree].
func (w *World) DestroyTree(entity Entity) {
	must("World.DestroyTree", entity, w.TryDestroyTree(entity))
}

// TryDestroyTree destroys entity and its descendants. A child whose
// [Parent.NoCascade] is true is detached instead, with its current world
// transform baked into its local [Transform]; its subtree is retained.
func (w *World) TryDestroyTree(entity Entity) error {
	if !w.HasEntity(entity) {
		return nil
	}
	if children, ok := entity.Component[Children](w); ok {
		for _, child := range slices.Clone(children.Entities) {
			if !w.HasEntity(child) {
				continue
			}
			if p, ok := child.Component[Parent](w); ok && p.NoCascade {
				if err := orphanChild(w, child); err != nil {
					return err
				}
			} else if err := w.TryDestroyTree(child); err != nil {
				return err
			}
		}
	}
	return w.TryDestroyEntity(entity)
}

func orphanChild(w *World, child Entity) error {
	m, ok := WorldMatrix(w, child)
	if !ok {
		return child.TryRemoveParent(w)
	}
	pos, rot, scale := geom.Transformation2D(m).FromMatrix()

	if child.HasComponent[PrevTransform](w) {
		if err := child.TryRemoveComponent[PrevTransform](w); err != nil {
			return err
		}
	}
	if err := child.TryAddComponent(w, Transform{Position: pos, Rotation: rot, Scale: scale}); err != nil {
		return err
	}
	return child.TryRemoveParent(w)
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

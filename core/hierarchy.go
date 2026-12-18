package core

import "github.com/Leonard-Atorough/castrum/geom"

// HierarchyPropagationSystemName is the name under which castrum.New registers
// [NewTransformPropagationSystem] in Tick.Resolve.
const HierarchyPropagationSystemName = "engine.hierarchy-propagation"

// Parent identifies an entity's immediate parent in the transform hierarchy.
// Use [Commands.Attach] and [Commands.Detach] to keep the parent's [Children]
// component in sync; direct changes to Parent are not reconciled.
type Parent struct {
	// Entity is the immediate parent. Its [Transform] contributes to world
	// transforms when present.
	Entity    Entity
	noCascade bool
}

// Children stores the handles of an entity's direct children.
type Children struct {
	// Entities lists the direct children. Use [Commands.Attach] and
	// [Commands.Detach] to keep this list synchronized with [Parent].
	Entities []Entity
	cascade  bool
}

// NewTransformPropagationSystem returns a system that computes
// [WorldTransform] for entities with [Parent], [Transform], and
// [WorldTransform]. It composes each entity's local transform with the
// transforms of its live ancestors, skipping ancestors without [Transform].
// Entities without [Parent] are not updated.
func NewTransformPropagationSystem() SystemFunc {
	var query *Query3[Parent, Transform, WorldTransform]
	return func(ctx *Context) error {
		if query == nil {
			query = NewQuery3[Parent, Transform, WorldTransform](ctx.World)
		}
		for _, row := range query.Execute() {
			child := row.B.Matrix()
			parent := row.A.Entity
			for parent != (Entity{}) && ctx.World.HasEntity(parent) {
				if parentTransform, ok := parent.Component[Transform](ctx.World); ok {
					child = child.Concat(parentTransform.Matrix())
				}
				p, ok := parent.Component[Parent](ctx.World)
				if !ok {
					break
				}
				parent = p.Entity
			}
			next := WorldTransform(child)
			if next != *row.C {
				*row.C = next
				row.MarkChangedT[WorldTransform]()
			}
		}
		return nil
	}
}

// Attach queues linking child under parent. At [Commands.Flush], it adds the
// child's [Parent] and records the child in the parent's [Children]. If
// noCascade is true, the child is orphaned rather than destroyed when the
// parent is destroyed. Invalid links, including cycles, are reported by
// [Commands.Flush].
func (c *Commands) Attach(child, parent Entity, noCascade bool) {
	c.pending = append(c.pending, attachCommand{child: child, parent: parent, noCascade: noCascade})
}

// Detach queues removing child's [Parent] link and its corresponding entry in
// the parent's [Children], applied at the next [Commands.Flush]. It has no
// effect if child has no parent.
func (c *Commands) Detach(child Entity) {
	c.pending = append(c.pending, detachCommand{child: child})
}

// DestroyTree queues destroying entity and its descendants. A child is
// destroyed only when its parent is configured to cascade destruction and the
// child was attached with noCascade false; otherwise the child is orphaned.
// When an orphan has both [Transform] and [WorldTransform], its current world
// transform is written back as its local Transform. The operation is applied
// at the next [Commands.Flush].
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
	return destroyTree(w, c.entity)
}

func destroyTree(w *World, e Entity) error {
	if !w.HasEntity(e) {
		return nil
	}
	if children, ok := e.Component[Children](w); ok {
		for _, child := range children.Entities {
			if !w.HasEntity(child) {
				continue
			}
			p, _ := child.Component[Parent](w)
			if p.noCascade || !children.cascade {
				if err := orphanChild(w, child); err != nil {
					return err
				}
			} else if err := destroyTree(w, child); err != nil {
				return err
			}
		}
	}
	return w.TryDestroyEntity(e)
}

// orphanChild detaches child from its parent, baking the child's current
// world transform into its local [Transform] so it does not snap back to its
// old local position on the next propagation pass.
func orphanChild(w *World, child Entity) error {
	if world, ok := child.Component[WorldTransform](w); ok {
		if _, has := child.Component[Transform](w); has {
			pos, rot, scale := geom.Transformation2D(world).FromMatrix()
			if err := child.TrySetComponent(w, Transform{Position: pos, Rotation: rot, Scale: scale}); err != nil {
				return err
			}
		}
	}
	return child.TryRemoveParent(w)
}

package core

// Parent identifies an entity's immediate parent in the transform hierarchy.
type Parent struct {
	// Entity is the parent whose transform contributes to this entity's world
	// transform.
	Entity    Entity
	noCascade bool
}

// Children stores child entity handles for an entity.
type Children struct {
	// Entities lists the child entities associated with this entity.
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

// NewHeirarchyReconcileSystem returns a placeholder system. It currently does
// not reconcile [Parent] and [Children] components.
func NewHeirarchyReconcileSystem() SystemFunc {
	return func(ctx *Context) error {
		return nil
	}
}

package scene

import (
	"errors"
	"reflect"
	"slices"
	"strings"

	"github.com/Leonard-Atorough/castrum/asset"
	"github.com/Leonard-Atorough/castrum/core"
	"github.com/Leonard-Atorough/castrum/errs"
)

// Scene builds a [Node] tree from props.
type Scene func(props any) (Node, error)

// Of wraps a typed builder as a [Scene].
//
// The returned scene reports an error if props cannot be asserted to P.
func Of[P any](build func(P) Node) Scene {
	return func(props any) (Node, error) {
		p, ok := props.(P)
		if !ok {
			return Node{}, errs.Newf("scene", "Of", "props type %T, want %v", props, reflect.TypeFor[P]())
		}
		return build(p), nil
	}
}

// Preload describes a typed asset to load before entering a scene.
// Use [Warm] to create one.
type Preload interface {
	warm(loader *asset.Loader) error
	id() asset.ID
}

// Warm declares that the asset at id should be loaded as T before scene entry.
func Warm[T any](id asset.ID) Preload {
	return warm[T]{path: id}
}

type warm[T any] struct{ path asset.ID }

func (w warm[T]) id() asset.ID { return w.path }

func (w warm[T]) warm(loader *asset.Loader) error {
	if _, err := loader.Load[T](string(w.path)); err != nil {
		return err
	}
	return nil
}

// Node describes an entity in a scene tree.
type Node struct {
	// Key identifies the node among its siblings. It must be nonempty and contain no "/".
	Key string
	// Assets lists assets to load before the scene enters.
	Assets []Preload
	// Components are the non-nil, non-pointer values attached to the entity.
	// Component-specific validation runs when the entity is created.
	Components []any
	// Children are nested scene nodes, not a transform hierarchy.
	Children []Node
	// Persistent marks the node as persistent for game runtime serialization.
	// Persistent nodes are kept across saves but do not affect scene lifetime.
	Persistent bool
}

func validateNode(path string, n Node, seen map[string]bool) error {
	if n.Key == "" {
		return errs.Newf("scene", "validateNode", "node at %q has an empty key", path)
	}
	if strings.Contains(n.Key, "/") {
		return errs.Newf("scene", "validateNode", "node key %q must not contain '/'", n.Key)
	}
	if seen[n.Key] {
		return errs.Newf("scene", "validateNode", "duplicate sibling key %q", n.Key)
	}
	seen[n.Key] = true
	for i, c := range n.Components {
		if c == nil {
			return errs.Newf("scene", "validateNode", "node %q: component at index %d is nil", n.Key, i)
		}
		if reflect.TypeOf(c).Kind() == reflect.Pointer {
			return errs.Newf("scene", "validateNode", "node %q: component at index %d (%T) is a pointer", n.Key, i, c)
		}
	}
	childSeen := make(map[string]bool, len(n.Children))
	for _, child := range n.Children {
		if err := validateNode(path+"/"+child.Key, child, childSeen); err != nil {
			return err
		}
	}
	return nil
}

func validate(scene Scene, props any) (Node, error) {
	tree, err := scene(props)
	if err != nil {
		return Node{}, err
	}
	return tree, validateNode(tree.Key, tree, map[string]bool{})
}

// InstanceID identifies a scene instance within a [Director].
type InstanceID uint64

type instance struct {
	id       InstanceID
	name     string
	hooks    Hooks
	tree     Node
	entities []core.Entity
	live     bool
}

func enter(world *core.World, loader *asset.Loader, inst *instance, tree Node) error {
	if inst.live {
		return errs.Newf("scene", "enter", "enter called on already live instance")
	}
	if err := preload(loader, tree); err != nil {
		return err
	}

	entities, err := spawnTree(world, nil, core.Entity{}, "", tree)
	if err != nil {
		return errors.Join(err, destroy(world, entities))
	}
	inst.tree = tree
	inst.entities = entities
	inst.live = true
	return nil
}

func spawnTree(world *core.World, entities []core.Entity, parent core.Entity, path string, n Node) ([]core.Entity, error) {
	entity, err := core.Try(func() core.Entity { return world.NewEntity(n.Components...) })
	if err != nil {
		return entities, errs.Wrapf("scene", "spawnTree", err, "spawn node %q", join(path, n.Key))
	}
	entities = append(entities, entity)
	nodePath := join(path, n.Key)
	if parent != (core.Entity{}) {
		if err := core.TryVoid(func() { entity.AddParent(world, parent, false) }); err != nil {
			return entities, errs.Wrapf("scene", "spawnTree", err, "attach node %q", nodePath)
		}
	}
	for _, c := range n.Children {
		if entities, err = spawnTree(world, entities, entity, nodePath, c); err != nil {
			return entities, err
		}
	}
	return entities, nil
}

func exit(world *core.World, inst *instance) error {
	errList := destroy(world, inst.entities)
	inst.live = false
	inst.entities = nil
	inst.tree = Node{}
	return errList
}

func destroy(world *core.World, entities []core.Entity) error {
	var errList []error
	var roots []core.Entity
	for _, ent := range entities {
		if !world.HasEntity(ent) {
			errList = append(errList, errs.Newf("scene", "destroy", "destroy entity %d: not live", ent.ID()))
			continue
		}
		if p, ok := ent.Component[core.Parent](world); ok && world.HasEntity(p.Entity) {
			continue
		}
		roots = append(roots, ent)
	}
	for _, root := range roots {
		if err := core.TryVoid(func() { world.DestroyTree(root) }); err != nil {
			errList = append(errList, errs.Wrapf("scene", "destroy", err, "destroy entity %d", root.ID()))
		}
	}
	return errors.Join(errList...)
}

func join(path, key string) string {
	if path == "" {
		return key
	}
	return path + "/" + key
}

// ErrAssetLoadFailed identifies a failure to preload a scene asset.
var ErrAssetLoadFailed = errors.New("scene: asset load failed")

func preload(loader *asset.Loader, tree Node) error {
	return walkAssets(tree, func(p Preload) error {
		if err := p.warm(loader); err != nil {
			return errs.Wrapf("scene", "preload", errors.Join(ErrAssetLoadFailed, err), "%s: %s", ErrAssetLoadFailed, p.id())
		}
		return nil
	})
}

func walkAssets(n Node, visit func(Preload) error) error {
	for _, p := range n.Assets {
		if err := visit(p); err != nil {
			return err
		}
	}
	for _, child := range n.Children {
		if err := walkAssets(child, visit); err != nil {
			return err
		}
	}
	return nil
}

// Handle identifies a scene instance in lifecycle callbacks.
type Handle struct {
	id       InstanceID
	director *Director
}

// ID returns the id of the handle's scene instance.
func (h Handle) ID() InstanceID { return h.id }

// Hooks contains scene lifecycle callbacks.
type Hooks struct {
	// Enter is the callback for scene entry.
	Enter func(ctx *core.Context, handle *Handle) error
	// Exit is the callback for scene exit.
	Exit func(ctx *core.Context, handle *Handle) error
}

// cloneTree returns a deep copy of n with fresh slices, so a queued tree
// cannot change through slices the builder still holds.
func cloneTree(n Node) Node {
	c := n
	c.Components = slices.Clone(n.Components)
	c.Assets = slices.Clone(n.Assets)
	c.Children = make([]Node, len(n.Children))
	for i := range n.Children {
		c.Children[i] = cloneTree(n.Children[i])
	}
	return c
}

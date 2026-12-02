package core

// Feature registers a capability during game construction.
type Feature interface {
	Register(*Registrar) error
}

// Registrar registers resources and systems during feature installation.
// It must not be used after the feature's Register method returns.
type Registrar struct {
	world *World
	add   func(Phase, string, SystemFunc) error
	first func(Phase, string, SystemFunc) error
	last  func(Phase, string, SystemFunc) error
}

// NewRegistrar creates a registrar using world and the host's system registration
// functions. It panics if any argument is nil.
func NewRegistrar(world *World, add, first, last func(Phase, string, SystemFunc) error) *Registrar {
	if world == nil || add == nil || first == nil || last == nil {
		panic("core: registrar requires a world and system registration functions")
	}
	return &Registrar{world: world, add: add, first: first, last: last}
}

// InsertResource registers value under type T using [World.InsertResource].
func (r *Registrar) InsertResource[T any](value T) error {
	return r.world.InsertResource(value)
}

// AddSystem registers a system after previously registered regular systems.
func (r *Registrar) AddSystem(phase Phase, name string, system SystemFunc) error {
	return r.add(phase, name, system)
}

// AddSystemFirst registers a system before regular systems in its phase.
// First systems run in registration order after the phase's opening boundary.
func (r *Registrar) AddSystemFirst(phase Phase, name string, system SystemFunc) error {
	return r.first(phase, name, system)
}

// AddSystemLast registers the closing system of its phase.
// It returns an error if the phase already has a closing system.
func (r *Registrar) AddSystemLast(phase Phase, name string, system SystemFunc) error {
	return r.last(phase, name, system)
}

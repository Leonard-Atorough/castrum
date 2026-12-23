package core

// Validatable is implemented by components and resources with value
// constraints. Entity and resource operations validate values they store.
// Writes through query row pointers bypass validation; systems that consume
// such values must validate them when needed.
type Validatable interface {
	// Validate checks that the value satisfies its constraints.
	Validate() error
}

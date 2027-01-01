package errs

import "errors"

// Class classifies an error by kind so handlers can react to what failed,
// not just to its message. Any error in the engine may declare a class;
// unclassed errors are [ClassUnspecified].
type Class uint8

const (
	// ClassUnspecified is the zero class: the error declared no class.
	// Handlers should treat it as unknown, not as benign.
	ClassUnspecified Class = iota
	// ClassData marks recoverable runtime-data failures: a missing asset, a
	// failed read, a malformed save. The program can sensibly continue with
	// a fallback.
	ClassData
	// ClassBug marks programming bugs and invariant violations. Continuing
	// after one risks a corrupted state, so callers should halt or quarantine
	// rather than carry on.
	ClassBug
)

// String names the class for logs.
func (c Class) String() string {
	switch c {
	case ClassData:
		return "data"
	case ClassBug:
		return "bug"
	default:
		return "unspecified"
	}
}

// Classed is implemented by errors that declare their [Class]. Wrap an
// error with [WithClass] or implement this on a custom error type.
type Classed interface {
	Class() Class
}

// classedError wraps an error with a [Class]. It implements [Unwrap] so
// errors.Is and errors.As reach the cause.
type classedError struct {
	class Class
	err   error
}

func (e classedError) Error() string { return e.err.Error() }
func (e classedError) Unwrap() error { return e.err }
func (e classedError) Class() Class  { return e.class }

// WithClass returns err wrapped so [Classify] reports class. It returns nil
// for a nil err.
func WithClass(class Class, err error) error {
	if err == nil {
		return nil
	}
	return classedError{class: class, err: err}
}

// Classify reports the [Class] declared by err, searching the wrap chain
// for a [Classed]. It returns [ClassUnspecified] when no class is declared.
func Classify(err error) Class {
	var c Classed
	if errors.As(err, &c) {
		return c.Class()
	}
	return ClassUnspecified
}

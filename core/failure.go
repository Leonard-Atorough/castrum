package core

import (
	"github.com/Leonard-Atorough/castrum/errs"
)

// Failure is the panic value carried by every engine-declared panic. It
// embeds an [errs.Frame], so the same breadcrumb vocabulary serves panics
// and returned errors: errors.As reaches the [errs.Frame], and [errs.Chain]
// walks it. The direct API panics with Failure on programmer errors; [Try]
// and [TryVoid] convert a Failure panic into an error, while any other panic
// value (a bug such as a nil dereference) is re-panicked and always halts.
type Failure struct {
	errs.Frame
}

// Error returns the breadcrumb message in the form
// "castrum: <call>[: <message>]: <err>".
func (f Failure) Error() string {
	out := "castrum: " + f.Call
	if f.Message != "" {
		out += ": " + f.Message
	}
	if f.Err != nil {
		out += ": " + f.Err.Error()
	}
	return out
}

// Unwrap returns the embedded [errs.Frame] so errors.Is, errors.As, and
// [errs.Chain] reach the frame and its wrapped chain.
func (f Failure) Unwrap() error { return f.Frame }

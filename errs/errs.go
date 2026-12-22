// Package errs provides breadcrumb-style errors for Castrum. Each [Frame]
// records the package and operation that created or propagated an error, with
// optional context. A frame may wrap another frame or an ordinary Go error.
// [Chain] returns only the consecutive outer frames.
//
// With single-line messages and underlying errors, a returned error reads as
// the frames, one per line:
//
//	package: animation, call: Set.Validate, message: state "run"
//	package: animation, call: State.Validate, message: track "leg"
//	package: animation, call: Track.Validate, message: track "leg" fps must be finite and positive, got -1
//
// Create leaf errors with [Newf] and attach a frame to an accepted error with
// [Wrap] or [Wrapf]. Wrapping preserves the cause for [errors.Is] and
// [errors.As]. Use [Chain] to walk the consecutive frames programmatically and
// [Parse] to read a single rendered frame line.
//
// Each frame renders as "package: <pkg>, call: <call>", followed by
// ", message: <msg>" when it has a message. If it wraps an error, the frame
// appends a newline and that error's text. Fields and wrapped-error text are
// rendered verbatim, without escaping; they may contain newlines, and the
// result may end with a newline. The rendered text is diagnostic, not a
// reversible encoding of the error chain. [Parse] reads one frame line; it
// does not reconstruct a complete chain. For reliable parsing, Package must
// not contain ", call: " and Call must not contain ", message: ".
package errs

import (
	"errors"
	"fmt"
	"strings"
)

// Frame records one breadcrumb in an error chain: the package and operation
// where an error was created or propagated, and any context added there. Err
// holds the underlying error, if any. The zero value satisfies error but has
// no package or call context.
type Frame struct {
	// Package is the package the frame was created in, without the module
	// path, for example "animation".
	Package string
	// Call is the operation the frame was created in, typically
	// "Type.Method", for example "Track.Validate".
	Call string
	// Message is the detail added at this frame. It may be empty when the
	// frame only marks the call path.
	Message string
	// Err is the error accepted by this frame; nil for a leaf frame.
	Err error
}

// Error renders the frame's package, call, and optional message. When Err is
// non-nil, it appends a newline followed by Err.Error(). Fields and wrapped
// error text are not escaped, so the result may contain or end with newlines.
func (f Frame) Error() string {
	line := "package: " + f.Package + ", call: " + f.Call
	if f.Message != "" {
		line += ", message: " + f.Message
	}
	if f.Err != nil {
		return line + "\n" + f.Err.Error()
	}
	return line
}

// Unwrap returns Err so [errors.Is] and [errors.As] can inspect the underlying
// error.
func (f Frame) Unwrap() error {
	return f.Err
}

// Newf returns a leaf [Frame] for an error created at the given package and
// call, with a message formatted by [fmt.Sprintf]. The `%w` verb does not wrap
// an argument; use [Wrap] or [Wrapf] to attach an underlying error.
func Newf(pkg, call, format string, args ...any) Frame {
	return Frame{Package: pkg, Call: call, Message: fmt.Sprintf(format, args...)}
}

// Wrap returns an error whose dynamic type is [Frame], marking that the given
// package and call accepted err. It returns nil when err is nil.
func Wrap(pkg, call string, err error) error {
	if err == nil {
		return nil
	}
	return Frame{Package: pkg, Call: call, Err: err}
}

// Wrapf returns an error whose dynamic type is [Frame], marking that the given
// package and call accepted err. It adds a message formatted by [fmt.Sprintf]
// as the frame's own detail. The `%w` verb does not wrap an argument; err is
// the underlying error. Wrapf returns nil when err is nil.
func Wrapf(pkg, call string, err error, format string, args ...any) error {
	if err == nil {
		return nil
	}
	return Frame{Package: pkg, Call: call, Message: fmt.Sprintf(format, args...), Err: err}
}

// Chain returns the consecutive [Frame] values in err, starting with the
// outermost frame. It unwraps through non-frame errors (such as a wrapper
// carrying a Frame) via [errors.Unwrap] and stops at the first error that
// unwraps to nil. The underlying error remains available through err for
// [errors.Is] and [errors.As]; when a frame wraps it, its text appears in
// the rendered error.
func Chain(err error) []Frame {
	var out []Frame
	for err != nil {
		switch f := err.(type) {
		case Frame:
			out = append(out, f)
			err = f.Err
		case *Frame:
			if f != nil {
				out = append(out, *f)
				err = f.Err
				continue
			}
			return out
		default:
			next := errors.Unwrap(err)
			if next == nil || next == err {
				return out
			}
			err = next
		}
	}
	return out
}

// Parse reads one rendered frame line into a [Frame]. It requires the
// "package: " prefix and ", call: " separator. If ", message: " appears after
// the call, Parse stores everything after its first occurrence in Message;
// otherwise it stores the remaining text in Call. Parse preserves that text
// verbatim, including commas, colons, and newlines. It does not parse an
// appended wrapped error or a complete error chain. It returns false if the
// prefix or call separator is missing. The returned Frame's Err is nil.
func Parse(line string) (Frame, bool) {
	var f Frame
	rest, ok := strings.CutPrefix(line, "package: ")
	if !ok {
		return Frame{}, false
	}
	pkg, rest, ok := strings.Cut(rest, ", call: ")
	if !ok {
		return Frame{}, false
	}
	f.Package = pkg
	call, msg, hasMsg := strings.Cut(rest, ", message: ")
	f.Call = call
	if hasMsg {
		f.Message = msg
	}
	return f, true
}

// Frame satisfies the error interface.
var _ error = Frame{}

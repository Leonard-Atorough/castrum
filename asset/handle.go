package asset

import (
	"context"
	"errors"
	"sync"
)

var ErrCancelled = errors.New("asset: load cancelled")

type LoadState int

const (
	Pending LoadState = iota
	Ready
	Failed
	Cancelled
)

func (s LoadState) String() string {
	switch s {
	case Pending:
		return "Pending"
	case Ready:
		return "Ready"
	case Failed:
		return "Failed"
	case Cancelled:
		return "Cancelled"
	default:
		return "Unknown"
	}
}

type Handle[T any] struct {
	done   chan struct{} // channel to signal completion of the flight
	once   sync.Once
	state  LoadState // written inside the once.Do to ensure it's only set once
	result T
	err    error
}

func (h *Handle[T]) complete(state LoadState, r T, err error) {
	h.once.Do(func() {
		h.state, h.result, h.err = state, r, err
		close(h.done)
	})
}

func (h *Handle[T]) Wait(ctx context.Context) (T, error) {
	select {
	case <-h.done:
		switch h.state {
		case Ready:
			return h.result, nil
		case Failed:
			var zero T
			return zero, h.err
		case Cancelled:
			var zero T
			return zero, ErrCancelled
		}
	case <-ctx.Done():
		var zero T
		return zero, ctx.Err()
	}
	var zero T
	return zero, errors.New("asset: unexpected load state")
}

func (h *Handle[T]) State() LoadState {
	select {
	case <-h.done:
		return h.state
	default:
		return Pending
	}
}

func newHandle[T any]() *Handle[T] {
	return &Handle[T]{done: make(chan struct{})}
}

// Cancel detaches the handle from its load. The shared flight is unaffected;
// the handle reports Cancelled and Wait returns ErrCancelled.
func (h *Handle[T]) Cancel() {
	var zero T
	h.complete(Cancelled, zero, ErrCancelled)
}

// Err returns the load error if the handle is Failed, and nil otherwise.
func (h *Handle[T]) Err() error {
	select {
	case <-h.done:
		if h.state == Failed {
			return h.err
		}
		return nil
	default:
		return nil
	}
}

func (h *Handle[T]) Get() (T, bool) {
	select {
	case <-h.done:
		if h.state == Ready {
			return h.result, true
		}
	default:
	}
	var zero T
	return zero, false
}

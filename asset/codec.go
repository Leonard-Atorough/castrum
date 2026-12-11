package asset

import (
	"fmt"
	"io"
	"reflect"
	"sync"
)

// Decoder decodes a value of type T from a reader without closing it.
// The returned value must not retain the reader.
type Decoder[T any] func(io.Reader) (T, error)

// Encoder encodes a value of type T to a writer without closing it.
type Encoder[T any] func(io.Writer, T) error

// Codecs configures typed encoders and decoders. Its zero value is empty.
// Loaders and savers read it on every call, so registrations and replacements
// made after construction take effect for them. Registered closures must
// support concurrent calls if used concurrently.
//
// Registration is safe for concurrent use. Codecs must not be copied.
type Codecs struct {
	mu       sync.RWMutex
	decoders map[codecKey]any
	encoders map[codecKey]any
}

// NewCodecs returns codecs with backend-free texture and font decoders and
// paired JSON codecs for [Sheet], whose decoder validates metadata.
// Other JSON types require registration. Audio decoders are runner-owned.
func NewCodecs() *Codecs {
	c := &Codecs{}
	c.registerDefaults()
	return c
}

// SetDecoder installs or replaces d for T and format. Nil decoders and
// empty formats are errors. Existing loaders use the new decoder on their next
// call.
func (c *Codecs) SetDecoder[T any](format Format, d Decoder[T]) error {
	if c == nil {
		return fmt.Errorf("castrum: asset: Codecs.SetDecoder: codecs cannot be nil")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.setDecoder(codecKey{reflect.TypeFor[T](), format}, d)
}

// SetEncoder installs or replaces e for T and format. Nil encoders and
// empty formats are errors. Existing savers use the new encoder on their next
// call.
func (c *Codecs) SetEncoder[T any](format Format, e Encoder[T]) error {
	if c == nil {
		return fmt.Errorf("castrum: asset: Codecs.SetEncoder: codecs cannot be nil")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.setEncoder(codecKey{reflect.TypeFor[T](), format}, e)
}

// The caller holds c.mu when updating either table.
func (c *Codecs) setDecoder[T any](key codecKey, d Decoder[T]) error {
	if d == nil {
		return fmt.Errorf("castrum: asset: Codecs.setDecoder: decoder cannot be nil")
	}
	if key.format == "" {
		return fmt.Errorf("castrum: asset: Codecs.setDecoder: format cannot be empty")
	}
	if c.decoders == nil {
		c.decoders = make(map[codecKey]any)
	}
	c.decoders[key] = d
	return nil
}

func (c *Codecs) setEncoder[T any](key codecKey, e Encoder[T]) error {
	if e == nil {
		return fmt.Errorf("castrum: asset: Codecs.setEncoder: encoder cannot be nil")
	}
	if key.format == "" {
		return fmt.Errorf("castrum: asset: Codecs.setEncoder: format cannot be empty")
	}
	if c.encoders == nil {
		c.encoders = make(map[codecKey]any)
	}
	c.encoders[key] = e
	return nil
}

func (c *Codecs) decoderValue(key codecKey) (any, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	d, ok := c.decoders[key]
	return d, ok
}

func (c *Codecs) encoderValue(key codecKey) (any, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	e, ok := c.encoders[key]
	return e, ok
}

// HasDecoder reports whether a decoder for T and format is registered.
func (c *Codecs) HasDecoder[T any](format Format) bool {
	if c == nil {
		return false
	}
	_, ok := c.decoderValue(codecKey{reflect.TypeFor[T](), format})
	return ok
}

func (c *Codecs) decoder[T any](format Format) (Decoder[T], error) {
	key := codecKey{reflect.TypeFor[T](), format}
	d, ok := c.decoderValue(key)
	if !ok {
		return nil, fmt.Errorf("castrum: asset: Codecs.decoder: no decoder registered for type %v and format %q", key.typ, format)
	}
	return d.(Decoder[T]), nil
}

func (c *Codecs) encoder[T any](format Format) (Encoder[T], error) {
	key := codecKey{reflect.TypeFor[T](), format}
	e, ok := c.encoderValue(key)
	if !ok {
		return nil, fmt.Errorf("castrum: asset: Codecs.encoder: no encoder registered for type %v and format %q", key.typ, format)
	}
	return e.(Encoder[T]), nil
}

type codecKey struct {
	typ    reflect.Type
	format Format
}

func isNilPointer(value any) bool {
	if value == nil {
		return true
	}
	v := reflect.ValueOf(value)
	return v.Kind() == reflect.Pointer && v.IsNil()
}

// Decode reads one value of type T in format from reader using the registered
// decoder. It returns an error naming the type and format when none is
// registered.
func (c *Codecs) Decode[T any](reader io.Reader, format Format) (T, error) {
	d, err := c.decoder[T](format)
	if err != nil {
		var zero T
		return zero, err
	}
	return d(reader)
}

// Encode writes value in format using the registered encoder. It returns an
// error naming the type and format when none is registered.
func (c *Codecs) Encode[T any](writer io.Writer, value T, format Format) error {
	e, err := c.encoder[T](format)
	if err != nil {
		return err
	}
	return e(writer, value)
}

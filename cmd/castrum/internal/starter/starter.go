// Package starter embeds the starter project template used by
// `castrum new`.
package starter

import "embed"

// FS holds the starter template files. They live in _template so the go
// tool ignores the Go sources inside; the all: prefix makes embed include
// the underscore directory anyway. go.mod and go.sum are deliberately not
// embedded: the CLI generates go.mod with the caller's module path and the
// released engine version, and go mod tidy produces go.sum.
//
// The template is a copy of templates/starter; sync_test.go fails if the
// two drift apart.
//
//go:embed all:_template
var FS embed.FS

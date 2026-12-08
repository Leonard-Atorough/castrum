// Command scheduling demonstrates dependencies within a schedule stage.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/Leonard-Atorough/castrum"
	"github.com/Leonard-Atorough/castrum/core"
)

func run(out io.Writer) error {
	g := castrum.New()
	stage := g.Schedule().Frame.Prepare
	var sampled, applied int
	stage.System("apply", func(*core.Context) error {
		applied = sampled * 2
		_, err := fmt.Fprintln(out, "apply:", applied)
		return err
	})
	stage.System("report", func(*core.Context) error {
		_, err := fmt.Fprintln(out, "report:", applied)
		return err
	}).After("audit")
	// Startup composes the whole stage, including dependencies declared later.
	stage.System("sample", func(*core.Context) error {
		sampled = 21
		_, err := fmt.Fprintln(out, "sample:", sampled)
		return err
	}).Before("apply")
	stage.System("audit", func(*core.Context) error {
		_, err := fmt.Fprintln(out, "audit:", applied)
		return err
	}).After("apply")
	if err := g.Startup(); err != nil {
		return err
	}
	return g.Advance(0)
}

func main() {
	if err := run(os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

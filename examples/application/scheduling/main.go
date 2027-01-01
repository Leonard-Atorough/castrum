// Command scheduling demonstrates dependencies within a schedule stage.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/Leonard-Atorough/castrum"
	"github.com/Leonard-Atorough/castrum/core"
)

func run(out io.Writer) {
	g := castrum.New()
	stage := g.Schedule().Frame.Prepare
	var sampled, applied int
	apply := stage.System(core.SystemFunc(func(*core.Context) {
		applied = sampled * 2
		fmt.Fprintln(out, "apply:", applied)
	}))
	audit := stage.System(core.SystemFunc(func(*core.Context) {
		fmt.Fprintln(out, "audit:", applied)
	})).After(apply)
	stage.System(core.SystemFunc(func(*core.Context) {
		fmt.Fprintln(out, "report:", applied)
	})).After(audit)
	stage.System(core.SystemFunc(func(*core.Context) {
		sampled = 21
		fmt.Fprintln(out, "sample:", sampled)
	})).Before(apply)
	if err := g.Startup(); err != nil {
		panic(err)
	}
	if err := g.Advance(0); err != nil {
		panic(err)
	}
}

func main() {
	run(os.Stdout)
}

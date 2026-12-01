# Input reference

> Work in progress.

## Bindings and input resources

Planned: list the supported binding types and distinguish named `input.Actions` from raw `input.Snapshot` device state.

## Action state by phase

Planned: distinguish held state and axis values from one-shot changes. Cover `Pressed` and `Released` for fixed ticks, and `JustPressed` and `JustReleased` for frame updates.

For exported signatures, run `go doc github.com/Leonard-Atorough/castrum/input` from your project. The [input bindings demo](https://github.com/Leonard-Atorough/castrum/tree/main/examples/input/bindings) uses both named actions and raw device state.

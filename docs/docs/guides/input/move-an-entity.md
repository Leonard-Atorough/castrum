# Move an entity with input actions

> Work in progress.

This how-to will show how to move an existing entity with WASD or the arrow keys without putting key names in the movement system. Start with a Castrum project that already draws an entity with a `core.Transform`.

## Bind keys to movement actions

Planned: use `castrum.WithBindings` to map both sets of keys to the same named actions.

## Read held actions in a fixed system

Planned: read `input.Actions` from the world, use `Held` for continuous movement, and update the entity's position using the fixed tick's `DeltaTime`.

## Check the controls

Planned: verify that either set of keys moves the entity and that releasing the key stops it.

The [input bindings demo](https://github.com/Leonard-Atorough/castrum/tree/main/examples/input/bindings) shows the same pattern for a tank. For one-shot actions and axis values, see the [input reference](./reference.md).

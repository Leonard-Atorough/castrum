# How to schedule systems

Use the schedule to choose when systems run and, when needed, express ordering
between systems in the same stage. This guide assumes you have a Castrum game
and know how to write a `func(*core.Context) error` system.

## Choose a stage

Register systems before starting the game:

```go
game.Schedule().Tick.Update.Add(movePlayer, moveEnemies)
game.Schedule().Frame.Present.Add(updateHUD)
```

These are existing system functions in your game. `Add` registers anonymous
systems in argument order; use it when the systems don't need names for
ordering or groups.

| Stage | When to use it |
| --- | --- |
| `Startup` | Set up once before the runner starts the game loop. |
| `Frame.Prepare` | Read frame input or prepare work for the coming ticks. |
| `Tick.Prepare` | Prepare fixed-tick state before simulation updates. |
| `Tick.Update` | Update gameplay, such as movement and animation. |
| `Tick.Resolve` | Resolve this tick's changes, such as detecting collisions. |
| `Tick.Complete` | React to results produced earlier in this tick. |
| `Frame.Present` | Update presentation after the ticks, such as HUD or audio. |

Each advance runs `Frame.Prepare`, zero or more ticks, then `Frame.Present`.
Each tick runs its four stages in the order shown. Frame stages still run when
no tick is due or the simulation is paused. Use tick stages for work that needs
the fixed simulation interval; frame stages receive capped frame elapsed time.

## Order systems within a stage

Use a named system when another system needs to run before or after it:

```go
present := game.Schedule().Frame.Present
present.System("hud", updateHUD).After("camera")
present.System("camera", updateCamera)
```

The camera runs before the HUD even though it was registered later. Keys are
local to a stage: `Before` and `After` cannot refer to a system in another
stage. They require ordering, not immediate adjacency.

To try a complete, headless example, run the
[scheduling example](../../../examples/application/scheduling/main.go) from
`examples/application/scheduling`:

```sh
go run .
```

It prints `sample`, `apply`, `audit`, and `report` in that order.

## Enable or disable a group

Give named systems the same group to switch them together, even across stages:

```go
game.Schedule().Tick.Update.System("move", movePlayer).InGroup("gameplay")
game.Schedule().Tick.Resolve.System("damage", applyDamage).InGroup("gameplay")
```

Once the schedule is composed, disable or enable the group with:

```go
game.Schedule().SetGroupEnabled("gameplay", false)
game.Schedule().SetGroupEnabled("gameplay", true)
```

Groups start enabled. The switch is checked before each system runs, so
disabling it can skip later systems in the current stage. Disabling a system
doesn't disable other systems that depend on its ordering.

## Understand the execution plan

`Startup` composes the schedule if it has no plan. Calling `Advance` without
`Startup` also composes it, but does not run startup systems. Composition
reports nil systems, duplicate keys, missing targets, and dependency cycles.
If you register more systems after composition, explicitly call
`game.Schedule().Compose()` and handle its error to include them. A successful
recomposition resets groups to enabled; a failed one leaves the old plan in
place.

The plan groups ready systems into *flights*. Within a flight, systems run
sequentially in their plan order; sharing a flight does not make them safe to
run concurrently. A system made ready by one flight runs in the next, so
registration order alone does not override dependencies. Use
`game.Schedule().Plan().Explain()` after composition to inspect the flights.

For the API contracts, see the [schedule package](../../../schedule/schedule.go)
and [stage registration methods](../../../schedule/stage.go).

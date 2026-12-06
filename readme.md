# BeeMaster<3 — BeeMasterV2

A role-based Hive Arena bot: gatherers expand, one waiting bee holds the next
hive spot, farmers harvest the regrowth around our hives, and at the end
cleaners and attackers finish the game.

## Running

    go run . <host> <gameid> <name>

With no arguments it reads `ARENA_HOST`, `ARENA_GAME_ID` and `ARENA_NAME`, as the ladder does.

## Strategy

The game has two phases (`plan.go`):

- **Expansion** (from the start): gatherers gather and explore; a waiting bee
  holds the best hive spot and builds as soon as we have 16 flowers; each new
  hive gets farmers.
- **Cleanup**: starts once no field outside the farms has spare flowers and
  no new field was found for 30 turns. The waiting bee is released, the home
  hive gets farmers, the last flowers are taken by cleaners, and every other
  bee attacks.

On top of that, after the last regrowth (turn 961 in a 1000-turn game) every
field is emptied, farms included (the *final sweep*).

### Roles (`roles.go`, `behaviour.go`)

| Role | What it does |
|---|---|
| Gatherer | Carries flowers to the nearest hive; gathers the nearest unclaimed field with spare flowers; explores when there is none. Fields that are (or will be) farmed are only taken down to 1 flower. |
| Waiter | Goes to the reserved hive spot and waits; builds the hive as soon as we have the flowers (before any bee is spawned that turn). |
| Runner | Heads to a better spot; when it arrives, it becomes the waiter and the old waiter is released. |
| Farmer | Stands on a live field next to one of our hives; gathers it down to 1 flower, then takes each regrown flower and deposits it right away. |
| Cleaner | Cleanup phase: one bee per remaining flower of each unfarmed field; after delivering, it becomes an attacker for good. |
| Attacker | Cleanup phase: one per enemy farmer (enemy bee on a field next to an enemy hive, else on any field); attacks it every turn, brings stolen flowers home; patrols near enemy hives when there is no target. |

### Hive spots (`plan.go`)

A spot is a hex not next to our hives, with at least 2 neighbouring live
fields that no hive (ours or the enemy's) touches yet. More such fields is
better; on a tie, an empty hex beats a field hex. Fields next to the reserved
spot are kept at 1 flower so the spot stays good. No spot after turn 800.

### Farms and the home hive

Every hive except the home one gets farmers on its live neighbouring fields
as soon as it is built. The home hive only gets farmers in the cleanup phase
(its fields are kept at 1 flower until then); if it has no non-field
neighbour, its field with the fewest flowers stays free as a delivery lane.

### Spawning

Bees are spawned up to: full fields + farm slots + 1 (the waiting bee), in
the expansion phase only.

## Iterating

- **Numbers**: `config.go` holds every tunable value.
- **A role's behaviour**: its function in `behaviour.go`.
- **Who gets which role**: `assignRoles` in `roles.go`.
- **New role**: add it to the `Role` list in `tracker.go`, give it a behaviour
  in `behaviours` and a place in `actOrder` (`behaviour.go`), and assign it in
  `roles.go`.
- **Logs**: a status line every 10 turns (phase, flowers, hives, bees per role,
  spot, and why the cleanup has not started), plus every event (spots, hive
  builds, phases).

## Files

| File | Contents |
|---|---|
| `main.go` | Entry point, the turn pipeline (`think`), logs |
| `agent.go` | Talking to the server |
| `config.go` | Tunable values |
| `world.go` | Memory between turns, and the per-turn view with its helpers |
| `path.go` | Path finding and distances |
| `tracker.go` | Roles, and following bees from turn to turn |
| `plan.go` | Phases, farm slots, flowers to keep, hive spots |
| `roles.go` | Role assignment |
| `behaviour.go` | What each role does, order sorting, spawning |

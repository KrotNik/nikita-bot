# Nikita<3 — Hive Arena bot

A simple gatherer bot for [Hive Arena](https://github.com/hivehelsinki/hive-arena).

- Bees carrying a flower return to the nearest own hive and deposit it.
- Empty bees forage the nearest known field with flowers (one bee per field), or explore when none is known.
- Hives spawn bees until there are as many bees as known flower fields that are still full (last seen with their maximum of flowers).

## Running

    go run . <host> <gameid> <name>

With no arguments it reads `ARENA_HOST`, `ARENA_GAME_ID` and `ARENA_NAME` from the environment, as the ladder does.

    docker build -t nikita-bot .

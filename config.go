package main

// Config holds every tunable number of the strategy in one place, so that an
// experiment only needs a change here.
type Config struct {
	// A hive spot needs at least this many neighbouring fields with flowers
	// (fields not already next to one of our hives or to an enemy hive)
	MinSpotFields int

	// No hive spot is chosen (and no hive built) after this turn
	LastHiveTurn uint

	// The cleanup phase starts only once no new field has been discovered for
	// this many turns (so that exploration has a chance to find more)
	CleanupQuietTurns uint

	// ... and until every reachable part of the map is explored, unless no new
	// field has been found for this many turns
	CleanupForceTurns uint

	// Flowers left on farmed and protected fields, so that they keep
	// regrowing (an emptied field never regrows)
	FarmKeep uint

	// Bees spawned on top of the target while a hive spot is reserved, for
	// the waiting bee
	WaiterBees int

	// Whether hives keep spawning bees during the cleanup phase
	SpawnInCleanup bool

	// How far from an enemy hive attackers patrol when they have no target
	PatrolDistance int

	// Print a status line every this many turns (0: never). Events (spots,
	// hives, phases) are always printed. The ladder keeps 256 kB of output.
	LogEvery uint
}

func DefaultConfig() Config {
	return Config{
		MinSpotFields:     2,
		LastHiveTurn:      800,
		CleanupQuietTurns: 30,
		CleanupForceTurns: 150,
		FarmKeep:          1,
		WaiterBees:        1,
		SpawnInCleanup:    false,
		PatrolDistance:    2,
		LogEvery:          10,
	}
}

var cfg = DefaultConfig()

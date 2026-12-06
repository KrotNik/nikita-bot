package main

// BeeMasterV2: gatherers expand, a waiting bee holds the next hive spot,
// farmers harvest the regrowth around our hives, then cleaners and attackers
// finish the game. See readme.md for the design, and config.go for the values.

import (
	"fmt"
	"os"

	"github.com/hivehelsinki/hive-arena/arena"
)

var (
	mem     = newMemory()
	tracker = &Tracker{}
	plan    = &Plan{}
)

func think(state *arena.GameState, player int) []arena.Order {
	mem.update(state, player)
	w := newWorld(state, player, mem)
	bees := tracker.match(w, plan.freeRole())

	slots := plan.farmSlots(w)
	plan.updatePhase(w, slots)
	slots = plan.farmSlots(w) // the phase decides which hives are farmed
	plan.updateSpot(w, slots, bees)
	if w.finalSweep() && !plan.swept {
		plan.swept = true
		logEvent(w, "final sweep: no more regrowth, taking every flower")
	}

	farmers := assignRoles(w, plan, bees, slots)
	t := &Turn{w: w, p: plan, slots: slots, farmers: farmers, claimed: map[Coords]bool{}, ob: &OrderBook{}}
	act(t, bees)
	born := spawn(t, bees)
	tracker.store(append(bees, born...))

	logTurn(w, plan, bees)
	return t.ob.list()
}

func logEvent(w *World, format string, args ...any) {
	fmt.Printf("turn %d: %s\n", w.turn, fmt.Sprintf(format, args...))
}

func logTurn(w *World, p *Plan, bees []*Bee) {
	if cfg.LogEvery == 0 || w.turn%cfg.LogEvery != 0 {
		return
	}
	var counts [numRoles]int
	for _, b := range bees {
		counts[b.Role]++
	}
	roles := ""
	for r, n := range counts {
		if n > 0 {
			roles += fmt.Sprintf(" %s=%d", Role(r), n)
		}
	}
	spot := "-"
	if p.hasSpot {
		spot = fmt.Sprintf("%v", p.spot)
	}
	fmt.Printf("turn %d [%v] flowers=%d hives=%d bees=%d%s spot=%s fullFields=%d\n",
		w.turn, p.phase, w.state.PlayerResources[w.player], len(w.ownHives), len(bees), roles, spot, w.fullFields())
	if p.cleanupBlocker != "" {
		fmt.Printf("  cleanup waits: %s\n", p.cleanupBlocker)
	}
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--replay" {
		debugReplay(os.Args[2:])
		return
	}

	// Arguments, or environment variables when run by the ladder (see docs/docker.md)
	var host, id, name string
	if len(os.Args) > 3 {
		host, id, name = os.Args[1], os.Args[2], os.Args[3]
	} else {
		host, id, name = os.Getenv("ARENA_HOST"), os.Getenv("ARENA_GAME_ID"), os.Getenv("ARENA_NAME")
	}

	if host == "" || id == "" || name == "" {
		fmt.Println("Usage: ./agent <host> <gameid> <name>")
		fmt.Println("or set the ARENA_HOST, ARENA_GAME_ID and ARENA_NAME environment variables")
		os.Exit(1)
	}

	Run(host, id, name, think)
}

package main

// Nikita<3: a simple gatherer.
//
// - Bees carrying a flower go back to the nearest own hive and deposit it.
// - Empty bees go to the nearest known field with flowers and forage it,
//   or explore the map when no such field is known.
// - Hives spawn bees until the number of bees equals the number of known
//   flower fields that are still full (last seen with their initial,
//   maximum content of flowers). A field leaves the count
//   as soon as it is seen with fewer flowers.

import (
	"fmt"
	"math/rand"
	"os"

	"github.com/hivehelsinki/hive-arena/arena"
)

var dirs = []arena.Direction{arena.E, arena.SE, arena.SW, arena.W, arena.NW, arena.NE}

// Memory kept between turns, as the view only covers what is near our units
var (
	knownTerrain   = map[arena.Coords]arena.Terrain{}
	knownResources = map[arena.Coords]uint{} // last seen content of each field
	fullFieldsSeen = map[arena.Coords]bool{} // known fields last seen with their maximum content
)

func remember(state *arena.GameState) {
	for coords, hex := range state.Hexes {
		knownTerrain[coords] = hex.Terrain
		if hex.Terrain == arena.FIELD {
			knownResources[coords] = hex.Resources
			if hex.Resources >= state.Rules.FieldFlowers {
				fullFieldsSeen[coords] = true
			} else {
				delete(fullFieldsSeen, coords)
			}
		}
	}
}

// isFree tells whether a bee could step into the cell this turn
func isFree(state *arena.GameState, c arena.Coords, reserved map[arena.Coords]bool) bool {
	if reserved[c] {
		return false
	}
	t, ok := knownTerrain[c]
	if !ok || !t.IsWalkable() {
		return false
	}
	if hex, ok := state.Hexes[c]; ok && hex.Entity != nil {
		return false
	}
	return true
}

// firstStep finds, with a breadth-first search over known walkable cells, the
// closest cell satisfying goal, and returns the direction of the first step
// towards it. Entities block the way (the start cell excepted).
func firstStep(state *arena.GameState, start arena.Coords, reserved map[arena.Coords]bool,
	goal func(arena.Coords) bool) (arena.Direction, arena.Coords, bool) {

	type node struct {
		first arena.Direction
	}
	visited := map[arena.Coords]node{start: {}}
	queue := []arena.Coords{start}

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]

		for _, d := range dirs {
			next := cur.Neighbour(d)
			if _, seen := visited[next]; seen {
				continue
			}
			t, ok := knownTerrain[next]
			if !ok || !t.IsWalkable() {
				continue
			}
			if hex, ok := state.Hexes[next]; ok && hex.Entity != nil {
				continue
			}
			if cur == start && reserved[next] {
				continue
			}

			first := visited[cur].first
			if cur == start {
				first = d
			}
			visited[next] = node{first}

			if goal(next) {
				return first, next, true
			}
			queue = append(queue, next)
		}
	}
	return "", arena.Coords{}, false
}

func adjacentToOwnHive(state *arena.GameState, c arena.Coords, player int) bool {
	for _, n := range c.Neighbours() {
		if hex, ok := state.Hexes[n]; ok && hex.Entity != nil &&
			hex.Entity.Type == arena.HIVE && hex.Entity.Player == player {
			return true
		}
	}
	return false
}

// bordersUnknown tells whether a known cell is next to an unexplored one
func bordersUnknown(c arena.Coords) bool {
	for _, n := range c.Neighbours() {
		if _, ok := knownTerrain[n]; !ok {
			return true
		}
	}
	return false
}

func think(state *arena.GameState, player int) []arena.Order {
	remember(state)

	var bees, hives []arena.Coords
	for coords, hex := range state.Hexes {
		if e := hex.Entity; e != nil && e.Player == player {
			switch e.Type {
			case arena.BEE:
				bees = append(bees, coords)
			case arena.HIVE:
				hives = append(hives, coords)
			}
		}
	}

	var deposits, others []arena.Order
	reserved := map[arena.Coords]bool{} // cells our bees move into this turn
	claimed := map[arena.Coords]int{}   // bees heading to each field

	move := func(bee arena.Coords, d arena.Direction) {
		reserved[bee.Neighbour(d)] = true
		others = append(others, arena.Order{Type: arena.MOVE, Coords: bee, Direction: d})
	}

	// Bees already foraging on a field claim it first
	for _, bee := range bees {
		if !state.Hexes[bee].Entity.HasFlower && knownResources[bee] > 0 {
			claimed[bee]++
		}
	}

	for _, bee := range bees {
		carrying := state.Hexes[bee].Entity.HasFlower

		if carrying {
			if adjacentToOwnHive(state, bee, player) {
				deposits = append(deposits, arena.Order{Type: arena.FORAGE, Coords: bee})
				continue
			}
			if d, _, ok := firstStep(state, bee, reserved, func(c arena.Coords) bool {
				return adjacentToOwnHive(state, c, player)
			}); ok {
				move(bee, d)
				continue
			}
		} else {
			if knownResources[bee] > 0 {
				others = append(others, arena.Order{Type: arena.FORAGE, Coords: bee})
				continue
			}
			if d, target, ok := firstStep(state, bee, reserved, func(c arena.Coords) bool {
				return knownResources[c] > 0 && claimed[c] == 0
			}); ok {
				claimed[target]++
				move(bee, d)
				continue
			}
			// No free field known: explore towards the unknown
			if d, _, ok := firstStep(state, bee, reserved, bordersUnknown); ok {
				move(bee, d)
				continue
			}
		}

		// Nothing better to do: wander
		for _, i := range rand.Perm(len(dirs)) {
			if isFree(state, bee.Neighbour(dirs[i]), reserved) {
				move(bee, dirs[i])
				break
			}
		}
	}

	// Spawn bees until there are as many as full fields found
	var spawns []arena.Order
	beeCount := len(bees)
	// Deposits are executed before the spawns
	flowers := state.PlayerResources[player] + uint(len(deposits))
	for _, hive := range hives {
		if beeCount >= len(fullFieldsSeen) || flowers < state.Rules.BeeCost {
			break
		}
		for _, i := range rand.Perm(len(dirs)) {
			if isFree(state, hive.Neighbour(dirs[i]), reserved) {
				reserved[hive.Neighbour(dirs[i])] = true
				spawns = append(spawns, arena.Order{Type: arena.SPAWN, Coords: hive, Direction: dirs[i]})
				beeCount++
				flowers -= state.Rules.BeeCost
				break
			}
		}
	}

	fmt.Printf("turn %d: bees %d, full fields now %d, flowers %d\n",
		state.Turn, len(bees), len(fullFieldsSeen), state.PlayerResources[player])

	orders := append(deposits, others...)
	return append(orders, spawns...)
}

func main() {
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

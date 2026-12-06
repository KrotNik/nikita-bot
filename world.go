package main

import (
	"cmp"
	"slices"

	"github.com/hivehelsinki/hive-arena/arena"
)

type Coords = arena.Coords

var dirs = []arena.Direction{arena.E, arena.SE, arena.SW, arena.W, arena.NW, arena.NE}

// Memory is what the bot remembers between turns, as each turn's view only
// covers what is near our units
type Memory struct {
	terrain      map[Coords]arena.Terrain
	resources    map[Coords]uint // last seen flowers of each field
	void         map[Coords]bool // cells in view that the server never sends: off the map
	enemyHives   map[Coords]bool // hives cannot be destroyed: remembered forever
	home         Coords          // the hive we start with
	hasHome      bool
	lastNewField uint // turn a field was last discovered
}

func newMemory() *Memory {
	return &Memory{
		terrain:    map[Coords]arena.Terrain{},
		resources:  map[Coords]uint{},
		void:       map[Coords]bool{},
		enemyHives: map[Coords]bool{},
	}
}

func (m *Memory) update(state *arena.GameState, player int) {
	// Cells within view of our units that are not in the view are off the map
	fov := state.Rules.FieldOfView
	for c, hex := range state.Hexes {
		if e := hex.Entity; e == nil || e.Player != player || e.Type == arena.WALL {
			continue
		}
		for row := c.Row - fov; row <= c.Row+fov; row++ {
			for col := c.Col - 2*fov; col <= c.Col+2*fov; col++ {
				x := Coords{Row: row, Col: col}
				if (row+col)%2 == (c.Row+c.Col)%2 && c.Distance(x) <= fov {
					if _, ok := state.Hexes[x]; !ok {
						m.void[x] = true
					}
				}
			}
		}
	}

	for c, hex := range state.Hexes {
		if _, known := m.terrain[c]; !known && hex.Terrain == arena.FIELD {
			m.lastNewField = state.Turn
		}
		m.terrain[c] = hex.Terrain
		if hex.Terrain == arena.FIELD {
			m.resources[c] = hex.Resources
		}
		if e := hex.Entity; e != nil && e.Type == arena.HIVE {
			if e.Player != player {
				m.enemyHives[c] = true
			} else if !m.hasHome {
				m.home, m.hasHome = c, true
			}
		}
	}
}

// World is the state of one turn, with the memory and helpers around it
type World struct {
	state     *arena.GameState
	rules     arena.Rules
	player    int
	turn      uint
	mem       *Memory
	ownHives  []Coords
	ownHive   map[Coords]bool
	enemyBees []Coords
	flowers   uint            // our flowers, updated as orders spend or deposit them
	reserved  map[Coords]bool // cells our units move or spawn into this turn
	hiveDist  map[Coords]int  // walking distance from our hives (bees ignored)
}

func newWorld(state *arena.GameState, player int, mem *Memory) *World {
	w := &World{
		state:    state,
		rules:    state.Rules,
		player:   player,
		turn:     state.Turn,
		mem:      mem,
		ownHive:  map[Coords]bool{},
		reserved: map[Coords]bool{},
		flowers:  state.PlayerResources[player],
	}
	for c, hex := range state.Hexes {
		e := hex.Entity
		if e == nil {
			continue
		}
		if e.Type == arena.HIVE && e.Player == player {
			w.ownHives = append(w.ownHives, c)
			w.ownHive[c] = true
		} else if e.Type == arena.BEE && e.Player != player {
			w.enemyBees = append(w.enemyBees, c)
		}
	}
	sortCoords(w.ownHives)
	sortCoords(w.enemyBees)
	w.hiveDist = distances(w, w.ownHives)
	return w
}

func compareCoords(a, b Coords) int {
	return cmp.Or(cmp.Compare(a.Row, b.Row), cmp.Compare(a.Col, b.Col))
}

func sortCoords(cs []Coords) { slices.SortFunc(cs, compareCoords) }

func sortedKeys[V any](m map[Coords]V) []Coords {
	keys := make([]Coords, 0, len(m))
	for c := range m {
		keys = append(keys, c)
	}
	sortCoords(keys)
	return keys
}

func (w *World) entityAt(c Coords) *arena.Entity {
	if hex, ok := w.state.Hexes[c]; ok {
		return hex.Entity
	}
	return nil
}

// walkable: known terrain that units can stand on
func (w *World) walkable(c Coords) bool {
	t, ok := w.mem.terrain[c]
	return ok && t.IsWalkable()
}

// passable: walkable and not blocked by a building (bees move, so they are ignored)
func (w *World) passable(c Coords) bool {
	if !w.walkable(c) || w.mem.enemyHives[c] {
		return false
	}
	e := w.entityAt(c)
	return e == nil || e.Type == arena.BEE
}

// free: a unit could step or spawn into it this turn
func (w *World) free(c Coords) bool {
	return w.walkable(c) && !w.mem.enemyHives[c] && w.entityAt(c) == nil && !w.reserved[c]
}

func (w *World) isField(c Coords) bool   { return w.mem.terrain[c] == arena.FIELD }
func (w *World) flowersAt(c Coords) uint { return w.mem.resources[c] }
func (w *World) liveField(c Coords) bool { return w.isField(c) && w.flowersAt(c) > 0 }

func (w *World) reachable(c Coords) bool {
	_, ok := w.hiveDist[c]
	return ok
}

func (w *World) adjacentToOwnHive(c Coords) bool {
	for _, n := range c.Neighbours() {
		if w.ownHive[n] {
			return true
		}
	}
	return false
}

func (w *World) adjacentToEnemyHive(c Coords) bool {
	for _, n := range c.Neighbours() {
		if w.mem.enemyHives[n] {
			return true
		}
	}
	return false
}

func (w *World) nearEnemyHive(c Coords, dist int) bool {
	for h := range w.mem.enemyHives {
		if c.Distance(h) <= dist {
			return true
		}
	}
	return false
}

func (w *World) bordersUnknown(c Coords) bool {
	for _, n := range c.Neighbours() {
		if _, ok := w.mem.terrain[n]; !ok && !w.mem.void[n] {
			return true
		}
	}
	return false
}

// finalSweep: no field regrows any more before the end, so every flower can be taken
func (w *World) finalSweep() bool {
	interval, maxTurns := w.rules.RegrowInterval, w.rules.MaxTurns
	if interval == 0 || maxTurns == 0 {
		return false
	}
	lastRegrow := (maxTurns - 1) / interval * interval
	return w.turn > lastRegrow
}

// fullFields counts the known fields last seen with their maximum of flowers
func (w *World) fullFields() int {
	n := 0
	for c, t := range w.mem.terrain {
		if t == arena.FIELD && w.flowersAt(c) >= w.rules.FieldFlowers {
			n++
		}
	}
	return n
}

// explored: no walkable cell we can reach borders an unknown one
func (w *World) explored() bool {
	for c := range w.hiveDist {
		if w.bordersUnknown(c) {
			return false
		}
	}
	return true
}

func dirTo(from, to Coords) (arena.Direction, bool) {
	for _, d := range dirs {
		if from.Neighbour(d) == to {
			return d, true
		}
	}
	return "", false
}

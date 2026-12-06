package main

import "github.com/hivehelsinki/hive-arena/arena"

// stepToward finds, with a breadth-first search over cells free of any
// entity, the closest cell (other than start) satisfying goal. It returns the
// direction of the first step and the cell found.
func stepToward(w *World, start Coords, goal func(Coords) bool) (arena.Direction, Coords, bool) {
	return search(w, start, goal, false)
}

// stepThroughBees is stepToward when bees in the way are expected to move:
// only the first step must be free
func stepThroughBees(w *World, start Coords, goal func(Coords) bool) (arena.Direction, Coords, bool) {
	return search(w, start, goal, true)
}

func search(w *World, start Coords, goal func(Coords) bool, throughBees bool) (arena.Direction, Coords, bool) {
	first := map[Coords]arena.Direction{start: ""}
	queue := []Coords{start}

	for i := 0; i < len(queue); i++ {
		cur := queue[i]
		for _, d := range dirs {
			next := cur.Neighbour(d)
			if _, seen := first[next]; seen {
				continue
			}
			if !w.walkable(next) || w.mem.enemyHives[next] {
				continue
			}
			if e := w.entityAt(next); e != nil && (cur == start || !throughBees || e.Type != arena.BEE) {
				continue
			}
			if cur == start && w.reserved[next] {
				continue
			}
			f := first[cur]
			if cur == start {
				f = d
			}
			first[next] = f
			if goal(next) {
				return f, next, true
			}
			queue = append(queue, next)
		}
	}
	return "", Coords{}, false
}

// distances is a multi-source breadth-first search through passable cells
// (bees do not block): the walking distance of each cell to the sources
func distances(w *World, sources []Coords) map[Coords]int {
	dist := map[Coords]int{}
	queue := []Coords{}
	for _, s := range sources {
		dist[s] = 0
		queue = append(queue, s)
	}
	for i := 0; i < len(queue); i++ {
		cur := queue[i]
		for _, n := range cur.Neighbours() {
			if _, seen := dist[n]; seen || !w.passable(n) {
				continue
			}
			dist[n] = dist[cur] + 1
			queue = append(queue, n)
		}
	}
	return dist
}

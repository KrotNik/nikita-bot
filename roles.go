package main

import "github.com/hivehelsinki/hive-arena/arena"

// assignRoles checks that every bee's role still makes sense, then fills the
// open positions with the closest free bees, in priority order: farmers,
// waiting bee, runner, cleaners, then attack targets. It returns the farmer
// of each farm slot.
func assignRoles(w *World, p *Plan, bees []*Bee, slots map[Coords]bool) map[Coords]*Bee {
	free := p.freeRole()
	release := func(b *Bee) { b.Role, b.HasTarget = free, false }

	// A farmer standing on a farm field farms that one, so that farmers never
	// wait for each other's fields
	farmers := map[Coords]*Bee{}
	for _, b := range bees {
		if b.Role == Farmer && slots[b.Pos] {
			b.Target = b.Pos
			farmers[b.Pos] = b
		}
	}

	var waiter, runner *Bee
	for _, b := range bees {
		switch b.Role {
		case Farmer:
			if farmers[b.Target] == b {
				continue
			}
			if !slots[b.Target] || farmers[b.Target] != nil {
				release(b)
			} else {
				farmers[b.Target] = b
			}
		case Waiter:
			if !p.hasSpot || b.Target != p.spot || waiter != nil {
				release(b)
			} else {
				waiter = b
			}
		case Runner:
			if !p.hasPending || b.Target != p.pending || runner != nil {
				release(b)
			} else {
				runner = b
			}
		case Cleaner:
			if p.phase != Cleanup || (!b.HasFlower && w.flowersAt(b.Target) == 0) {
				release(b)
			}
		default:
			release(b) // gatherers and attackers are re-targeted every turn
		}
	}
	isFree := func(b *Bee) bool { return b.Role == free }

	for _, s := range sortedKeys(slots) {
		if farmers[s] == nil {
			if b := nearest(bees, distances(w, []Coords{s}), isFree, false); b != nil {
				b.Role, b.Target, b.HasTarget = Farmer, s, true
				farmers[s] = b
			}
		}
	}
	if p.hasSpot && waiter == nil {
		if b := nearest(bees, distances(w, []Coords{p.spot}), isFree, true); b != nil {
			b.Role, b.Target, b.HasTarget = Waiter, p.spot, true
		}
	}
	if p.hasPending && runner == nil {
		if b := nearest(bees, distances(w, []Coords{p.pending}), isFree, true); b != nil {
			b.Role, b.Target, b.HasTarget = Runner, p.pending, true
		}
	}

	if p.phase == Cleanup {
		assignCleaners(w, p, bees, slots)
		assignAttackTargets(w, bees)
	}
	return farmers
}

// nearest returns the bee closest to the sources of d among those accepted,
// avoiding bees that carry a flower if asked
func nearest(bees []*Bee, d map[Coords]int, accept func(*Bee) bool, avoidCarrying bool) *Bee {
	var best *Bee
	bestDist := 0
	for _, b := range bees {
		dist, ok := d[b.Pos]
		if !ok || !accept(b) {
			continue
		}
		if avoidCarrying && b.HasFlower {
			dist += 1000
		}
		if best == nil || dist < bestDist {
			best, bestDist = b, dist
		}
	}
	return best
}

// cleanFields: the fields outside the farms that still have flowers
func cleanFields(w *World, p *Plan, slots map[Coords]bool) []Coords {
	var fields []Coords
	for _, c := range sortedKeys(w.mem.terrain) {
		if w.mem.terrain[c] == arena.FIELD && !slots[c] && w.reachable(c) && !w.adjacentToEnemyHive(c) &&
			w.flowersAt(c) > p.keep(w, c, slots) {
			fields = append(fields, c)
		}
	}
	return fields
}

// assignCleaners sends one free bee per remaining flower of each field
func assignCleaners(w *World, p *Plan, bees []*Bee, slots map[Coords]bool) {
	incoming := map[Coords]int{}
	for _, b := range bees {
		if b.Role == Cleaner && !b.HasFlower {
			incoming[b.Target]++
		}
	}
	canClean := func(b *Bee) bool { return b.Role == Attacker && !b.Veteran && !b.HasFlower }
	for _, f := range cleanFields(w, p, slots) {
		need := int(w.flowersAt(f)-p.keep(w, f, slots)) - incoming[f]
		if need <= 0 {
			continue
		}
		d := distances(w, []Coords{f})
		for ; need > 0; need-- {
			b := nearest(bees, d, canClean, false)
			if b == nil {
				break
			}
			b.Role, b.Target, b.HasTarget = Cleaner, f, true
		}
	}
}

// enemyFarmers: enemy bees standing on a field next to an enemy hive, or if
// none is visible, enemy bees standing on any field
func enemyFarmers(w *World) []Coords {
	var farmers, onFields []Coords
	for _, c := range w.enemyBees {
		if !w.isField(c) {
			continue
		}
		onFields = append(onFields, c)
		if w.adjacentToEnemyHive(c) {
			farmers = append(farmers, c)
		}
	}
	if len(farmers) > 0 {
		return farmers
	}
	return onFields
}

// assignAttackTargets gives each enemy farmer its own attacker, the closest
func assignAttackTargets(w *World, bees []*Bee) {
	available := func(b *Bee) bool { return b.Role == Attacker && !b.HasFlower && !b.HasTarget }
	for _, t := range enemyFarmers(w) {
		if b := nearest(bees, distances(w, []Coords{t}), available, false); b != nil {
			b.Target, b.HasTarget = t, true
		}
	}
}

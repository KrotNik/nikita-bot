package main

import (
	"fmt"

	"github.com/hivehelsinki/hive-arena/arena"
)

type Phase int

const (
	Expansion Phase = iota // gather, reserve hive spots, build hives, farm new hives
	Cleanup                // no spare flowers left: farm every hive, clean the rest, attack
)

func (p Phase) String() string { return [...]string{"expansion", "cleanup"}[p] }

// Plan is the strategic state kept between turns: the phase, and the
// reserved hive spot (with possibly a better one being secured)
type Plan struct {
	phase      Phase
	spot       Coords // held by the waiting bee
	hasSpot    bool
	spotScore  spotScore
	pending    Coords // a better spot a runner is heading to
	hasPending bool
	pendScore  spotScore
	swept      bool // the final sweep was announced

	// Why the cleanup phase has not started yet (for the logs)
	cleanupBlocker string
}

func (p *Plan) freeRole() Role {
	if p.phase == Cleanup {
		return Attacker
	}
	return Gatherer
}

// farmSlots lists the fields that farmers should stand on: the live fields
// next to our hives. The home hive only gets farmers in the cleanup phase,
// and keeps a free lane next to it for the other bees' deliveries.
func (p *Plan) farmSlots(w *World) map[Coords]bool {
	slots := map[Coords]bool{}
	for _, h := range w.ownHives {
		isHome := w.mem.hasHome && h == w.mem.home
		if isHome && p.phase == Expansion {
			continue
		}
		var fields []Coords
		hasLane := false
		for _, n := range h.Neighbours() {
			if w.liveField(n) {
				fields = append(fields, n)
			} else if w.passable(n) {
				hasLane = true
			}
		}
		if isHome && !hasLane && len(fields) > 0 {
			// Keep the field with the fewest flowers free as the lane
			lane := 0
			for i, f := range fields {
				if w.flowersAt(f) < w.flowersAt(fields[lane]) {
					lane = i
				}
			}
			fields = append(fields[:lane], fields[lane+1:]...)
		}
		for _, f := range fields {
			slots[f] = true
		}
	}
	return slots
}

// keep is how many flowers must be left on a field
func (p *Plan) keep(w *World, f Coords, slots map[Coords]bool) uint {
	if w.finalSweep() {
		return 0
	}
	if slots[f] {
		return cfg.FarmKeep
	}
	if p.phase == Expansion && (w.adjacentToOwnHive(f) || p.nearSpot(f)) {
		return cfg.FarmKeep // will be farmed later: never empty it
	}
	return 0
}

func (p *Plan) nearSpot(f Coords) bool {
	return (p.hasSpot && f.Distance(p.spot) == 1) || (p.hasPending && f.Distance(p.pending) == 1)
}

// updatePhase starts the cleanup phase once no field outside the farms has
// spare flowers, and no new field has been found for a while. Fields next to
// enemy hives and unreachable ones are ignored, as are the reserved spots.
func (p *Plan) updatePhase(w *World, slots map[Coords]bool) {
	if p.phase == Cleanup {
		return
	}
	quiet := w.turn - w.mem.lastNewField
	if quiet < cfg.CleanupQuietTurns {
		p.cleanupBlocker = fmt.Sprintf("new field found on turn %d", w.mem.lastNewField)
		return
	}
	if quiet < cfg.CleanupForceTurns && !w.explored() {
		p.cleanupBlocker = "map not fully explored"
		return
	}
	for c, t := range w.mem.terrain {
		if t != arena.FIELD || slots[c] || w.adjacentToEnemyHive(c) || !w.reachable(c) {
			continue
		}
		if (p.hasSpot && c == p.spot) || (p.hasPending && c == p.pending) {
			continue
		}
		if w.flowersAt(c) > p.keep(w, c, slots) {
			p.cleanupBlocker = fmt.Sprintf("field %v has %d flowers (keep %d), occupied: %v",
				c, w.flowersAt(c), p.keep(w, c, slots), w.entityAt(c) != nil)
			return
		}
	}
	p.cleanupBlocker = ""
	p.phase = Cleanup
	p.hasSpot, p.hasPending = false, false
	logEvent(w, "cleanup phase starts")
}

type spotScore struct {
	fields int  // neighbouring live fields that no hive uses yet
	empty  bool // not a live field itself (building there destroys nothing)
	dist   int  // walking distance from our hives
}

// better: more fields, or as many and an empty hex rather than a field
func (a spotScore) better(b spotScore) bool {
	if a.fields != b.fields {
		return a.fields > b.fields
	}
	return a.empty && !b.empty
}

func (s spotScore) String() string {
	kind := "field"
	if s.empty {
		kind = "empty"
	}
	return fmt.Sprintf("%d fields, %s hex, %d away", s.fields, kind, s.dist)
}

// score evaluates a cell as a hive spot
func (p *Plan) score(w *World, c Coords, slots map[Coords]bool) (spotScore, bool) {
	if !w.walkable(c) || w.ownHive[c] || w.mem.enemyHives[c] || slots[c] || w.adjacentToOwnHive(c) {
		return spotScore{}, false
	}
	if e := w.entityAt(c); e != nil && !(e.Type == arena.BEE && e.Player == w.player) {
		return spotScore{}, false // occupied
	}
	dist, ok := w.hiveDist[c]
	if !ok {
		return spotScore{}, false
	}
	n := 0
	for _, f := range c.Neighbours() {
		if w.liveField(f) && !w.adjacentToOwnHive(f) && !w.adjacentToEnemyHive(f) {
			n++
		}
	}
	if n < cfg.MinSpotFields {
		return spotScore{}, false
	}
	return spotScore{fields: n, empty: !w.liveField(c), dist: dist}, true
}

func (p *Plan) bestSpot(w *World, slots map[Coords]bool) (Coords, spotScore, bool) {
	var best Coords
	var bestScore spotScore
	found := false
	for _, c := range sortedKeys(w.mem.terrain) {
		s, ok := p.score(w, c, slots)
		if !ok {
			continue
		}
		if !found || s.better(bestScore) || (!bestScore.better(s) && s.dist < bestScore.dist) {
			best, bestScore, found = c, s, true
		}
	}
	return best, bestScore, found
}

// updateSpot keeps the reserved hive spot up to date: it drops spots that
// became invalid, looks for a better one, and swaps when a runner secures it
func (p *Plan) updateSpot(w *World, slots map[Coords]bool, bees []*Bee) {
	if p.phase == Cleanup || w.turn > cfg.LastHiveTurn {
		if p.hasSpot || p.hasPending {
			logEvent(w, "no more hive spots")
		}
		p.hasSpot, p.hasPending = false, false
		return
	}

	if p.hasSpot {
		if s, ok := p.score(w, p.spot, slots); ok {
			p.spotScore = s
		} else {
			logEvent(w, "spot %v dropped", p.spot)
			p.hasSpot = false
		}
	}
	if p.hasPending {
		if s, ok := p.score(w, p.pending, slots); ok && (!p.hasSpot || s.better(p.spotScore)) {
			p.pendScore = s
		} else {
			p.hasPending = false
		}
	}

	// The runner secured the better spot (or the old spot is gone): swap
	for _, b := range bees {
		if p.hasPending && b.Role == Runner && b.Target == p.pending && (b.Pos == p.pending || !p.hasSpot) {
			p.spot, p.spotScore, p.hasSpot, p.hasPending = p.pending, p.pendScore, true, false
			b.Role = Waiter
			logEvent(w, "spot %v secured (%v)", p.spot, p.spotScore)
		}
	}
	if !p.hasSpot && p.hasPending {
		p.spot, p.spotScore, p.hasSpot, p.hasPending = p.pending, p.pendScore, true, false
	}

	best, s, ok := p.bestSpot(w, slots)
	if !ok {
		return
	}
	switch {
	case !p.hasSpot:
		p.spot, p.spotScore, p.hasSpot = best, s, true
		logEvent(w, "spot %v chosen (%v)", best, s)
	case best != p.spot && s.better(p.spotScore) && (!p.hasPending || (best != p.pending && s.better(p.pendScore))):
		p.pending, p.pendScore, p.hasPending = best, s, true
		logEvent(w, "better spot %v found (%v)", best, s)
	}
}

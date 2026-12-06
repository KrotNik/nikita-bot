package main

import (
	"fmt"
	"math/rand"

	"github.com/hivehelsinki/hive-arena/arena"
)

// OrderBook collects the orders of a turn by kind, and sends them in an
// order that matters: attacks first (to stun before the enemy acts), then
// deposits (their flowers pay for the rest), hive builds, forages, moves, and
// spawns last (so that they never take the flowers of a hive build).
type OrderBook struct {
	attacks, deposits, builds, picks, moves, spawns []arena.Order
}

func (o *OrderBook) list() []arena.Order {
	var all []arena.Order
	for _, part := range [][]arena.Order{o.attacks, o.deposits, o.builds, o.picks, o.moves, o.spawns} {
		all = append(all, part...)
	}
	return all
}

// Turn is what the behaviours need to decide a bee's order
type Turn struct {
	w       *World
	p       *Plan
	slots   map[Coords]bool
	farmers map[Coords]*Bee
	claimed map[Coords]bool // fields a gatherer already goes to
	ob      *OrderBook
}

// behaviours of each role, in the order they act: roles that need a cell the
// most go first
var actOrder = []Role{Attacker, Farmer, Cleaner, Waiter, Runner, Gatherer}

var behaviours = map[Role]func(*Turn, *Bee){
	Gatherer: (*Turn).gatherer,
	Waiter:   (*Turn).waiter,
	Runner:   (*Turn).runner,
	Farmer:   (*Turn).farmer,
	Cleaner:  (*Turn).cleaner,
	Attacker: (*Turn).attacker,
}

func act(t *Turn, bees []*Bee) {
	for _, b := range bees {
		b.next, b.acted, b.note = b.Pos, false, ""
		if b.Role == Gatherer && !b.HasFlower && t.w.liveField(b.Pos) {
			t.claimed[b.Pos] = true
		}
	}

	// Deposits first: any bee carrying a flower next to one of our hives
	for _, b := range bees {
		if b.HasFlower && t.w.adjacentToOwnHive(b.Pos) {
			t.ob.deposits = append(t.ob.deposits, arena.Order{Type: arena.FORAGE, Coords: b.Pos})
			b.acted = true
			t.w.flowers++
			if b.Role == Cleaner {
				b.Role, b.Veteran, b.HasTarget = Attacker, true, false
			}
		}
	}

	// Then the hive build, before anything else spends flowers
	for _, b := range bees {
		if b.Role == Waiter && !b.acted && b.Pos == t.p.spot && t.w.flowers >= t.w.rules.HiveCost {
			t.ob.builds = append(t.ob.builds, arena.Order{Type: arena.BUILD_HIVE, Coords: b.Pos})
			t.w.flowers -= t.w.rules.HiveCost
			b.acted = true
			logEvent(t.w, "building a hive at %v (%v)", b.Pos, t.p.spotScore)
		}
	}

	for _, role := range actOrder {
		for _, b := range bees {
			if b.Role == role && !b.acted {
				behaviours[role](t, b)
			}
		}
	}
}

// Basic actions

func (t *Turn) stay(b *Bee) { b.acted = true; b.note += " stay" }

func (t *Turn) pick(b *Bee) {
	t.ob.picks = append(t.ob.picks, arena.Order{Type: arena.FORAGE, Coords: b.Pos})
	b.acted = true
	b.note += " pick"
}

func (t *Turn) move(b *Bee, d arena.Direction) {
	to := b.Pos.Neighbour(d)
	t.w.reserved[to] = true
	b.next = to
	t.ob.moves = append(t.ob.moves, arena.Order{Type: arena.MOVE, Coords: b.Pos, Direction: d})
	b.acted = true
}

// goTo takes one step toward the closest cell satisfying goal
func (t *Turn) goTo(b *Bee, goal func(Coords) bool) (Coords, bool) {
	d, target, ok := stepToward(t.w, b.Pos, goal)
	if !ok {
		d, target, ok = stepThroughBees(t.w, b.Pos, goal)
	}
	if ok {
		t.move(b, d)
		b.note += fmt.Sprintf(" move %s toward %v", d, target)
	}
	return target, ok
}

func (t *Turn) goToCell(b *Bee, c Coords) bool {
	_, ok := t.goTo(b, func(x Coords) bool { return x == c })
	return ok
}

func (t *Turn) wander(b *Bee) {
	b.note += " wander"
	for _, i := range rand.Perm(len(dirs)) {
		if t.w.free(b.Pos.Neighbour(dirs[i])) {
			t.move(b, dirs[i])
			return
		}
	}
	t.stay(b)
}

func (t *Turn) deliver(b *Bee) {
	if _, ok := t.goTo(b, t.w.adjacentToOwnHive); !ok {
		t.wander(b)
	}
}

func (t *Turn) explore(b *Bee) bool {
	b.note += " explore"
	_, ok := t.goTo(b, t.w.bordersUnknown)
	return ok
}

// canPick: the bee may take a flower from the field it stands on
func (t *Turn) canPick(b *Bee) bool {
	f := b.Pos
	if b.HasFlower || !t.w.isField(f) || t.w.flowersAt(f) <= t.p.keep(t.w, f, t.slots) {
		return false
	}
	farmer := t.farmers[f]
	return farmer == nil || farmer == b
}

// Roles

// gatherer: bring flowers home, pick the closest free field with spare
// flowers, or explore
func (t *Turn) gatherer(b *Bee) {
	if b.HasFlower {
		t.deliver(b)
		return
	}
	if t.canPick(b) {
		t.pick(b)
		return
	}
	target, ok := t.goTo(b, func(f Coords) bool {
		return t.w.isField(f) && !t.claimed[f] && t.farmers[f] == nil && t.w.entityAt(f) == nil &&
			t.w.flowersAt(f) > t.p.keep(t.w, f, t.slots)
	})
	if ok {
		t.claimed[target] = true
		return
	}
	if !t.explore(b) {
		t.wander(b)
	}
}

// waiter: go to the hive spot and wait there (the build is ordered in act)
func (t *Turn) waiter(b *Bee) {
	if b.Pos == b.Target || !t.goToCell(b, b.Target) {
		t.stay(b)
	}
}

// runner: go to the better spot (the plan swaps it with the waiter on arrival)
func (t *Turn) runner(b *Bee) {
	if b.Pos == b.Target || !t.goToCell(b, b.Target) {
		t.stay(b)
	}
}

// farmer: stand on the farm field, harvest it down to what must be kept,
// then wait for regrowth (deposits are ordered in act, the field touches the hive)
func (t *Turn) farmer(b *Bee) {
	if b.Pos == b.Target {
		if t.canPick(b) {
			t.pick(b)
		} else {
			t.stay(b)
		}
		return
	}
	if !t.goToCell(b, b.Target) {
		if b.HasFlower {
			t.deliver(b)
		} else {
			t.stay(b)
		}
	}
}

// cleaner: take one flower from its field and bring it home (then it becomes
// an attacker, in act)
func (t *Turn) cleaner(b *Bee) {
	if b.HasFlower {
		t.deliver(b)
		return
	}
	if b.Pos == b.Target {
		if t.canPick(b) {
			t.pick(b)
		} else {
			t.stay(b)
		}
		return
	}
	if !t.goToCell(b, b.Target) {
		t.wander(b)
	}
}

// attacker: bring stolen flowers home, attack its target, or patrol around
// enemy hives looking for farmers
func (t *Turn) attacker(b *Bee) {
	if b.HasFlower {
		t.deliver(b)
		return
	}
	if b.HasTarget {
		if d, ok := dirTo(b.Pos, b.Target); ok {
			t.ob.attacks = append(t.ob.attacks, arena.Order{Type: arena.ATTACK, Coords: b.Pos, Direction: d})
			b.acted = true
			return
		}
		if _, ok := t.goTo(b, func(c Coords) bool { return c.Distance(b.Target) == 1 }); ok {
			return
		}
	}
	if len(t.w.mem.enemyHives) > 0 {
		if _, ok := t.goTo(b, func(c Coords) bool { return t.w.nearEnemyHive(c, cfg.PatrolDistance) }); ok {
			return
		}
	}
	if !t.explore(b) {
		t.wander(b)
	}
}

// spawn creates bees up to the target: one gatherer per full field, plus one
// farmer per farm slot, plus the waiting bee
func spawn(t *Turn, bees []*Bee) []*Bee {
	w, p := t.w, t.p
	if p.phase == Cleanup && !cfg.SpawnInCleanup {
		return nil
	}
	target := w.fullFields() + len(t.slots)
	if p.hasSpot || p.hasPending {
		target += cfg.WaiterBees
	}

	count := len(bees)
	var born []*Bee
	for _, h := range w.ownHives {
		if count >= target || w.flowers < w.rules.BeeCost {
			break
		}
		if d, ok := spawnDirection(w, h); ok {
			to := h.Neighbour(d)
			t.ob.spawns = append(t.ob.spawns, arena.Order{Type: arena.SPAWN, Coords: h, Direction: d})
			w.reserved[to] = true
			w.flowers -= w.rules.BeeCost
			count++
			born = append(born, &Bee{Pos: to, next: to, Role: p.freeRole()})
		}
	}
	return born
}

// spawnDirection prefers a cell that is not a field, to leave fields to farmers
func spawnDirection(w *World, h Coords) (arena.Direction, bool) {
	for _, fieldOK := range []bool{false, true} {
		for _, d := range dirs {
			c := h.Neighbour(d)
			if w.free(c) && (fieldOK || !w.isField(c)) {
				return d, true
			}
		}
	}
	return "", false
}

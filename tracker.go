package main

import "github.com/hivehelsinki/hive-arena/arena"

type Role int

const (
	Gatherer Role = iota // explores and gathers (expansion phase)
	Waiter               // holds the next hive spot, builds when affordable
	Runner               // heads to a better hive spot, replaces the waiter on arrival
	Farmer               // stands on a field next to a hive and harvests its regrowth
	Cleaner              // takes the last flowers of an unfarmed field (cleanup phase)
	Attacker             // stuns enemy farmers and steals their flowers (cleanup phase)
	numRoles
)

var roleNames = [numRoles]string{"gatherer", "waiter", "runner", "farmer", "cleaner", "attacker"}

func (r Role) String() string { return roleNames[r] }

type Bee struct {
	Pos       Coords
	HasFlower bool
	Role      Role
	Target    Coords // the spot, field or enemy bee the role is about
	HasTarget bool
	Veteran   bool // a cleaner that delivered its flower: stays an attacker

	// This turn only
	acted bool
	next  Coords // where the bee should be next turn
	note  string // what it decided and why (for debugging)
}

// Tracker follows our bees from turn to turn (the server gives them no
// identity), so that they keep their roles. Each bee is expected where its
// order sends it; as our moves only target empty cells, this is unambiguous.
type Tracker struct {
	prev []*Bee
}

func (t *Tracker) match(w *World, defaultRole Role) []*Bee {
	byNext := map[Coords]*Bee{}
	byPos := map[Coords]*Bee{}
	for _, b := range t.prev {
		byNext[b.next] = b
		if b.next != b.Pos {
			byPos[b.Pos] = b // where it stays if its move fails
		}
	}

	var bees []*Bee
	for _, c := range sortedKeys(w.state.Hexes) {
		e := w.state.Hexes[c].Entity
		if e == nil || e.Type != arena.BEE || e.Player != w.player {
			continue
		}
		bee := &Bee{Pos: c, HasFlower: e.HasFlower, Role: defaultRole}
		old, ok := byNext[c]
		if !ok {
			old, ok = byPos[c]
		}
		if ok {
			delete(byNext, old.next)
			delete(byPos, old.Pos)
			bee.Role, bee.Target, bee.HasTarget, bee.Veteran = old.Role, old.Target, old.HasTarget, old.Veteran
		}
		bees = append(bees, bee)
	}
	return bees
}

func (t *Tracker) store(bees []*Bee) { t.prev = bees }

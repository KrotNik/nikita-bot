package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"

	"github.com/hivehelsinki/hive-arena/arena"
)

// debugReplay runs the bot on a saved game report, as one of its players,
// and prints what every bee decided on the turns asked for:
//
//	go run . --replay <report.json> <player name> <from turn> <to turn>
//
// The bot sees each turn as it would have in the game (its player's view),
// so its memory builds up the same way. Its orders are not applied: the
// states are the ones of the real game.
func debugReplay(args []string) {
	if len(args) < 4 {
		fmt.Println("Usage: --replay <report.json> <player name> <from turn> <to turn>")
		os.Exit(1)
	}
	data, err := os.ReadFile(args[0])
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	var game arena.PersistedGame
	if err := json.Unmarshal(data, &game); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	player := -1
	for i, name := range game.Players {
		if name == args[1] {
			player = i
		}
	}
	from, _ := strconv.Atoi(args[2])
	to, _ := strconv.Atoi(args[3])
	if player < 0 {
		fmt.Println("No player named", args[1], "in", game.Players)
		os.Exit(1)
	}

	cfg.LogEvery = 0
	for turn, t := range game.History {
		if turn > to {
			break
		}
		view := t.State.PlayerView(player)
		think(view, player)
		if turn >= from {
			fmt.Printf("== turn %d [%v] flowers=%d spot=%v/%v pending=%v/%v\n", turn, plan.phase,
				view.PlayerResources[player], plan.spot, plan.hasSpot, plan.pending, plan.hasPending)
			for _, b := range tracker.prev {
				flower := ""
				if b.HasFlower {
					flower = "*"
				}
				fmt.Printf("  %v%s %s target=%v:%v%s\n", b.Pos, flower, b.Role, b.Target, b.HasTarget, b.note)
			}
		}
	}
}

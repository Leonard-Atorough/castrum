// Command game runs the Castrum starter game.
package main

import (
	"example.com/mygame/internal/game"
	"github.com/Leonard-Atorough/castrum/ebitrun"
)

func main() {
	ebitrun.New().Run(game.New())
}

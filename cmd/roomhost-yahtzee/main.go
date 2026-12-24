package main

import (
	"github.com/nciyuan9264/game-platform/internal/plugins/yahtzee"
	"github.com/nciyuan9264/game-platform/internal/roomhostapp"
	"log"
)

func main() {
	if err := roomhostapp.Run(yahtzee.Definition()); err != nil {
		log.Fatal(err)
	}
}

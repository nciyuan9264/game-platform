package main

import (
	"github.com/nciyuan9264/game-platform/internal/plugins/tickettoride"
	"github.com/nciyuan9264/game-platform/internal/roomhostapp"
	"log"
)

func main() {
	if err := roomhostapp.Run(tickettoride.Definition()); err != nil {
		log.Fatal(err)
	}
}

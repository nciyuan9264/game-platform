package main

import (
	"github.com/nciyuan9264/game-platform/internal/plugins/carcassonne"
	"github.com/nciyuan9264/game-platform/internal/roomhostapp"
	"log"
)

func main() {
	if err := roomhostapp.Run(carcassonne.Definition()); err != nil {
		log.Fatal(err)
	}
}

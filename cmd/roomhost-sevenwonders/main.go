package main

import (
	"github.com/nciyuan9264/game-platform/internal/plugins/sevenwonders"
	"github.com/nciyuan9264/game-platform/internal/roomhostapp"
	"log"
)

func main() {
	if err := roomhostapp.Run(sevenwonders.Definition()); err != nil {
		log.Fatal(err)
	}
}

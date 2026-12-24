package main

import (
	"github.com/nciyuan9264/game-platform/internal/plugins/azul"
	"github.com/nciyuan9264/game-platform/internal/roomhostapp"
	"log"
)

func main() {
	if err := roomhostapp.Run(azul.Definition()); err != nil {
		log.Fatal(err)
	}
}

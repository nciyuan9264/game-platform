package main

import (
	"github.com/nciyuan9264/game-platform/internal/plugins/goldminer"
	"github.com/nciyuan9264/game-platform/internal/roomhostapp"
	"log"
)

func main() {
	if err := roomhostapp.Run(goldminer.Definition()); err != nil {
		log.Fatal(err)
	}
}

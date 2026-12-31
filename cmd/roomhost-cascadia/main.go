package main

import (
	"github.com/nciyuan9264/game-platform/internal/plugins/cascadia"
	"github.com/nciyuan9264/game-platform/internal/roomhostapp"
	"log"
)

func main() {
	if err := roomhostapp.Run(cascadia.Definition()); err != nil {
		log.Fatal(err)
	}
}

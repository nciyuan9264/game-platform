package main

import (
	"github.com/nciyuan9264/game-platform/internal/plugins/hunao"
	"github.com/nciyuan9264/game-platform/internal/roomhostapp"
	"log"
)

func main() {
	if err := roomhostapp.Run(hunao.Definition()); err != nil {
		log.Fatal(err)
	}
}

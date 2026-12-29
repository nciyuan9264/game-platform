package main

import (
	"fmt"
	"os"

	"github.com/nciyuan9264/game-platform/internal/game"
	"github.com/nciyuan9264/game-platform/internal/plugins/azul"
	"github.com/nciyuan9264/game-platform/internal/roomhostapp"
	"log"
)

func main() {
	definition, err := liveDefinition(os.Getenv("AZUL_COMPATIBLE_ENGINE_VERSION"))
	if err != nil {
		log.Fatal(err)
	}
	if err := roomhostapp.Run(definition); err != nil {
		log.Fatal(err)
	}
}

// Live forecasts and round confirmations retain the tile/state/replay contract.
// Existing v1 rooms use the same implementation while preserving their fence.
func liveDefinition(compatibleVersion string) (game.Definition, error) {
	definition := azul.Definition()
	if compatibleVersion == "" {
		return definition, nil
	}
	if compatibleVersion != "azul-v1" {
		return game.Definition{}, fmt.Errorf("unsupported Azul compatible version %q", compatibleVersion)
	}
	definition.Version = compatibleVersion
	return definition, nil
}

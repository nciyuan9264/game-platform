package gateway

import (
	"github.com/nciyuan9264/game-platform/internal/contracts"
	"testing"
)

func TestCascadiaCommandsUseTypedDomainPayloads(t *testing.T) {
	for command, variant := range map[string]string{"game_commit_turn": "commitTurn", "game_refresh_wildlife": "refreshWildlife", "game_configure": "configure"} {
		payload := map[string]any{"turnNumber": 1.0}
		value, err := clientCommandPayload(contracts.GameCascadia, command, map[string]any{"cascadia": map[string]any{variant: payload}})
		if err != nil || value == nil {
			t.Fatalf("%s typed payload: %v", command, err)
		}
		if _, err := clientCommandPayload(contracts.GameCascadia, command, map[string]any{"cascadia": map[string]any{variant: payload, "score": 99}}); err == nil {
			t.Fatal("multiple union branches accepted")
		}
		if _, err := clientCommandPayload(contracts.GameCascadia, command, map[string]any{"carcassonne": map[string]any{variant: payload}}); err == nil {
			t.Fatal("another game's payload accepted")
		}
	}
}

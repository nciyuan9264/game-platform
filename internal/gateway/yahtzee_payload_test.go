package gateway

import "testing"

func TestYahtzeePayloadVariants(t *testing.T) {
	for kind, variant := range map[string]string{"game_roll_dice": "rollDice", "game_hold_die": "holdDie", "game_score": "score"} {
		body := map[string]any{"turnNumber": 1, "phaseVersion": 2}
		if _, e := clientCommandPayload("yahtzee", kind, map[string]any{"yahtzee": map[string]any{variant: body}}); e != nil {
			t.Fatal(kind, e)
		}
		if _, e := clientCommandPayload("yahtzee", kind, map[string]any{"cantstop": map[string]any{variant: body}}); e == nil {
			t.Fatal("accepted wrong game union")
		}
	}
}

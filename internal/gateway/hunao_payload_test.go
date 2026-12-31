package gateway

import "testing"

func TestHunaoPayloadVariants(t *testing.T) {
	for kind, variant := range map[string]string{"game_draft_athlete": "draftAthlete", "game_lock_athlete": "lockAthlete", "game_race_action": "raceAction", "game_next_race": "nextRace", "game_configure": "configure"} {
		body := map[string]any{"turnNumber": 1, "phaseVersion": 2}
		if _, e := clientCommandPayload("hunao", kind, map[string]any{"hunao": map[string]any{variant: body}}); e != nil {
			t.Fatal(kind, e)
		}
		if _, e := clientCommandPayload("hunao", kind, map[string]any{"yahtzee": map[string]any{variant: body}}); e == nil {
			t.Fatal("accepted wrong game union")
		}
	}
}

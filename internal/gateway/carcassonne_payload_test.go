package gateway

import (
	"reflect"
	"testing"
)

func TestCarcassonneTypedCommandPayload(t *testing.T) {
	for command, variant := range map[string]string{"game_place_tile": "placeTile", "game_place_meeple": "placeMeeple", "game_next_turn": "nextTurn"} {
		body := map[string]any{"turnNumber": 26}
		payload := map[string]any{"carcassonne": map[string]any{variant: body}}
		out, e := clientCommandPayload("carcassonne", command, payload)
		if e != nil || !reflect.DeepEqual(out, body) {
			t.Fatal(command, out, e)
		}
	}
	if _, e := clientCommandPayload("carcassonne", "turn_timeout", map[string]any{}); e == nil {
		t.Fatal("client accepted internal timeout")
	}
}

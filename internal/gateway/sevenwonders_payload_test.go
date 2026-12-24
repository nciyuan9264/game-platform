package gateway

import (
	"reflect"
	"testing"
)

func TestSevenWondersTypedPayload(t *testing.T) {
	for command, variant := range map[string]string{"game_draft_wonder": "draftWonder", "game_play_building": "playBuilding", "game_choose_progress": "chooseProgress", "game_choose_starter": "chooseStarter", "game_resolve_wonder": "resolveWonder"} {
		body := map[string]any{"turnNumber": 12}
		out, e := clientCommandPayload("sevenwonders", command, map[string]any{"sevenwonders": map[string]any{variant: body}})
		if e != nil || !reflect.DeepEqual(body, out) {
			t.Fatal(command, e, out)
		}
	}
	if _, e := clientCommandPayload("sevenwonders", "turn_timeout", map[string]any{}); e == nil {
		t.Fatal("reserved timeout accepted")
	}
}

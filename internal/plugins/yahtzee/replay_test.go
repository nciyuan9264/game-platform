package yahtzee

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func TestPublicReplayFrameGolden(t *testing.T) {
	p, s := room(t, 2)
	apply(t, p, s, "me", "game_roll_dice", turnPayload(s))
	s.TurnDeadline = zeroTime()
	frame, e := p.BuildReplaySnapshot(context.Background(), s, 1, 1, "", "", nil)
	if e != nil {
		t.Fatal(e)
	}
	blob, e := json.MarshalIndent(frame, "", "  ")
	if e != nil {
		t.Fatal(e)
	}
	path := "testdata/replay_frame_golden.json"
	if os.Getenv("UPDATE_YAHTZEE_GOLDEN") == "1" {
		if e = os.MkdirAll("testdata", 0755); e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(path, append(blob, '\n'), 0644); e != nil {
			t.Fatal(e)
		}
	}
	expected, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	var a, b any
	if json.Unmarshal(blob, &a) != nil || json.Unmarshal(expected, &b) != nil || !reflect.DeepEqual(a, b) {
		t.Fatal("public replay schema changed")
	}
}

package azul

import (
	"context"
	"reflect"
	"testing"

	"github.com/nciyuan9264/game-platform/internal/game"
)

func TestRoundPreviewUsesSettlementWithoutChangingLiveState(t *testing.T) {
	_, s := startTest(t, 2, 17)
	b := &s.Roster["1"].Board
	b.Score = 4
	b.Lines[0] = PatternLine{Color: 0, Count: 1}
	b.Lines[1] = PatternLine{Color: 0, Count: 2}
	b.Floor = []int{1, 2}
	before := cloneState(s)
	preview := roundPreview(s)
	if !reflect.DeepEqual(s, before) {
		t.Fatal("preview changed live state")
	}
	committed := cloneState(s)
	settleRound(committed)
	if !reflect.DeepEqual(preview, committed.RoundResults) {
		t.Fatalf("preview differs from settlement: %+v vs %+v", preview, committed.RoundResults)
	}
	if preview["1"].Gain != 2 || preview["1"].Penalty != 2 || preview["1"].After != 4 {
		t.Fatalf("preview = %+v", preview["1"])
	}
	// Mutating a returned preview must not leak into the live board.
	result := preview["1"]
	result.Moves[0].Points = 99
	if !reflect.DeepEqual(s, before) {
		t.Fatal("returned preview shares state with live room")
	}
}

func TestRoundPreviewReflectsClampedScoresAndPotentialEndBonus(t *testing.T) {
	_, s := startTest(t, 2, 18)
	s.Roster["1"].Board.Floor = []int{0, 1, 2, 3, 4, 5, 0}
	preview := roundPreview(s)["1"]
	if preview.Penalty != 14 || preview.After != 0 {
		t.Fatalf("floor preview = %+v", preview)
	}
	s.Roster["1"].Board.Floor = nil
	s.Roster["1"].Board.Wall[0] = [5]bool{true, true, true, true, false}
	s.Roster["1"].Board.Lines[0] = PatternLine{Color: 4, Count: 1}
	preview = roundPreview(s)["1"]
	if preview.Gain != 5 || preview.Bonus.Rows != 1 || preview.Bonus.Total != 2 || preview.After != 7 {
		t.Fatalf("end preview = %+v", preview)
	}
}

func TestPlayerViewUsesPreviewOnlyWhileDrafting(t *testing.T) {
	p, s := startTest(t, 2, 19)
	view, err := p.BuildPlayerView(context.Background(), s, game.ViewRequest{PlayerID: "1"})
	if err != nil {
		t.Fatal(err)
	}
	d := view.(map[string]any)["roomData"].(map[string]any)
	if len(d["roundPreview"].(map[string]RoundResult)) != 2 {
		t.Fatal("missing player previews")
	}
	if len(d["roundResults"].(map[string]RoundResult)) != 0 {
		t.Fatal("preview leaked into committed results")
	}
	settleRound(s)
	view, err = p.BuildPlayerView(context.Background(), s, game.ViewRequest{PlayerID: "1"})
	if err != nil {
		t.Fatal(err)
	}
	d = view.(map[string]any)["roomData"].(map[string]any)
	if _, found := d["roundPreview"]; found {
		t.Fatal("settled view should use actual results")
	}
}

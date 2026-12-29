package catan

import (
	"context"
	"testing"

	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
)

func TestAIPacingContinuesWithinActionPhase(t *testing.T) {
	s := testState(t, 42)
	opening(t, s)
	id := s.CurrentPlayer
	s.Roster[id].AI = true
	phase(s, StatusAction)
	grant(s, id, Wood, 12)
	version := s.PhaseVersion
	trade := func() game.AIRequest {
		t.Helper()
		give, want := Resources{4, 0, 0, 0, 0}, Resources{0, 0, 1, 0, 0}
		payload := turnPayload(s)
		payload.Give, payload.Want = &give, &want
		out, err := (&Plugin{}).ApplyCommand(context.Background(), s, contracts.RoomCommand{
			Type: "game_bank_trade", PlayerID: id, Payload: payload, SentAt: testTime,
		})
		if err != nil || len(out.AIRequests) != 1 {
			t.Fatalf("bank trade did not schedule next AI action: %v", err)
		}
		return out.AIRequests[0]
	}
	first, second := trade(), trade()
	if s.PhaseVersion != version || s.Status != StatusAction {
		t.Fatal("test must exercise consecutive actions in one phase")
	}
	if first.DecisionKey == second.DecisionKey {
		t.Fatal("second action would be swallowed as a duplicate pending decision")
	}
	if first.Pacing != game.AIPacingFollowup || second.Pacing != game.AIPacingFollowup {
		t.Fatal("consecutive actions should use followup pacing")
	}
	before := second.DecisionKey
	s.Log = append(s.Log, Action{ID: len(s.Log) + 1, PlayerID: s.PlayerOrder[1], Kind: "discard"})
	if after := aiDecisionKey(s, id); after != before {
		t.Fatal("another player's independent discard restarted this decision")
	}
}

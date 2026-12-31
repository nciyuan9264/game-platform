package hunao

import (
	"context"
	"testing"
	"time"

	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
)

func TestAIRequestsKeepDecisionIdentityUntilTheGameAdvances(t *testing.T) {
	s := testRoom(t, 3, 42)
	for _, player := range s.Roster {
		player.AI = true
	}
	p := &Plugin{}
	apply := func(id, kind string, payload any) game.ApplyResult {
		t.Helper()
		result, err := p.ApplyCommand(context.Background(), s, contracts.RoomCommand{PlayerID: id, UserID: id, Type: kind, Payload: payload, SentAt: time.Now().UTC()})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	apply("p0", "match_begin", nil)
	result := apply("p0", "game_ready", nil)
	if len(result.AIRequests) != 1 {
		t.Fatalf("draft requests=%d, want current drafter only", len(result.AIRequests))
	}
	first := result.AIRequests[0]
	if first.Pacing != game.AIPacingDecision || first.Delay != 0 || first.DecisionKey == "" || first.Deadline.IsZero() || !first.Deadline.Equal(s.TurnDeadline) {
		t.Fatalf("major decision lacks paced identity or deadline: %+v", first)
	}
	repeated := apply("p0", "game_ready", nil)
	if len(repeated.AIRequests) != 1 || repeated.AIRequests[0].DecisionKey != first.DecisionKey {
		t.Fatal("an unchanged readiness snapshot restarted the same AI decision")
	}
	command, err := chooseAction(aiState(s, first.PlayerID), first.PlayerID)
	if err != nil {
		t.Fatal(err)
	}
	next := apply(first.PlayerID, command.Type, command.Payload)
	if len(next.AIRequests) != 1 || next.AIRequests[0].DecisionKey == first.DecisionKey {
		t.Fatal("the next draft step reused a stale decision identity")
	}
}

func TestRoomDefaultsToSixSeats(t *testing.T) {
	definition := Definition()
	state, err := definition.Engine.InitRoom(context.Background(), game.RoomConfig{RoomID: "six-seat-room", OwnerPlayerID: "owner", RandomSeed: 42})
	if err != nil {
		t.Fatal(err)
	}
	if definition.DefaultMaxPlayers != 6 || state.(*State).MaxPlayers != 6 {
		t.Fatal("Hunao defaults must use six available seats")
	}
}

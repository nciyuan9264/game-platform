package azul

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
)

func readyRound(t *testing.T) (*Plugin, *State) {
	t.Helper()
	p := &Plugin{}
	state, err := p.InitRoom(context.Background(), game.RoomConfig{RoomID: "round-ready", OwnerPlayerID: "1", MaxPlayers: 4, RandomSeed: 42})
	if err != nil {
		t.Fatal(err)
	}
	s := state.(*State)
	apply := func(id, kind string, payload any) {
		t.Helper()
		if _, err := p.ApplyCommand(context.Background(), s, contracts.RoomCommand{PlayerID: id, UserID: id, Type: kind, Payload: payload, SentAt: testTime}); err != nil {
			t.Fatal(err)
		}
	}
	apply("1", "connect", nil)
	apply("2", "connect", nil)
	apply("2", "match_ready", map[string]any{"ready": true})
	apply("1", "match_add_ai", map[string]any{"seatIndex": 2})
	apply("1", "match_add_ai", map[string]any{"seatIndex": 3})
	apply("1", "match_begin", nil)
	apply("1", "game_ready", nil)
	apply("2", "game_ready", nil)
	for step := 0; s.Status == StatusDraft && step < 200; step++ {
		move, err := chooseMove(context.Background(), s, s.CurrentPlayer)
		if err != nil {
			t.Fatal(err)
		}
		apply(s.CurrentPlayer, CommandTake, move)
	}
	if s.Status != StatusRoundResult {
		t.Fatalf("did not settle round: %s", s.Status)
	}
	return p, s
}

func TestRoundRequiresEveryHumanConfirmationAndPersistsIt(t *testing.T) {
	p, s := readyRound(t)
	deadline := testTime.Add(30 * time.Second)
	if !s.TransitionDeadline.Equal(deadline) {
		t.Fatal("round must arm a thirty-second transition")
	}
	commands, err := p.PendingCommands(context.Background(), s)
	if err != nil || len(commands) != 1 || !commands[0].ExecuteAt.Equal(deadline) {
		t.Fatalf("unexpected round timer: %v %v", commands, err)
	}
	players := playerViews(s, nil)
	for _, id := range []string{"1", "2"} {
		if players[id].(map[string]any)["ready"].(bool) {
			t.Fatal("human starts already confirmed")
		}
	}
	for _, id := range s.PlayerOrder {
		if s.Roster[id].AI {
			if _, err := p.ApplyCommand(context.Background(), s, contracts.RoomCommand{PlayerID: id, Type: CommandNextRound, SentAt: testTime}); err == nil {
				t.Fatal("AI confirmed on behalf of humans")
			}
		}
	}
	confirm := func(id string) {
		t.Helper()
		if _, err := p.ApplyCommand(context.Background(), s, contracts.RoomCommand{PlayerID: id, Type: CommandNextRound, SentAt: testTime}); err != nil {
			t.Fatal(err)
		}
	}
	confirm("1")
	confirm("1")
	if !s.TransitionDeadline.Equal(deadline) {
		t.Fatal("confirmation changed the shared transition deadline")
	}
	if s.Status != StatusRoundResult || s.Round != 1 || !s.NextRoundReady["1"] || s.NextRoundReady["2"] {
		t.Fatal("one player advanced the round or duplicate changed confirmation")
	}
	players = playerViews(s, nil)
	if !players["1"].(map[string]any)["ready"].(bool) || players["2"].(map[string]any)["ready"].(bool) {
		t.Fatal("view lost round confirmation")
	}
	encoded, err := p.EncodeState(context.Background(), s)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := p.DecodeState(context.Background(), encoded)
	if err != nil {
		t.Fatal(err)
	}
	s = restored.(*State)
	if !s.NextRoundReady["1"] || s.NextRoundReady["2"] || !s.TransitionDeadline.Equal(deadline) {
		t.Fatal("restoration lost confirmations")
	}
	confirm("2")
	if s.Status != StatusDraft || s.Round != 2 || len(s.NextRoundReady) != 0 {
		t.Fatal("last human did not start the next round or confirmations leaked")
	}
}

func TestRoundTimerAdvancesUnconfirmedHumansOnlyAtDeadline(t *testing.T) {
	p, s := readyRound(t)
	deadline := s.TransitionDeadline
	encoded, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := p.DecodeState(context.Background(), encoded)
	if err != nil {
		t.Fatal(err)
	}
	s = restored.(*State)
	if !s.TransitionDeadline.Equal(deadline) {
		t.Fatal("restoration changed the automatic timer")
	}
	commands, err := p.PendingCommands(context.Background(), s)
	if err != nil || len(commands) != 1 {
		t.Fatal("round timer was not rescheduled")
	}
	before, _ := json.Marshal(s)
	_, err = p.ApplyCommand(context.Background(), s, contracts.RoomCommand{PlayerID: "1", Type: CommandTransition, Payload: map[string]any{"round": 1}, SentAt: deadline.Add(-time.Millisecond)})
	if err == nil {
		t.Fatal("timer advanced a human round before thirty seconds")
	}
	after, _ := json.Marshal(s)
	if string(before) != string(after) {
		t.Fatal("rejected timer changed state")
	}
	_, err = p.ApplyCommand(context.Background(), s, contracts.RoomCommand{PlayerID: "1", Type: CommandTransition, Payload: map[string]any{"round": 1}, SentAt: deadline})
	if err != nil || s.Status != StatusDraft || s.Round != 2 {
		t.Fatalf("timer did not advance unconfirmed humans: %v", err)
	}
	_, err = p.ApplyCommand(context.Background(), s, contracts.RoomCommand{PlayerID: "1", Type: CommandTransition, Payload: map[string]any{"round": 1}, SentAt: deadline.Add(time.Second)})
	if err == nil {
		t.Fatal("stale round timer was accepted")
	}
}

func TestOfflineHumansRemainRequired(t *testing.T) {
	p, s := readyRound(t)
	for _, cmd := range []contracts.RoomCommand{{PlayerID: "2", Type: "disconnect"}, {PlayerID: "1", Type: CommandNextRound}} {
		cmd.SentAt = testTime
		if _, err := p.ApplyCommand(context.Background(), s, cmd); err != nil {
			t.Fatal(err)
		}
	}
	if s.Status != StatusRoundResult || s.NextRoundReady["2"] {
		t.Fatal("offline human was silently skipped")
	}
	if _, err := p.ApplyCommand(context.Background(), s, contracts.RoomCommand{PlayerID: "1", Type: CommandTransition, Payload: map[string]any{"round": s.Round}, SentAt: s.TransitionDeadline}); err != nil || s.Round != 2 {
		t.Fatalf("offline human prevented automatic transition: %v", err)
	}
}

func TestAITurnDelayAllowsTheCompletePresentation(t *testing.T) {
	p, s := readyRound(t)
	// Continue to a real AI turn using the same public planner as gameplay.
	for _, id := range roundHumans(s) {
		if _, err := p.ApplyCommand(context.Background(), s, contracts.RoomCommand{PlayerID: id, Type: CommandNextRound, SentAt: testTime}); err != nil {
			t.Fatal(err)
		}
	}
	for step := 0; step < len(s.PlayerOrder); step++ {
		id := s.CurrentPlayer
		move, err := chooseMove(context.Background(), s, id)
		if err != nil {
			t.Fatal(err)
		}
		result, err := p.ApplyCommand(context.Background(), s, contracts.RoomCommand{PlayerID: id, Type: CommandTake, Payload: move, SentAt: testTime})
		if err != nil {
			t.Fatal(err)
		}
		if !s.Roster[s.CurrentPlayer].AI {
			continue
		}
		if len(result.AIRequests) != 1 {
			t.Fatal("missing AI decision")
		}
		request := result.AIRequests[0]
		if request.Delay != 6*time.Second || request.DecisionKey == "" || request.Pacing != "" || request.PlayerID != s.CurrentPlayer {
			t.Fatalf("AI can interrupt the visible turn: %+v", request)
		}
		if _, err := p.Decide(context.Background(), request); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Fatal("did not reach an AI turn")
}

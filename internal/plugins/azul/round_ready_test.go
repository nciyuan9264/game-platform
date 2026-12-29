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
	if !s.TransitionDeadline.IsZero() {
		t.Fatal("human round must not arm an automatic transition")
	}
	commands, err := p.PendingCommands(context.Background(), s)
	if err != nil || len(commands) != 0 {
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
	if !s.NextRoundReady["1"] || s.NextRoundReady["2"] {
		t.Fatal("restoration lost confirmations")
	}
	confirm("2")
	if s.Status != StatusDraft || s.Round != 2 || len(s.NextRoundReady) != 0 {
		t.Fatal("last human did not start the next round or confirmations leaked")
	}
}

func TestLegacyRoundTimersCannotAdvanceHumanRounds(t *testing.T) {
	p, s := readyRound(t)
	s.TransitionDeadline = testTime.Add(12 * time.Second)
	encoded, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := p.DecodeState(context.Background(), encoded)
	if err != nil {
		t.Fatal(err)
	}
	if !restored.(*State).TransitionDeadline.IsZero() {
		t.Fatal("legacy automatic timer survived restoration")
	}
	commands, err := p.PendingCommands(context.Background(), s)
	if err != nil || len(commands) != 0 {
		t.Fatal("legacy timer was rescheduled")
	}
	before, _ := json.Marshal(s)
	_, err = p.ApplyCommand(context.Background(), s, contracts.RoomCommand{PlayerID: "1", Type: CommandTransition, Payload: map[string]any{"round": 1}, SentAt: testTime.Add(time.Hour)})
	if err == nil {
		t.Fatal("old queued timer advanced a human round")
	}
	after, _ := json.Marshal(s)
	if string(before) != string(after) {
		t.Fatal("rejected timer changed state")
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
}

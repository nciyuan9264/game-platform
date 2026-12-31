package cascadia

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
)

func newGame(t *testing.T, n int) (*Plugin, *State) {
	t.Helper()
	p := &Plugin{}
	state, err := p.InitRoom(context.Background(), game.RoomConfig{RoomID: "CSD-TEST", OwnerPlayerID: "human", MaxPlayers: n, RandomSeed: 42})
	if err != nil {
		t.Fatal(err)
	}
	s := state.(*State)
	apply := func(kind string, payload any) {
		t.Helper()
		if _, err := p.ApplyCommand(context.Background(), s, contracts.RoomCommand{PlayerID: "human", UserID: "human", Type: kind, Payload: payload, SentAt: time.Unix(1800000000, 0)}); err != nil {
			t.Fatal(kind, err)
		}
	}
	apply("connect", nil)
	for i := 1; i < n; i++ {
		apply("match_add_ai", map[string]any{"seatIndex": i})
	}
	apply("match_begin", nil)
	apply("game_ready", nil)
	return p, s
}
func TestFullGamesAndRecovery(t *testing.T) {
	for _, n := range []int{1, 2, 4} {
		t.Run(string(rune('0'+n)), func(t *testing.T) {
			p, s := newGame(t, n)
			initial, _ := p.EncodeState(context.Background(), s)
			restored, err := p.DecodeState(context.Background(), initial)
			if err != nil {
				t.Fatal(err)
			}
			replay := restored.(*State)
			for s.Status != StatusEnd {
				move, err := chooseMove(context.Background(), s, s.CurrentPlayer)
				if err != nil {
					t.Fatal(err)
				}
				cmd := contracts.RoomCommand{PlayerID: s.CurrentPlayer, Type: CommandCommit, Payload: move, SentAt: time.Unix(1800000000+int64(s.TurnNumber), 0)}
				if _, err = p.ApplyCommand(context.Background(), s, cmd); err != nil {
					t.Fatal(err)
				}
				if _, err = p.ApplyCommand(context.Background(), replay, cmd); err != nil {
					t.Fatal("replay", err)
				}
			}
			if s.CompletedTurns != n*20 || s.Result == nil {
				t.Fatal("game did not finish at twenty turns each")
			}
			for _, player := range s.Roster {
				if player.Turns != 20 || len(player.Board) != 23 {
					t.Fatal("incorrect final environment")
				}
			}
			left, _ := p.EncodeState(context.Background(), s)
			right, _ := p.EncodeState(context.Background(), replay)
			if string(left) != string(right) {
				t.Fatal("recorded commands did not reproduce the final state")
			}
			h, err := p.ProjectHistory(context.Background(), s)
			if err != nil || !h.Finished || len(h.Players) != n {
				t.Fatal("missing terminal history", err)
			}
			frame, err := p.BuildReplaySnapshot(context.Background(), s, 20, 20, CommandCommit, "human", nil)
			if err != nil || frame == nil {
				t.Fatal("missing replay frame", err)
			}
		})
	}
}
func TestRejectedCommandsDoNotMutate(t *testing.T) {
	p, s := newGame(t, 2)
	move, err := chooseMove(context.Background(), s, "human")
	if err != nil {
		t.Fatal(err)
	}
	bad := move
	bad.Q = 1000
	cases := []contracts.RoomCommand{{PlayerID: "other", Type: CommandCommit, Payload: move}, {PlayerID: "human", Type: CommandCommit, Payload: bad}, {PlayerID: "human", Type: CommandCommit, Payload: map[string]any{"turnNumber": 1}}, {PlayerID: "human", Type: CommandRefresh, Payload: Refresh{TurnNumber: 1, Indices: []int{0, 0}, UseNature: true}}, {PlayerID: "human", Type: CommandTimeout, Payload: map[string]any{"turnNumber": 1}, ConnectionRef: contracts.ConnectionRef{GatewayNode: "x", SessionID: "y"}, SentAt: s.TurnDeadline}}
	for _, cmd := range cases {
		before, _ := p.EncodeState(context.Background(), s)
		if _, err := p.ApplyCommand(context.Background(), s, cmd); err == nil {
			t.Fatal("invalid command accepted")
		}
		after, _ := p.EncodeState(context.Background(), s)
		if string(before) != string(after) {
			t.Fatal("rejected command changed state")
		}
	}
	cmd := contracts.RoomCommand{PlayerID: "human", Type: CommandCommit, Payload: move, SentAt: time.Unix(1800000001, 0)}
	if _, err := p.ApplyCommand(context.Background(), s, cmd); err != nil {
		t.Fatal(err)
	}
	if _, err := p.ApplyCommand(context.Background(), s, cmd); err == nil {
		t.Fatal("old turn accepted twice")
	}
}
func TestFairAIAndPrivateView(t *testing.T) {
	p, s := newGame(t, 2)
	before, err := chooseMove(context.Background(), s, "human")
	if err != nil {
		t.Fatal(err)
	}
	hidden := cloneState(s)
	hidden.RandomSeed = 100000
	hidden.RandomCounter = 55
	hidden.Deck = nil
	hidden.Bag = nil
	after, err := chooseMove(context.Background(), hidden, "human")
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("AI depends on hidden randomness", err)
	}
	view, err := p.BuildPlayerView(context.Background(), s, game.ViewRequest{PlayerID: "human"})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(view)
	for _, secret := range []string{"randomSeed", "randomCounter", "\"bag\"", "\"deck\"", "gameReady"} {
		if strings.Contains(string(b), secret) {
			t.Fatal("private state leaked", secret)
		}
	}
}
func TestRefreshConservationAndDeadline(t *testing.T) {
	p, s := newGame(t, 1)
	// Replace the display from the bag without changing the inventory.
	s.Bag = append(s.Bag, s.MarketAnimals...)
	s.MarketAnimals = []string{}
	for _, a := range []string{"bear", "bear", "bear", "elk"} {
		for i, v := range s.Bag {
			if v == a {
				s.Bag = append(s.Bag[:i], s.Bag[i+1:]...)
				break
			}
		}
		s.MarketAnimals = append(s.MarketAnimals, a)
	}
	deadline := s.TurnDeadline
	cmd := contracts.RoomCommand{PlayerID: "human", Type: CommandRefresh, Payload: Refresh{TurnNumber: 1, Indices: []int{0, 1, 2}}, SentAt: time.Unix(1800000001, 0)}
	if _, err := p.ApplyCommand(context.Background(), s, cmd); err != nil {
		t.Fatal(err)
	}
	if !s.FreeRefreshUsed || !s.TurnDeadline.Equal(deadline) {
		t.Fatal("refresh changed the turn or deadline")
	}
	if _, err := p.ApplyCommand(context.Background(), s, cmd); err == nil {
		t.Fatal("free refresh used twice")
	}
	if err := validateState(s); err != nil {
		t.Fatal(err)
	}
}

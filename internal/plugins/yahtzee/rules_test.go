package yahtzee

import (
	"context"
	"encoding/json"
	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestClassicScoring(t *testing.T) {
	p := &Player{Scores: map[string]int{}}
	tests := []struct {
		c    string
		dice [5]int
		want int
	}{
		{"fours", [5]int{4, 4, 4, 2, 6}, 12}, {"three-kind", [5]int{4, 4, 4, 2, 6}, 20}, {"four-kind", [5]int{6, 6, 6, 6, 1}, 25}, {"three-kind", [5]int{2, 2, 3, 4, 5}, 0}, {"full-house", [5]int{2, 2, 5, 5, 5}, 25}, {"full-house", [5]int{6, 6, 6, 6, 6}, 0}, {"small-straight", [5]int{1, 2, 3, 4, 4}, 30}, {"small-straight", [5]int{6, 3, 2, 5, 4}, 30}, {"small-straight", [5]int{1, 2, 3, 5, 6}, 0}, {"large-straight", [5]int{5, 1, 4, 3, 2}, 40}, {"large-straight", [5]int{2, 3, 4, 5, 6}, 40}, {"large-straight", [5]int{2, 3, 4, 5, 5}, 0}, {"yahtzee", [5]int{3, 3, 3, 3, 3}, 50}, {"chance", [5]int{1, 2, 4, 5, 6}, 18},
	}
	for _, tt := range tests {
		if got := scoreValue(tt.c, tt.dice, p); got != tt.want {
			t.Fatalf("%s %v: %d want %d", tt.c, tt.dice, got, tt.want)
		}
	}
	p.Scores = map[string]int{"ones": 3, "twos": 6, "threes": 9, "fours": 12, "fives": 15, "sixes": 18}
	if got := tally(p); got.UpperBonus != 35 || got.Total != 98 {
		t.Fatal(got)
	}
	p.Scores["sixes"] = 17
	if tally(p).UpperBonus != 0 {
		t.Fatal("62 earned bonus")
	}
}
func TestJokerOrderAndBonus(t *testing.T) {
	for _, yahtzeeScore := range []int{0, 50} {
		p := &Player{Scores: map[string]int{"yahtzee": yahtzeeScore}}
		dice := [5]int{4, 4, 4, 4, 4}
		if got := legalCategories(dice, p); !reflect.DeepEqual(got, []string{"fours"}) {
			t.Fatal(got)
		}
		p.Scores["fours"] = 12
		for _, c := range []string{"full-house", "small-straight", "large-straight"} {
			if scoreValue(c, dice, p) != map[string]int{"full-house": 25, "small-straight": 30, "large-straight": 40}[c] {
				t.Fatal(c)
			}
		}
		s := &State{Status: "play", CurrentPlayer: "me", Roster: map[string]*Player{"me": p}, RollCount: 1, Dice: dice}
		for _, o := range options(s) {
			if o.YahtzeeBonus != 2*yahtzeeScore {
				t.Fatal(o)
			}
		}
		for _, c := range Categories[6:] {
			p.Scores[c] = 0
		}
		if got := legalCategories(dice, p); len(got) != 5 {
			t.Fatal(got)
		}
		for _, c := range legalCategories(dice, p) {
			if scoreValue(c, dice, p) != 0 {
				t.Fatal(c)
			}
		}
	}
}
func room(t *testing.T, n int) (*Plugin, *State) {
	t.Helper()
	p := &Plugin{}
	v, e := p.InitRoom(context.Background(), game.RoomConfig{RoomID: "TEST", OwnerPlayerID: "me", MaxPlayers: n, RandomSeed: 42})
	if e != nil {
		t.Fatal(e)
	}
	s := v.(*State)
	apply(t, p, s, "me", "connect", nil)
	for i := 1; i < n; i++ {
		apply(t, p, s, "me", "match_add_ai", map[string]any{"seatIndex": i})
	}
	apply(t, p, s, "me", "match_begin", nil)
	apply(t, p, s, "me", "game_ready", nil)
	return p, s
}
func apply(t *testing.T, p *Plugin, s *State, id, kind string, payload any) game.ApplyResult {
	t.Helper()
	out, e := p.ApplyCommand(context.Background(), s, contracts.RoomCommand{Type: kind, PlayerID: id, UserID: id, Payload: payload, SentAt: time.Now().UTC()})
	if e != nil {
		t.Fatalf("%s: %v", kind, e)
	}
	return out
}
func TestDiceRetainedAndStaleActionsAtomic(t *testing.T) {
	p, s := room(t, 2)
	apply(t, p, s, "me", "game_roll_dice", turnPayload(s))
	first := s.Dice[0]
	hold := turnPayload(s)
	index := 0
	hold.Index = &index
	apply(t, p, s, "me", "game_hold_die", hold)
	stale := turnPayload(s)
	apply(t, p, s, "me", "game_roll_dice", turnPayload(s))
	if s.Dice[0] != first {
		t.Fatal("held die changed")
	}
	before, _ := p.EncodeState(context.Background(), s)
	for _, cmd := range []contracts.RoomCommand{{Type: "game_roll_dice", PlayerID: "me", Payload: stale}, {Type: "game_roll_dice", PlayerID: s.PlayerOrder[1], Payload: turnPayload(s)}, {Type: "game_score", PlayerID: "me", Payload: map[string]any{"turnNumber": s.TurnNumber, "phaseVersion": s.PhaseVersion, "category": "unknown"}}} {
		if _, e := p.ApplyCommand(context.Background(), s, cmd); e == nil {
			t.Fatal("invalid command accepted")
		}
		after, _ := p.EncodeState(context.Background(), s)
		if string(before) != string(after) {
			t.Fatal("rejected action mutated state")
		}
	}
	apply(t, p, s, "me", "game_roll_dice", turnPayload(s))
	if s.RollCount != 3 {
		t.Fatal(s.RollCount)
	}
	if _, e := p.ApplyCommand(context.Background(), s, contracts.RoomCommand{Type: "game_roll_dice", PlayerID: "me", Payload: turnPayload(s)}); e == nil {
		t.Fatal("fourth roll accepted")
	}
	data, _ := p.EncodeState(context.Background(), s)
	restored, e := p.DecodeState(context.Background(), data)
	if e != nil {
		t.Fatal(e)
	}
	a, b := cloneState(s), restored.(*State)
	a.RollCount, b.RollCount = 1, 1
	if e = roll(a, "me", false); e != nil {
		t.Fatal(e)
	}
	if e = roll(b, "me", false); e != nil {
		t.Fatal(e)
	}
	if a.Dice != b.Dice {
		t.Fatal("restoration changed RNG")
	}
}
func TestCompleteGamesTimeoutAIHistoryAndPrivacy(t *testing.T) {
	for _, n := range []int{1, 2, 4} {
		p, s := room(t, n)
		for steps := 0; s.Status != "end" && steps < 1500; steps++ {
			id := s.CurrentPlayer
			if id == "me" {
				scheduled, e := p.PendingCommands(context.Background(), s)
				if e != nil || len(scheduled) != 1 {
					t.Fatal(e, scheduled)
				}
				cmd := scheduled[0]
				if _, e = p.ApplyCommand(context.Background(), s, contracts.RoomCommand{Type: cmd.Type, PlayerID: id, Payload: cmd.Payload, SentAt: cmd.ExecuteAt}); e != nil {
					t.Fatal(e)
				}
			} else {
				cmd, e := p.Decide(context.Background(), game.AIRequest{PlayerID: id, State: s})
				if e != nil {
					t.Fatal(e)
				}
				out := apply(t, p, s, id, cmd.Type, cmd.Payload)
				for _, r := range out.AIRequests {
					if r.State.(*State).RandomSeed != 1 || r.State.(*State).RandomCounter != 0 {
						t.Fatal("AI sees future RNG")
					}
				}
			}
		}
		if s.Status != "end" {
			t.Fatal("game stalled", n)
		}
		for _, p := range s.Roster {
			if len(p.Scores) != 13 {
				t.Fatal("unfinished", n)
			}
		}
		history, e := p.ProjectHistory(context.Background(), s)
		if e != nil || !history.Finished || history.ReplaySchemaVersion != 1 {
			t.Fatal(e, history)
		}
		view, e := p.BuildSpectatorView(context.Background(), s, 42)
		if e != nil {
			t.Fatal(e)
		}
		blob, _ := json.Marshal(view)
		for _, key := range []string{"randomSeed", "randomCounter", "gameStartTime", "roster"} {
			if strings.Contains(string(blob), key) {
				t.Fatal("private state leaked", key)
			}
		}
		frame, _ := json.Marshal(history.ReplayFrame)
		if strings.Contains(string(frame), "randomSeed") {
			t.Fatal("replay leaks seed")
		}
		progress, _ := p.Progress(context.Background(), s)
		if progress.Current != 13*n || progress.Total != 13*n {
			t.Fatal(progress)
		}
	}
}
func TestTiesShareRank(t *testing.T) {
	s := &State{Roster: map[string]*Player{}, PlayerOrder: []string{"a", "b", "c"}}
	for _, id := range s.PlayerOrder {
		s.Roster[id] = &Player{Scores: map[string]int{"chance": 10}}
	}
	s.Roster["c"].Scores["chance"] = 5
	r := finalResult(s)
	if !reflect.DeepEqual(r.WinnerIDs, []string{"a", "b"}) || r.Ranks["a"] != 1 || r.Ranks["b"] != 1 || r.Ranks["c"] != 3 {
		t.Fatal(r)
	}
}

package azul

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
)

var testTime = time.Date(2026, 12, 24, 7, 0, 0, 0, time.UTC)

func startTest(t *testing.T, n int, seed uint64) (*Plugin, *State) {
	t.Helper()
	p := &Plugin{}
	state, err := p.InitRoom(context.Background(), game.RoomConfig{RoomID: "azul-test", OwnerPlayerID: "1", MaxPlayers: n, RandomSeed: seed, RoundNo: 1})
	if err != nil {
		t.Fatal(err)
	}
	s := state.(*State)
	run := func(id, kind string, payload any) {
		t.Helper()
		_, err := p.ApplyCommand(context.Background(), s, contracts.RoomCommand{PlayerID: id, UserID: id, Type: kind, Payload: payload, SentAt: testTime})
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
	}
	for i := 1; i <= n; i++ {
		id := fmt.Sprint(i)
		run(id, "connect", map[string]any{})
		if i > 1 {
			run(id, "match_ready", map[string]any{"ready": true})
		}
	}
	run("1", "match_begin", map[string]any{})
	for i := 1; i <= n; i++ {
		run(fmt.Sprint(i), "game_ready", map[string]any{})
	}
	return p, s
}
func TestCompleteGamesConservationAndRecovery(t *testing.T) {
	for n := 2; n <= 4; n++ {
		for seed := uint64(1); seed <= 3; seed++ {
			t.Run(fmt.Sprintf("%d-%d", n, seed), func(t *testing.T) {
				p, s := startTest(t, n, seed)
				if len(s.Factories) != 2*n+1 {
					t.Fatal("wrong factory count")
				}
				for step := 0; s.Status != StatusEnd && step < 1000; step++ {
					if s.Status == StatusRoundResult {
						for _, human := range roundHumans(s) {
							if _, err := p.ApplyCommand(context.Background(), s, contracts.RoomCommand{PlayerID: human, Type: CommandNextRound, Payload: map[string]any{}, SentAt: testTime.Add(time.Duration(step+1) * time.Minute)}); err != nil {
								t.Fatal(err)
							}
						}
						continue
					}
					kind, id, payload := CommandNextRound, "1", any(map[string]any{})
					if s.Status == StatusDraft {
						kind, id = CommandTake, s.CurrentPlayer
						move, err := chooseMove(context.Background(), s, id)
						if err != nil {
							t.Fatal(err)
						}
						payload = move
					}
					_, err := p.ApplyCommand(context.Background(), s, contracts.RoomCommand{PlayerID: id, Type: kind, Payload: payload, SentAt: testTime.Add(time.Duration(step+1) * time.Minute)})
					if err != nil {
						t.Fatal(err)
					}
					if err = validateState(s); err != nil {
						t.Fatal(err)
					}
					if step%7 == 0 {
						encoded, err := p.EncodeState(context.Background(), s)
						if err != nil {
							t.Fatal(err)
						}
						restored, err := p.DecodeState(context.Background(), encoded)
						if err != nil {
							t.Fatal(err)
						}
						if !reflect.DeepEqual(s, restored) {
							t.Fatal("codec changed state")
						}
						s = restored.(*State)
					}
				}
				if s.Status != StatusEnd || s.Result == nil || len(s.Result.WinnerIDs) == 0 {
					t.Fatal("game did not finish")
				}
				for _, id := range s.PlayerOrder {
					if s.Result.Scores[id] != s.Roster[id].Board.Score || s.Result.Ranks[id] < 1 {
						t.Fatal("invalid result")
					}
				}
			})
		}
	}
}
func TestInvalidCommandsAreAtomic(t *testing.T) {
	p, s := startTest(t, 2, 42)
	before, _ := json.Marshal(s)
	for _, cmd := range []contracts.RoomCommand{
		{Type: CommandTake, PlayerID: "2", Payload: TakeTiles{0, s.Factories[0][0], 0}},
		{Type: CommandTake, PlayerID: "1", Payload: TakeTiles{99, 0, 0}},
		{Type: CommandTake, PlayerID: "1", Payload: TakeTiles{0, 9, 0}},
		{Type: CommandTake, PlayerID: "1", Payload: map[string]any{"source": 0, "row": 0}},
		{Type: CommandNextRound, PlayerID: "1", Payload: map[string]any{}},
		{Type: CommandTimeout, PlayerID: "1", Payload: map[string]any{"turnNumber": 0}},
	} {
		cmd.SentAt = testTime
		if _, err := p.ApplyCommand(context.Background(), s, cmd); err == nil {
			t.Fatalf("accepted invalid command: %+v", cmd)
		}
		after, _ := json.Marshal(s)
		if string(before) != string(after) {
			t.Fatal("invalid command changed state")
		}
	}
}
func TestScoringAndFloor(t *testing.T) {
	wall := [5][5]bool{}
	wall[2][1], wall[2][2], wall[2][3], wall[1][2] = true, true, true, true
	points, h, v := scoreTile(wall, 2, 2)
	if points != 5 || h != 3 || v != 2 {
		t.Fatal(points, h, v)
	}
	wall[1][2] = false
	points, _, _ = scoreTile(wall, 2, 2)
	if points != 3 {
		t.Fatal("single direction must not add isolated axis")
	}
	if floorPenalty(7) != 14 || floorPenalty(100) != 14 {
		t.Fatal("floor penalty must cap at 14")
	}
	b := emptyBoard()
	b.Score = 1
	b.Floor = []int{5, 0, 1, 2, 3, 4, 0}
	s := &State{Roster: map[string]*Player{"1": {Board: b}}, PlayerOrder: []string{"1"}, RoundResults: map[string]RoundResult{}}
	settleRound(s)
	if s.Roster["1"].Board.Score != 0 || len(s.Discard) != 6 {
		t.Fatal("floor score clamp or marker discard is incorrect")
	}
}
func TestPatternLinesAndMarker(t *testing.T) {
	s := &State{Status: StatusDraft, CurrentPlayer: "1", Roster: map[string]*Player{"1": {Board: emptyBoard()}, "2": {Board: emptyBoard()}}, PlayerOrder: []string{"1", "2"}, Factories: [][]int{{0, 0, 0, 1}}, Center: []int{}, FirstAvailable: true, NextStarter: "1"}
	if err := takeTiles(s, "1", TakeTiles{0, 0, 1}, false); err != nil {
		t.Fatal(err)
	}
	if s.Roster["1"].Board.Lines[1].Count != 2 || len(s.Roster["1"].Board.Floor) != 1 || !reflect.DeepEqual(s.Center, []int{1}) {
		t.Fatal("draft must take whole color, overflow and move remaining colors")
	}
	if err := takeTiles(s, "2", TakeTiles{-1, 1, -1}, false); err != nil {
		t.Fatal(err)
	}
	if s.NextStarter != "2" || s.FirstAvailable || s.RoundResults["2"].Penalty != 2 {
		t.Fatal("center marker must count in floor and choose starter")
	}
	b := emptyBoard()
	b.Lines[1] = PatternLine{Color: 2, Count: 1}
	s.Roster["1"].Board = b
	s.Factories = [][]int{{0}}
	s.Status = StatusDraft
	s.CurrentPlayer = "1"
	if _, ok := previewMove(s, "1", TakeTiles{0, 0, 1}); ok {
		t.Fatal("cannot mix a pattern line")
	}
	b.Lines[1] = PatternLine{Color: -1}
	b.Wall[1][wallColumn(1, 0)] = true
	s.Roster["1"].Board = b
	if _, ok := previewMove(s, "1", TakeTiles{0, 0, 1}); ok {
		t.Fatal("cannot duplicate wall color")
	}
}
func TestBonusAndSharedWinner(t *testing.T) {
	b := emptyBoard()
	for r := 0; r < 5; r++ {
		b.Wall[0][r] = true
		b.Wall[r][0] = true
		b.Wall[r][wallColumn(r, 0)] = true
	}
	bonus := wallBonus(b)
	if bonus.Rows != 1 || bonus.Columns != 1 || bonus.Colors != 1 || bonus.Total != 19 {
		t.Fatal(bonus)
	}
	s := &State{Round: 5, Roster: map[string]*Player{"1": {Board: b}, "2": {Board: b}}, PlayerOrder: []string{"1", "2"}}
	finish(s)
	if len(s.Result.WinnerIDs) != 2 || s.Result.Ranks["1"] != 1 || s.Result.Ranks["2"] != 1 {
		t.Fatal("ties must share victory")
	}
}
func TestPublicViewAndReplayGolden(t *testing.T) {
	p, s := startTest(t, 2, 2026)
	view, err := p.BuildPlayerView(context.Background(), s, game.ViewRequest{PlayerID: "1", MatchID: "match-1"})
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(view)
	for _, secret := range []string{"randomSeed", "randomCounter", "\"bag\"", "\"discard\""} {
		if strings.Contains(string(data), secret) {
			t.Fatal("private randomness leaked:", secret)
		}
	}
	if len(legalMoves(s, "1")) == 0 || len(legalMoves(s, "2")) != 0 {
		t.Fatal("legal moves belong to current player")
	}
	frame, _ := json.MarshalIndent(replayFrame(s), "", "  ")
	frame = append(frame, '\n')
	path := filepath.Join("testdata", "replay_frame_golden.json")
	if os.Getenv("UPDATE_AZUL_GOLDEN") == "1" {
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, frame, 0644); err != nil {
			t.Fatal(err)
		}
	}
	golden, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(frame) != string(golden) {
		t.Fatal("replay schema changed")
	}
	if versions := game.NewRegistry(Definition()).Versions(); len(versions) != 1 || versions[GameType] != EngineVersion {
		t.Fatal("production definition must isolate Azul")
	}
}

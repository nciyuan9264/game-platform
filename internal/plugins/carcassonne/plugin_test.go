package carcassonne

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
	"reflect"
	"strings"
	"testing"
	"time"
)

var testTime = time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

func startTest(t *testing.T, n int, seed uint64) (*Plugin, *State) {
	t.Helper()
	p := &Plugin{}
	v, e := p.InitRoom(context.Background(), game.RoomConfig{RoomID: "test", OwnerPlayerID: "1", MaxPlayers: n, RandomSeed: seed})
	if e != nil {
		t.Fatal(e)
	}
	s := v.(*State)
	run := func(id, kind string, payload any) {
		t.Helper()
		_, e = p.ApplyCommand(context.Background(), s, contracts.RoomCommand{PlayerID: id, UserID: id, Type: kind, Payload: payload, SentAt: testTime})
		if e != nil {
			t.Fatal(kind, e)
		}
	}
	for i := 1; i <= n; i++ {
		id := fmt.Sprint(i)
		run(id, "connect", nil)
		if i > 1 {
			run(id, "match_ready", map[string]any{"ready": true})
		}
	}
	run("1", "match_begin", nil)
	for _, id := range s.PlayerOrder {
		run(id, "game_ready", nil)
	}
	return p, s
}
func TestCompleteGamesConservationRecoveryAndPrivacy(t *testing.T) {
	for n := 2; n <= 5; n++ {
		for seed := uint64(1); seed <= 3; seed++ {
			t.Run(fmt.Sprintf("%d-%d", n, seed), func(t *testing.T) {
				p, s := startTest(t, n, seed)
				for step := 0; s.Status != StatusEnd && step < 300; step++ {
					id := s.CurrentPlayer
					kind := CommandNextTurn
					var payload any = map[string]any{"turnNumber": s.TurnNumber}
					if s.Status == StatusPlace {
						kind = CommandPlace
						m, e := choosePlacement(context.Background(), s, id)
						if e != nil {
							t.Fatal(e)
						}
						payload = m
					} else if s.Status == StatusClaim {
						kind = CommandClaim
						payload = chooseClaim(s, id)
					}
					_, e := p.ApplyCommand(context.Background(), s, contracts.RoomCommand{PlayerID: id, Type: kind, Payload: payload, SentAt: testTime.Add(time.Duration(step+1) * time.Second)})
					if e != nil {
						t.Fatal(step, e)
					}
					encoded, e := p.EncodeState(context.Background(), s)
					if e != nil {
						t.Fatal(e)
					}
					restored, e := p.DecodeState(context.Background(), encoded)
					if e != nil || !reflect.DeepEqual(s, restored) {
						t.Fatal("recovery changed state", e)
					}
					s = restored.(*State)
					v, e := p.BuildPlayerView(context.Background(), s, game.ViewRequest{PlayerID: id})
					if e != nil {
						t.Fatal(e)
					}
					view, _ := json.Marshal(v)
					for _, secret := range []string{"randomSeed", "randomCounter", "drawIndex", "\"deck\""} {
						if strings.Contains(string(view), secret) {
							t.Fatal("leaked", secret)
						}
					}
				}
				if s.Status != StatusEnd || len(s.Claims) > 0 || s.DrawIndex != 71 || len(s.Board)+len(s.Discard) != 72 {
					t.Fatal("game did not settle all tiles")
				}
				history, e := p.ProjectHistory(context.Background(), s)
				if e != nil || !history.Finished || len(history.Players) != n {
					t.Fatal(history, e)
				}
				for _, p := range s.Roster {
					if p.Supply != 7 {
						t.Fatal("meeples not returned")
					}
				}
			})
		}
	}
}
func TestRejectedCommandsDoNotMutate(t *testing.T) {
	p, s := startTest(t, 2, 42)
	m := legalMoves(s, "1")[0]
	bad := []contracts.RoomCommand{{Type: CommandPlace, PlayerID: "2", Payload: m}, {Type: CommandPlace, PlayerID: "1", Payload: Move{0, 0, 0, s.TurnNumber}}, {Type: CommandPlace, PlayerID: "1", Payload: Move{m.X, m.Y, m.Rot, s.TurnNumber - 1}}, {Type: CommandPlace, PlayerID: "1", Payload: map[string]any{"x": m.X, "rot": m.Rot, "turnNumber": s.TurnNumber}}, {Type: CommandClaim, PlayerID: "1", Payload: ClaimMove{"city:0", s.TurnNumber}}, {Type: CommandNextTurn, PlayerID: "1", Payload: map[string]any{"turnNumber": s.TurnNumber}}}
	before, _ := json.Marshal(s)
	for _, c := range bad {
		c.SentAt = testTime
		if _, e := p.ApplyCommand(context.Background(), s, c); e == nil {
			t.Fatal("accepted", c)
		}
		after, _ := json.Marshal(s)
		if string(before) != string(after) {
			t.Fatal("mutated")
		}
	}
}
func scoringState() *State {
	a, b := emptyPlayer(), emptyPlayer()
	a.PlayerID = "1"
	b.PlayerID = "2"
	return &State{Roster: map[string]*Player{"1": &a, "2": &b}, PlayerOrder: []string{"1", "2"}, Claims: []Claim{}, Awards: []Award{}}
}
func TestCompletedCityAndMajorityTies(t *testing.T) {
	s := scoringState()
	s.Board = []Tile{{0, 0, "E", 0}, {0, -1, "E", 2}}
	s.Claims = []Claim{{0, 0, "city:0", "1"}, {0, -1, "city:0", "2"}}
	s.Roster["1"].Supply = 6
	s.Roster["2"].Supply = 6
	settle(s, false)
	if s.Roster["1"].Score != 4 || s.Roster["2"].Score != 4 || len(s.Claims) != 0 {
		t.Fatal("ties must get full city score")
	}
	s = scoringState()
	s.Board = []Tile{{0, 0, "Q", 0}, {0, -1, "E", 2}, {1, 0, "E", 3}, {0, 1, "E", 0}}
	s.Claims = []Claim{{0, 0, "city:0", "1"}, {0, -1, "city:0", "1"}, {1, 0, "city:0", "2"}}
	s.Roster["1"].Supply = 5
	s.Roster["2"].Supply = 6
	settle(s, false)
	if s.Roster["1"].Score != 10 || s.Roster["2"].Score != 0 || s.Roster["2"].Supply != 7 {
		t.Fatal("majority or shield scoring", s.Roster)
	}
}
func TestFieldsSplitAndCityDeduplication(t *testing.T) {
	board := []Tile{{0, 0, "D", 0}, {0, -1, "E", 2}, {1, 0, "U", 1}}
	above := region(board, 0, 0, "field:0")
	below := region(board, 0, 0, "field:1")
	if fieldCities(board, above) != 1 || fieldCities(board, below) != 0 {
		t.Fatal("road must separate farms")
	}
	s := scoringState()
	s.Board = board
	s.Claims = []Claim{{0, 0, "field:0", "1"}, {1, 0, "field:0", "2"}}
	s.Roster["1"].Supply = 6
	s.Roster["2"].Supply = 6
	settle(s, false)
	if len(s.Claims) != 2 || s.Roster["1"].Score != 0 {
		t.Fatal("farm scored early")
	}
	settle(s, true)
	if s.Roster["1"].Score != 3 || s.Roster["2"].Score != 3 {
		t.Fatal("farm tie scoring", s.Roster)
	}
	board = []Tile{{0, 0, "E", 0}, {0, -1, "E", 2}, {-1, 0, "B", 0}, {-1, -1, "B", 0}}
	r := region(board, -1, 0, "field:0")
	if fieldCities(board, r) != 1 {
		t.Fatal("same completed city counted more than once", fieldCities(board, r))
	}
}
func TestRoadLoopCountsUniqueTiles(t *testing.T) {
	board := []Tile{{0, 0, "V", 1}, {1, 0, "V", 2}, {1, 1, "V", 3}, {0, 1, "V", 0}}
	r := region(board, 0, 0, "road:0")
	if !r.Complete || len(r.Tiles) != 4 {
		t.Fatal(r)
	}
}
func TestMonasteryAndUnfinishedFinalScoring(t *testing.T) {
	s := scoringState()
	s.Board = []Tile{{0, 0, "B", 0}, {0, -1, "E", 0}, {1, 0, "V", 0}}
	s.Claims = []Claim{{0, 0, "monastery:0", "1"}, {0, -1, "city:0", "2"}}
	s.Roster["1"].Supply = 6
	s.Roster["2"].Supply = 6
	settle(s, true)
	if s.Roster["1"].Score != 3 || s.Roster["2"].Score != 1 {
		t.Fatal("unfinished scores")
	}
}
func TestOccupiedRegionRejectsOwnAndOpponentMeeple(t *testing.T) {
	p, s := startTest(t, 2, 4)
	m := legalMoves(s, "1")[0]
	if _, e := p.ApplyCommand(context.Background(), s, contracts.RoomCommand{Type: CommandPlace, PlayerID: "1", Payload: m, SentAt: testTime}); e != nil {
		t.Fatal(e)
	}
	o := claimOptions(s, "1")[0]
	s.Claims = append(s.Claims, Claim{s.LastTile.X, s.LastTile.Y, o.Feature.ID, "2"})
	s.Roster["2"].Supply--
	before, _ := json.Marshal(s)
	if _, e := p.ApplyCommand(context.Background(), s, contracts.RoomCommand{Type: CommandClaim, PlayerID: "1", Payload: ClaimMove{o.Feature.ID, s.TurnNumber}, SentAt: testTime}); e == nil {
		t.Fatal("claimed occupied region")
	}
	after, _ := json.Marshal(s)
	if string(before) != string(after) {
		t.Fatal("mutated")
	}
	s.Claims[0].Owner = "1"
	s.Roster["2"].Supply++
	s.Roster["1"].Supply--
	if claimOptions(s, "1")[0].Available {
		t.Fatal("own meeple does not allow reuse")
	}
}
func TestTimeoutAndStaleTimer(t *testing.T) {
	p, s := startTest(t, 2, 1)
	deadline := s.TurnDeadline
	_, e := p.ApplyCommand(context.Background(), s, contracts.RoomCommand{Type: CommandTimeout, PlayerID: "1", Payload: map[string]any{"turnNumber": 1}, SentAt: deadline})
	if e != nil || s.Status != StatusScore {
		t.Fatal(e, s.Status)
	}
	old := cloneState(s)
	if _, e = p.ApplyCommand(context.Background(), s, contracts.RoomCommand{Type: CommandTimeout, PlayerID: "1", Payload: map[string]any{"turnNumber": 1}, SentAt: deadline}); e == nil || !reflect.DeepEqual(old, s) {
		t.Fatal("old timer accepted")
	}
}
func TestCatalogPortsAndCounts(t *testing.T) {
	n := 0
	for id, d := range Tiles {
		n += d.Count
		for rot := 0; rot < 4; rot++ {
			t1 := Tile{Type: id, Rot: rot}
			fs := features(t1)
			for side, e := range edges(t1) {
				for _, kind := range []string{"city", "road"} {
					count := 0
					for _, f := range fs {
						if f.Kind == kind && includes(f.Ports, side) {
							count++
						}
					}
					expected := 0
					if e == map[string]string{"city": "C", "road": "R"}[kind] {
						expected = 1
					}
					if count != expected {
						t.Fatal(id, rot, side, kind, count)
					}
				}
				for half := 0; half < 2; half++ {
					count := 0
					for _, f := range fs {
						if f.Kind == "field" && includes(f.Ports, side*2+half) {
							count++
						}
					}
					expected := 1
					if e == "C" {
						expected = 0
					}
					if count != expected {
						t.Fatal("field port coverage", id, rot, side, half, count)
					}
				}
			}
		}
	}
	if n != 72 || len(Tiles) != 24 {
		t.Fatal("wrong base set", n)
	}
}
func TestAIDoesNotReadDeck(t *testing.T) {
	_, s := startTest(t, 2, 2)
	a, e := choosePlacement(context.Background(), s, "1")
	if e != nil {
		t.Fatal(e)
	}
	other := cloneState(s)
	other.RandomSeed = 999
	other.RandomCounter = 899
	for i, j := 0, len(other.Deck)-1; i < j; i, j = i+1, j-1 {
		other.Deck[i], other.Deck[j] = other.Deck[j], other.Deck[i]
	}
	b, e := choosePlacement(context.Background(), other, "1")
	if e != nil || a != b {
		t.Fatal("AI consulted hidden deck", a, b, e)
	}
}

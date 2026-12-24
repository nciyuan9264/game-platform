package tickettoride

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

func setup(t *testing.T, n int, seed uint64) *State {
	t.Helper()
	p := &Plugin{}
	raw, e := p.InitRoom(context.Background(), game.RoomConfig{RoomID: "ttr", OwnerPlayerID: "p0", MaxPlayers: n, RandomSeed: seed})
	if e != nil {
		t.Fatal(e)
	}
	s := raw.(*State)
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("p%d", i)
		apply(t, s, id, "connect", nil)
		if i > 0 {
			apply(t, s, id, "match_ready", map[string]any{"ready": true})
		}
	}
	apply(t, s, "p0", "match_begin", nil)
	for _, id := range s.PlayerOrder {
		apply(t, s, id, "game_ready", nil)
	}
	return s
}
func apply(t *testing.T, s *State, id, kind string, payload any) {
	t.Helper()
	_, e := (&Plugin{}).ApplyCommand(context.Background(), s, contracts.RoomCommand{PlayerID: id, UserID: id, Type: kind, Payload: payload, SentAt: time.Date(2026, 12, 24, 1, 0, s.PhaseVersion, 0, time.UTC)})
	if e != nil {
		t.Fatalf("%s %s (%s): %v", id, kind, s.Status, e)
	}
}
func choose(t *testing.T, s *State) {
	t.Helper()
	id := s.CurrentPlayer
	cmd, e := chooseAction(context.Background(), decisionState(s, id), id)
	if e != nil {
		t.Fatal(e)
	}
	apply(t, s, id, cmd.Type, cmd.Payload)
}
func start(t *testing.T, s *State) {
	for s.Status == StatusInitial {
		choose(t, s)
	}
}
func TestCompleteGamesAndDeterministicRecovery(t *testing.T) {
	for n := 2; n <= 5; n++ {
		for seed := uint64(1); seed <= 12; seed++ {
			t.Run(fmt.Sprintf("%d/%d", n, seed), func(t *testing.T) {
				s := setup(t, n, seed)
				for steps := 0; s.Status != StatusEnd; steps++ {
					if steps > 1800 {
						t.Fatalf("AI stuck: %s turn %d", s.Status, s.TurnNumber)
					}
					before, _ := json.Marshal(s)
					decoded, e := (&Plugin{}).DecodeState(context.Background(), before)
					if e != nil {
						t.Fatal(e)
					}
					copy := decoded.(*State)
					choose(t, s)
					choose(t, copy)
					if !reflect.DeepEqual(s, copy) {
						t.Fatal("restored game diverged")
					}
				}
				if len(s.Result.WinnerIDs) == 0 {
					t.Fatal("missing winner")
				}
				if e := validateState(s); e != nil {
					t.Fatal(e)
				}
			})
		}
	}
}
func TestInvalidCommandsAreAtomicAndFenced(t *testing.T) {
	s := setup(t, 3, 42)
	start(t, s)
	before, _ := json.Marshal(s)
	turn, version := s.TurnNumber, s.PhaseVersion
	bad := []actionPayload{{TurnNumber: &turn, PhaseVersion: &version, RouteID: "unknown"}, {TurnNumber: &turn, PhaseVersion: &version, Index: ptr(-2)}, {TurnNumber: ptr(turn - 1), PhaseVersion: &version, Index: ptr(-1)}}
	for _, p := range bad {
		_, e := (&Plugin{}).ApplyCommand(context.Background(), s, contracts.RoomCommand{PlayerID: s.CurrentPlayer, Type: "game_claim_route", Payload: p, SentAt: time.Now()})
		if e == nil {
			t.Fatal("accepted invalid command")
		}
		after, _ := json.Marshal(s)
		if string(before) != string(after) {
			t.Fatal("invalid command mutated state")
		}
	}
}
func ptr(n int) *int { return &n }
func TestInitialTicketsAndPrivacy(t *testing.T) {
	s := setup(t, 5, 7)
	p := turnPayload(s)
	p.TicketIDs = s.PendingTickets[:1]
	before, _ := json.Marshal(s)
	if e := applyAction(s, s.CurrentPlayer, "game_keep_tickets", p); e == nil {
		t.Fatal("kept only one initial ticket")
	}
	after, _ := json.Marshal(s)
	if string(before) != string(after) {
		t.Fatal("bad keep mutated")
	}
	start(t, s)
	viewer := s.PlayerOrder[1]
	v, e := (&Plugin{}).BuildPlayerView(context.Background(), s, game.ViewRequest{PlayerID: viewer})
	if e != nil {
		t.Fatal(e)
	}
	root := v.(map[string]any)
	self := root["self"].(PrivatePlayer)
	if len(self.Tickets) < 2 {
		t.Fatal("own tickets hidden")
	}
	for _, key := range []string{"randomSeed", "deck", "initialOffers", "roster"} {
		if _, ok := root[key]; ok {
			t.Fatalf("leaked %s", key)
		}
	}
	public := roomView(s, "", "", 1, playerViews(s, nil))
	if _, ok := public["self"]; ok {
		t.Fatal("spectator saw hand")
	}
	ai := decisionState(s, viewer)
	if ai.RandomSeed != 0 || ai.InitialOffers != nil {
		t.Fatal("AI saw secrets")
	}
	for _, id := range s.PlayerOrder {
		if id != viewer && (ai.Roster[id].Hand != (Hand{}) || len(ai.Roster[id].Tickets) != 0) {
			t.Fatal("AI saw opponent cards")
		}
	}
}
func give(s *State, id string, c, n int) {
	for n > 0 {
		found := false
		for _, a := range []*[]int{&s.Deck, &s.Discard, &s.Market} {
			for i, v := range *a {
				if v == c {
					*a = append((*a)[:i], (*a)[i+1:]...)
					s.Roster[id].Hand[c]++
					n--
					found = true
					break
				}
			}
			if found {
				break
			}
		}
		if !found {
			panic("test card supply")
		}
	}
}
func TestFaceUpLocomotiveAndActionLock(t *testing.T) {
	s := setup(t, 2, 4)
	start(t, s)
	id := s.CurrentPlayer
	for len(s.Market) > 0 {
		s.Deck = append(s.Deck, s.Market[0])
		s.Market = s.Market[1:]
	}
	for _, c := range []int{0, 8, 1, 2, 3} {
		for i, v := range s.Deck {
			if v == c {
				s.Deck = append(s.Deck[:i], s.Deck[i+1:]...)
				s.Market = append(s.Market, c)
				break
			}
		}
	}
	p := turnPayload(s)
	p.Index = ptr(0)
	p.Color = "red"
	apply(t, s, id, "game_draw_train", p)
	if s.Status != StatusDraw || s.Draws != 1 {
		t.Fatal("first ordinary card did not lock draw")
	}
	p = turnPayload(s)
	p.Index = ptr(0)
	p.Color = "wild"
	if e := applyAction(s, id, "game_draw_train", p); e == nil {
		t.Fatal("second face-up locomotive accepted")
	}
	if e := applyAction(s, id, "game_draw_tickets", turnPayload(s)); e == nil {
		t.Fatal("changed action after draw")
	}
	p = turnPayload(s)
	p.Index = ptr(-1)
	apply(t, s, id, "game_draw_train", p)
	if s.CurrentPlayer == id || s.Draws != 0 {
		t.Fatal("turn did not finish")
	}
}
func TestRoutePaymentAndDoubleRoutes(t *testing.T) {
	for _, n := range []int{3, 4} {
		s := setup(t, n, 3)
		start(t, s)
		id := s.CurrentPlayer
		give(s, id, 0, 3)
		p := turnPayload(s)
		p.RouteID = "SLC-DEN-0"
		p.Color = "red"
		p.Wild = ptr(0)
		apply(t, s, id, "game_claim_route", p)
		if s.Roster[id].Trains != 42 || s.Roster[id].Score != 4 {
			t.Fatal("route payment")
		}
		peer := routes["SLC-DEN-1"]
		if routeAvailable(s, id, peer) {
			t.Fatal("same player can claim both double routes")
		}
		if routeAvailable(s, s.CurrentPlayer, peer) != (n >= 4) {
			t.Fatal("double-route player-count restriction")
		}
	}
}
func TestLongestTrailCanRepeatCityButNotEdge(t *testing.T) {
	s := &State{Claims: map[string]string{"LAX-PHX-0": "p", "PHX-SFE-0": "p", "DEN-SFE-0": "p", "PHX-DEN-0": "p", "LAX-LVE-0": "p"}}
	if got := longest(s, "p"); got != 15 {
		t.Fatalf("loop + tail = %d", got)
	}
	s.Claims["BOS-NYC-0"] = "p"
	if got := longest(s, "p"); got != 15 {
		t.Fatalf("disconnected branch included: %d", got)
	}
}
func TestFinalRoundIncludesTriggerPlayer(t *testing.T) {
	s := setup(t, 2, 2)
	start(t, s)
	s.FinalRemaining = 2
	s.FinalPlayer = s.CurrentPlayer
	id := s.CurrentPlayer
	p := turnPayload(s)
	p.Index = ptr(-1)
	apply(t, s, id, "game_draw_train", p)
	if s.CurrentPlayer == id {
		p = turnPayload(s)
		p.Index = ptr(-1)
		apply(t, s, id, "game_draw_train", p)
	}
	if s.FinalRemaining != 1 || s.Status == StatusEnd {
		t.Fatal("ended final round early")
	}
	id = s.CurrentPlayer
	p = turnPayload(s)
	p.Index = ptr(-1)
	apply(t, s, id, "game_draw_train", p)
	if s.Status != StatusEnd {
		p = turnPayload(s)
		p.Index = ptr(-1)
		apply(t, s, id, "game_draw_train", p)
	}
	if s.Status != StatusEnd {
		t.Fatal("final round did not end")
	}
}
func TestReplayGoldenAndNoHiddenCards(t *testing.T) {
	s := setup(t, 3, 42)
	start(t, s)
	frame := replayFrame(s)
	data, e := json.MarshalIndent(frame, "", "  ")
	if e != nil {
		t.Fatal(e)
	}
	data = append(data, '\n')
	path := "testdata/replay_frame_golden.json"
	if os.Getenv("UPDATE_TTR_GOLDEN") == "1" {
		os.MkdirAll("testdata", 0755)
		if e = os.WriteFile(path, data, 0644); e != nil {
			t.Fatal(e)
		}
	}
	gold, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	if string(data) != string(gold) {
		t.Fatal("replay schema changed")
	}
	if _, ok := frame["self"]; ok {
		t.Fatal("replay exposed private view")
	}
}

func TestPreviewFixtures(t *testing.T) {
	if os.Getenv("UPDATE_TTR_FIXTURES") != "1" {
		t.Skip("explicit fixture export")
	}
	s := setup(t, 5, 42)
	out := map[string]any{}
	capture := func(key string) {
		v, e := (&Plugin{}).BuildPlayerView(context.Background(), s, game.ViewRequest{PlayerID: "p0", Seq: int64(s.PhaseVersion), MatchID: "preview-tickettoride-r1", PlayerProfiles: map[string]game.PlayerProfile{"p0": {DisplayName: "铁路旅人"}, "p1": {DisplayName: "阿麦"}, "p2": {DisplayName: "栗子"}, "p3": {DisplayName: "小野"}, "p4": {DisplayName: "阿岚"}}})
		if e != nil {
			t.Fatal(e)
		}
		b, _ := json.Marshal(v)
		var copy any
		json.Unmarshal(b, &copy)
		out[key] = copy
	}
	capture("initial")
	start(t, s)
	for i := 0; i < 55 || s.CurrentPlayer != "p0" || s.Status != StatusTurn || len(legalRoutes(s, "p0")) == 0; i++ {
		choose(t, s)
	}
	capture("play")
	copy := cloneState(s)
	idx := 0
	for s.Market[idx] == 8 {
		idx++
	}
	p := turnPayload(s)
	p.Index = &idx
	p.Color = Colors[s.Market[idx]]
	apply(t, s, "p0", "game_draw_train", p)
	capture("draw")
	s = copy
	apply(t, s, "p0", "game_draw_tickets", turnPayload(s))
	capture("tickets")
	s = copy
	for s.Status != StatusEnd {
		choose(t, s)
	}
	capture("result")
	b, e := json.MarshalIndent(out, "", "  ")
	if e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 5; i++ {
		target := fmt.Sprintf("preview-peer-%d", i)
		if i == 0 {
			target = "preview-player"
		}
		b = []byte(strings.ReplaceAll(string(b), fmt.Sprintf("\"p%d\"", i), fmt.Sprintf("\"%s\"", target)))
	}
	if e = os.WriteFile("../../../../game-frontend/src/features/dev-preview/tickettoride-fixtures.json", append(b, '\n'), 0644); e != nil {
		t.Fatal(e)
	}
}

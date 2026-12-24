package catan

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
	"github.com/nciyuan9264/game-platform/internal/roomhostapp"
)

var testTime = time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

func testState(t *testing.T, seed uint64) *State {
	t.Helper()
	state, err := (&Plugin{}).InitRoom(context.Background(), game.RoomConfig{RoomID: "room", OwnerPlayerID: "p0", MaxPlayers: 3, RandomSeed: seed})
	if err != nil {
		t.Fatal(err)
	}
	s := state.(*State)
	for _, id := range []string{"p0", "p1", "p2"} {
		if err = connect(s, id, id); err != nil {
			t.Fatal(err)
		}
		s.Roster[id].Ready = true
	}
	s.GameStartTime = testTime
	startGame(s)
	return s
}
func apply(t *testing.T, s *State, id, kind string, payload any) {
	t.Helper()
	_, err := (&Plugin{}).ApplyCommand(context.Background(), s, contracts.RoomCommand{Type: kind, PlayerID: id, UserID: id, Payload: payload, SentAt: testTime.Add(time.Duration(s.TurnNumber) * time.Second)})
	if err != nil {
		t.Fatalf("%s %s phase %s: %v", id, kind, s.Status, err)
	}
}
func opening(t *testing.T, s *State) {
	t.Helper()
	for s.Status == StatusSettlement || s.Status == StatusRoad {
		choice, err := chooseAction(context.Background(), s, s.CurrentPlayer)
		if err != nil {
			t.Fatal(err)
		}
		apply(t, s, s.CurrentPlayer, choice.Type, choice.Payload)
	}
}
func grant(s *State, id string, resource, n int) {
	s.Bank[resource] -= n
	s.Roster[id].Resources[resource] += n
}
func grantCard(s *State, id string, card int) {
	for i, c := range s.Deck {
		if c == card {
			s.Deck = append(s.Deck[:i], s.Deck[i+1:]...)
			s.Roster[id].Development[card]++
			return
		}
	}
}
func TestTopologyAndCodec(t *testing.T) {
	for seed := uint64(1); seed <= 100; seed++ {
		s := testState(t, seed)
		if len(s.Board.Vertices) != 54 || len(s.Board.Edges) != 72 {
			t.Fatal("topology")
		}
		red := map[[2]int]bool{}
		for _, tile := range s.Board.Tiles {
			if tile.Number == 6 || tile.Number == 8 {
				for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {1, -1}, {-1, 1}} {
					if red[[2]int{tile.Q + d[0], tile.R + d[1]}] {
						t.Fatal("adjacent reds")
					}
				}
				red[[2]int{tile.Q, tile.R}] = true
			}
		}
		data, err := (&Plugin{}).EncodeState(context.Background(), s)
		if err != nil {
			t.Fatal(err)
		}
		out, err := (&Plugin{}).DecodeState(context.Background(), data)
		if err != nil || !reflect.DeepEqual(out, s) {
			t.Fatal("codec mismatch", err)
		}
	}
}
func TestOpeningSnakeAndResources(t *testing.T) {
	s := testState(t, 42)
	order := append([]string{}, s.PlayerOrder...)
	want := append(append([]string{}, order...), order[2], order[1], order[0])
	if !reflect.DeepEqual(s.SetupOrder, want) {
		t.Fatal(s.SetupOrder)
	}
	opening(t, s)
	if s.Status != StatusRoll || s.CurrentPlayer != order[0] {
		t.Fatal("opening phase")
	}
	for _, id := range order {
		roads, settlements, cities := pieces(s, id)
		if roads != 2 || settlements != 2 || cities != 0 {
			t.Fatalf("pieces %s: %d %d %d", id, roads, settlements, cities)
		}
		if s.Roster[id].Resources.Total() < 1 || s.Roster[id].Resources.Total() > 3 {
			t.Fatal("starting resources")
		}
	}
	if err := validateState(s); err != nil {
		t.Fatal(err)
	}
}
func TestInvalidCommandAndStaleTurnAreAtomic(t *testing.T) {
	s := testState(t, 3)
	before, _ := json.Marshal(s)
	p := turnPayload(s)
	target := 999
	p.Target = &target
	p.Building = "settlement"
	_, err := (&Plugin{}).ApplyCommand(context.Background(), s, contracts.RoomCommand{Type: "game_build", PlayerID: s.CurrentPlayer, Payload: p, SentAt: testTime})
	after, _ := json.Marshal(s)
	if err == nil || !bytes.Equal(before, after) {
		t.Fatal("invalid command modified state")
	}
	target = 0
	p.Target = &target
	*p.TurnNumber = 99
	_, err = (&Plugin{}).ApplyCommand(context.Background(), s, contracts.RoomCommand{Type: "game_build", PlayerID: s.CurrentPlayer, Payload: p, SentAt: testTime})
	if err == nil {
		t.Fatal("stale turn accepted")
	}
}
func TestTradeRequiresOneAtomicConfirmation(t *testing.T) {
	s := testState(t, 4)
	opening(t, s)
	s.Status = StatusAction
	a := s.CurrentPlayer
	b := s.PlayerOrder[1]
	grant(s, a, Wood, 4)
	grant(s, b, Ore, 3)
	give, want := Resources{1, 0, 0, 0, 0}, Resources{0, 0, 0, 0, 1}
	beforeA, beforeB := s.Roster[a].Resources, s.Roster[b].Resources
	if err := offerTrade(s, a, give, want); err != nil {
		t.Fatal(err)
	}
	number := s.Offer.ID
	if err := respondTrade(s, b, number, true); err != nil {
		t.Fatal(err)
	}
	if s.Roster[a].Resources != beforeA || s.Roster[b].Resources != beforeB {
		t.Fatal("offer reserved resources")
	}
	if err := confirmTrade(s, a, number, b); err != nil {
		t.Fatal(err)
	}
	if err := confirmTrade(s, a, number, b); err == nil {
		t.Fatal("trade executed twice")
	}
	if s.Roster[a].Resources[Wood] != beforeA[Wood]-1 || s.Roster[b].Resources[Ore] != beforeB[Ore]-1 {
		t.Fatal("balances")
	}
	if err := validateState(s); err != nil {
		t.Fatal(err)
	}
}
func TestSevenDiscardsAllBeforeRobber(t *testing.T) {
	s := testState(t, 5)
	opening(t, s)
	s.Status = StatusDiscard
	s.ResumePhase = StatusAction
	s.Discards = map[string]int{}
	for _, id := range s.PlayerOrder {
		grant(s, id, Wood, 3)
		grant(s, id, Brick, 3)
		if s.Roster[id].Resources.Total() > 7 {
			s.Discards[id] = s.Roster[id].Resources.Total() / 2
		}
	}
	if len(s.Discards) < 2 {
		t.Fatal("fixture")
	}
	version := s.PhaseVersion
	if err := moveRobber(s, s.CurrentPlayer, (s.Robber+1)%19); err == nil {
		t.Fatal("robber moved before discards")
	}
	for _, id := range s.PlayerOrder {
		if s.Discards[id] == 0 {
			continue
		}
		choice, err := chooseAction(context.Background(), s, id)
		if err != nil {
			t.Fatal(err)
		}
		apply(t, s, id, choice.Type, choice.Payload)
		if len(s.Discards) > 0 && s.PhaseVersion != version {
			t.Fatal("another player's discard invalidated task")
		}
	}
	if s.Status != StatusRobber {
		t.Fatal(s.Status)
	}
}
func TestPrivateViewsAndAIInput(t *testing.T) {
	s := testState(t, 8)
	opening(t, s)
	grantCard(s, "p1", VictoryPoint)
	view, err := (&Plugin{}).BuildPlayerView(context.Background(), s, game.ViewRequest{PlayerID: "p0"})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(view)
	for _, key := range []string{"randomSeed", "randomCounter", "newDevelopment\":{", "deck\":"} {
		if bytes.Contains(raw, []byte(key)) {
			t.Fatal("secret leaked", key)
		}
	}
	data := view.(map[string]any)["playerData"].(map[string]PublicPlayer)
	if data["p1"].Score != 2 {
		t.Fatal("opponent secret score disclosed")
	}
	ai := decisionState(s, "p0")
	if ai.RandomSeed != 0 || ai.Deck != nil || ai.Roster["p1"].Resources.Total() != 0 || ai.Roster["p1"].Development.Total() != 0 {
		t.Fatal("AI has secret information")
	}
	replay, err := (&Plugin{}).BuildReplaySnapshot(context.Background(), s, 1, 2, "game_discard", "p1", map[string]any{"resources": []int{5, 0, 0, 0, 0}})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = json.Marshal(replay)
	if bytes.Contains(raw, []byte("payloadJSON")) || bytes.Contains(raw, []byte("\"self\"")) {
		t.Fatal("replay leaked private data")
	}
}
func TestDevelopmentCooldownAndKnightBeforeRoll(t *testing.T) {
	s := testState(t, 9)
	opening(t, s)
	id := s.CurrentPlayer
	grantCard(s, id, Knight)
	if err := playDevelopment(s, id, Knight, Resources{}, -1); err != nil {
		t.Fatal(err)
	}
	if s.Status != StatusRobber || s.ResumePhase != StatusRoll || len(s.Discards) != 0 {
		t.Fatal("knight triggered discards or lost roll")
	}
	if err := playDevelopment(s, id, Knight, Resources{}, -1); err == nil {
		t.Fatal("second development allowed")
	}
}
func TestSingleGameEntrypoint(t *testing.T) {
	registry, err := roomhostapp.SingleGameRegistry(Definition())
	if err != nil || len(registry.Definitions()) != 1 {
		t.Fatal(err)
	}
	if err = roomhostapp.SelfTest(context.Background(), Definition()); err != nil {
		t.Fatal(err)
	}
}
func TestAICompletesGameAndReplayGolden(t *testing.T) {
	s := testState(t, 42)
	opening(t, s)
	initial := replayFrame(s)
	raw, err := json.MarshalIndent(initial, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	path := "testdata/replay_frame_golden.json"
	if os.Getenv("UPDATE_CATAN_GOLDEN") == "1" {
		if err = os.MkdirAll("testdata", 0755); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, append(raw, '\n'), 0644); err != nil {
			t.Fatal(err)
		}
	}
	golden, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(bytes.TrimSpace(golden), raw) {
		t.Fatal("replay golden mismatch", err)
	}
	for step := 0; step < 4000 && s.Status != StatusEnd; step++ {
		id := s.CurrentPlayer
		if s.Status == StatusDiscard {
			for _, player := range s.PlayerOrder {
				if s.Discards[player] > 0 {
					id = player
					break
				}
			}
		}
		choice, err := chooseAction(context.Background(), decisionState(s, id), id)
		if err != nil {
			t.Fatalf("step %d: %v", step, err)
		}
		apply(t, s, id, choice.Type, choice.Payload)
	}
	if s.Status != StatusEnd {
		t.Fatalf("AI did not finish: round %d", s.Round)
	}
	if err := validateState(s); err != nil {
		t.Fatal(err)
	}
}

func TestBrowserFixtures(t *testing.T) {
	frames := map[string]any{}
	capture := func(name string, s *State) {
		t.Helper()
		rename := map[string]string{"p0": "preview-player", "p1": "preview-rival", "p2": "preview-third"}
		mapped := func(id string) string {
			if v := rename[id]; v != "" {
				return v
			}
			return id
		}
		s = cloneState(s)
		roster := map[string]*Player{}
		for id, p := range s.Roster {
			p.PlayerID = mapped(id)
			p.UserID = mapped(p.UserID)
			roster[mapped(id)] = p
		}
		s.Roster = roster
		s.OwnerID = mapped(s.OwnerID)
		s.CurrentPlayer = mapped(s.CurrentPlayer)
		s.RoomID = "PREVIEW-CATAN"
		for i, id := range s.PlayerOrder {
			s.PlayerOrder[i] = mapped(id)
		}
		for i, id := range s.SetupOrder {
			s.SetupOrder[i] = mapped(id)
		}
		for i := range s.Board.Vertices {
			s.Board.Vertices[i].Owner = mapped(s.Board.Vertices[i].Owner)
		}
		for i := range s.Board.Edges {
			s.Board.Edges[i].Owner = mapped(s.Board.Edges[i].Owner)
		}
		s.LongestRoadOwner = mapped(s.LongestRoadOwner)
		s.LargestArmyOwner = mapped(s.LargestArmyOwner)
		discards := map[string]int{}
		for id, n := range s.Discards {
			discards[mapped(id)] = n
		}
		s.Discards = discards
		for i := range s.Log {
			s.Log[i].PlayerID = mapped(s.Log[i].PlayerID)
		}
		if s.Result != nil {
			r := s.Result
			scores, ranks, breakdown := map[string]int{}, map[string]int{}, map[string]Score{}
			for id, n := range r.Scores {
				scores[mapped(id)] = n
			}
			for id, n := range r.Ranks {
				ranks[mapped(id)] = n
			}
			for id, n := range r.Breakdown {
				breakdown[mapped(id)] = n
			}
			r.Scores = scores
			r.Ranks = ranks
			r.Breakdown = breakdown
			for i, id := range r.WinnerIDs {
				r.WinnerIDs[i] = mapped(id)
			}
		}
		view, err := (&Plugin{}).BuildPlayerView(context.Background(), s, game.ViewRequest{PlayerID: "preview-player", MatchID: "preview-catan-r1", Seq: 2, PlayerProfiles: map[string]game.PlayerProfile{"preview-player": {DisplayName: "预览玩家"}, "preview-rival": {DisplayName: "远山对手"}, "preview-third": {DisplayName: "海岛船员"}}})
		if err != nil {
			t.Fatal(err)
		}
		frames[name] = view
	}
	s := testState(t, 42)
	s.CurrentPlayer = "p0"
	capture("opening", s)
	s = testState(t, 42)
	opening(t, s)
	s.CurrentPlayer = "p0"
	s.Status = StatusRoll
	capture("roll", s)
	s.Status = StatusAction
	s.Dice = [2]int{2, 4}
	for resource, n := range (Resources{4, 3, 2, 3, 3}) {
		s.Bank[resource] += s.Roster["p0"].Resources[resource] - n
		s.Roster["p0"].Resources[resource] = n
	}
	capture("play", s)
	for card := 0; card < 5; card++ {
		grantCard(s, "p0", card)
	}
	capture("development", s)
	s.Status = StatusDiscard
	s.ResumePhase = StatusAction
	s.Discards = map[string]int{"p0": 7}
	capture("discard", s)
	s.Status = StatusRobber
	s.Discards = map[string]int{}
	capture("robber", s)
	s = testState(t, 42)
	opening(t, s)
	for step := 0; step < 4000 && s.Status != StatusEnd; step++ {
		id := s.CurrentPlayer
		if s.Status == StatusDiscard {
			for _, other := range s.PlayerOrder {
				if s.Discards[other] > 0 {
					id = other
					break
				}
			}
		}
		choice, err := chooseAction(context.Background(), decisionState(s, id), id)
		if err != nil {
			t.Fatal(err)
		}
		apply(t, s, id, choice.Type, choice.Payload)
	}
	if s.Result == nil {
		t.Fatal("fixture game did not finish")
	}
	capture("result", s)
	if path := os.Getenv("CATAN_BROWSER_FIXTURES"); path != "" {
		raw, err := json.MarshalIndent(frames, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, append(raw, '\n'), 0644); err != nil {
			t.Fatal(err)
		}
	}
}

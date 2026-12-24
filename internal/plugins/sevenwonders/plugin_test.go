package sevenwonders

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
	"os"
	"slices"
	"testing"
	"time"
)

var testTime = time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

func testState(t *testing.T, seed uint64) *State {
	t.Helper()
	p := &Plugin{}
	v, e := p.InitRoom(context.Background(), game.RoomConfig{RoomID: "test", OwnerPlayerID: "alice", MaxPlayers: 2, RandomSeed: seed})
	if e != nil {
		t.Fatal(e)
	}
	s := v.(*State)
	for _, id := range []string{"alice", "bob"} {
		testCommand(t, s, id, "connect", nil)
	}
	testCommand(t, s, "bob", "match_ready", map[string]any{"ready": true})
	testCommand(t, s, "alice", "match_begin", nil)
	testCommand(t, s, "alice", "game_ready", nil)
	testCommand(t, s, "bob", "game_ready", nil)
	return s
}
func testCommand(t *testing.T, s *State, id, kind string, payload any) {
	t.Helper()
	_, e := (&Plugin{}).ApplyCommand(context.Background(), s, contracts.RoomCommand{PlayerID: id, UserID: id, Type: kind, Payload: payload, SentAt: testTime})
	if e != nil {
		t.Fatal(kind, e)
	}
}
func TestCatalogAndSetup(t *testing.T) {
	if len(cards) != 73 || len(wonders) != 12 || len(tokens) != 10 {
		t.Fatal(len(cards), len(wonders), len(tokens))
	}
	s := testState(t, 42)
	for _, deck := range s.AgeDecks {
		if len(deck) != 20 || len(unique(deck)) != 20 {
			t.Fatal("twenty unique buildings per age")
		}
	}
	n := 0
	for _, id := range s.AgeDecks[2] {
		if cards[id].Kind == "purple" {
			n++
		}
	}
	if n != 3 {
		t.Fatal("three guilds")
	}
	for _, id := range s.PlayerOrder {
		if s.Roster[id].Board.Coins != 7 {
			t.Fatal("initial coins")
		}
	}
	if len(s.ProgressTokens) != 5 || len(s.HiddenTokens) != 5 {
		t.Fatal("progress setup")
	}
	for i := 0; i < 8; i++ {
		testCommand(t, s, s.CurrentPlayer, CommandDraft, Decision{TurnNumber: s.TurnNumber, WonderID: s.DraftPool[0]})
	}
	for _, id := range s.PlayerOrder {
		if len(s.Roster[id].Board.Wonders) != 4 {
			t.Fatal("four wonders each")
		}
	}
	if s.Age != 1 || s.Status != StatusPlaying || len(s.Board) != 20 {
		t.Fatal("age one")
	}
}
func TestInvalidCommandsAreAtomic(t *testing.T) {
	s := testState(t, 42)
	p := &Plugin{}
	before, _ := p.EncodeState(context.Background(), s)
	for _, cmd := range []contracts.RoomCommand{{Type: CommandDraft, PlayerID: other(s, s.CurrentPlayer), Payload: Decision{TurnNumber: s.TurnNumber, WonderID: s.DraftPool[0]}}, {Type: CommandDraft, PlayerID: s.CurrentPlayer, Payload: Decision{TurnNumber: s.TurnNumber - 1, WonderID: s.DraftPool[0]}}, {Type: CommandDraft, PlayerID: s.CurrentPlayer, Payload: Decision{TurnNumber: s.TurnNumber, WonderID: "unknown"}}, {Type: CommandTimeout, PlayerID: s.CurrentPlayer, Payload: map[string]any{"turnNumber": s.TurnNumber}, SentAt: testTime}} {
		if _, e := p.ApplyCommand(context.Background(), s, cmd); e == nil {
			t.Fatal("accepted invalid command")
		}
		after, _ := p.EncodeState(context.Background(), s)
		if !bytes.Equal(before, after) {
			t.Fatal("failed command mutated state")
		}
	}
	for _, cfg := range []game.RoomConfig{{RoomID: "bad", OwnerPlayerID: "a", MaxPlayers: 2}, {RoomID: "bad", OwnerPlayerID: "a", MaxPlayers: 3, RandomSeed: 1}} {
		if _, e := p.InitRoom(context.Background(), cfg); e == nil {
			t.Fatal("invalid config")
		}
	}
}
func TestRecoveryAndCompleteGames(t *testing.T) {
	ctx := context.Background()
	p := &Plugin{}
	for seed := uint64(1); seed <= 50; seed++ {
		s := testState(t, seed)
		for step := 0; step < 200 && s.Status != StatusEnd; step++ {
			v, k, e := chooseMove(ctx, s, s.CurrentPlayer)
			if e != nil {
				t.Fatal(seed, e)
			}
			encoded, e := p.EncodeState(ctx, s)
			if e != nil {
				t.Fatal(e)
			}
			copy, e := p.DecodeState(ctx, encoded)
			if e != nil {
				t.Fatal(e)
			}
			actor := s.CurrentPlayer
			cmd := contracts.RoomCommand{PlayerID: actor, UserID: actor, Type: k, Payload: v, SentAt: testTime.Add(time.Duration(step) * time.Second)}
			if _, e = p.ApplyCommand(ctx, s, cmd); e != nil {
				t.Fatal(seed, step, e)
			}
			if _, e = p.ApplyCommand(ctx, copy, cmd); e != nil {
				t.Fatal(e)
			}
			a, _ := p.EncodeState(ctx, s)
			b, _ := p.EncodeState(ctx, copy)
			if !bytes.Equal(a, b) {
				t.Fatal("recovery diverged")
			}
		}
		if s.Status != StatusEnd || s.Result == nil || len(s.Result.WinnerIDs) == 0 {
			t.Fatal(seed, "game did not finish")
		}
		h, e := p.ProjectHistory(ctx, s)
		if e != nil || !h.Finished || h.ReplaySchemaVersion != 1 {
			t.Fatal("history", e)
		}
		for _, id := range s.PlayerOrder {
			if s.Roster[id].Board.Score != s.Roster[id].Board.Breakdown.Total {
				t.Fatal("score totals")
			}
		}
	}
}
func TestPrivateViews(t *testing.T) {
	s := testState(t, 42)
	for i := 0; i < 8; i++ {
		testCommand(t, s, s.CurrentPlayer, CommandDraft, Decision{TurnNumber: s.TurnNumber, WonderID: s.DraftPool[0]})
	}
	view, e := (&Plugin{}).BuildPlayerView(context.Background(), s, game.ViewRequest{PlayerID: s.CurrentPlayer})
	if e != nil {
		t.Fatal(e)
	}
	b, _ := json.Marshal(view)
	for _, key := range []string{"randomSeed", "randomCounter", "ageDecks", "hiddenTokens", "draftDeck"} {
		if bytes.Contains(b, []byte(key)) {
			t.Fatal("private key leaked", key)
		}
	}
	for _, slot := range s.Board {
		if !slot.FaceUp && bytes.Contains(b, []byte(`"cardID":"`+slot.CardID+`"`)) {
			t.Fatal("hidden card leaked")
		}
	}
	spectator, _ := (&Plugin{}).BuildSpectatorView(context.Background(), s, 1)
	data, _ := json.Marshal(spectator)
	if bytes.Contains(data, []byte(`"legalMoves":[{`)) {
		t.Fatal("spectator received legal moves")
	}
}
func TestQuoteOptimalAndEconomy(t *testing.T) {
	s := testState(t, 42)
	s.Roster["alice"].Board.Cards = []string{"caravansery", "forum", "stone-reserve"}
	s.Roster["bob"].Board.Cards = []string{"shelf-quarry", "lumber-yard"}
	q := quote(s, "alice", Resources{1, 2, 0, 1, 0}, 1, "", "blue")
	if q.Total != 3 {
		t.Fatal("optimal wildcard allocation", q)
	}
	s.Roster["alice"].Board.Tokens = []string{"masonry"}
	q = quote(s, "alice", Resources{1, 2, 0, 1, 0}, 1, "", "blue")
	if q.Total != 1 {
		t.Fatal("rebate", q)
	}
	s.Roster["bob"].Board.Tokens = []string{"economy"}
	a, b := s.Roster["alice"].Board.Coins, s.Roster["bob"].Board.Coins
	pay(s, "alice", Quote{Total: 5, Fixed: 2, Trade: 3})
	if s.Roster["alice"].Board.Coins != a-5 || s.Roster["bob"].Board.Coins != b+3 {
		t.Fatal("economy counted fixed cost")
	}
}
func TestSupremacyAndCivilTies(t *testing.T) {
	s := testState(t, 42)
	s.Military = 7
	advanceMilitary(s, "alice", 2)
	if s.Result == nil || s.Result.Reason != "military" || s.Result.WinnerIDs[0] != "alice" {
		t.Fatal("military supremacy")
	}
	s = testState(t, 42)
	s.Roster["alice"].Board.Cards = []string{"workshop", "apothecary", "scriptorium", "pharmacist", "academy", "university"}
	finish(s, "science", "alice")
	if len(unique(science(s.Roster["alice"].Board))) != 6 || s.Result.Reason != "science" {
		t.Fatal("science symbols")
	}
	s = testState(t, 42)
	finish(s, "civil", "")
	if len(s.Result.WinnerIDs) != 2 {
		t.Fatal("shared victory")
	}
	s = testState(t, 42)
	s.Roster["alice"].Board.Cards = []string{"theater"}
	s.Roster["bob"].Board.Coins = 16
	finish(s, "civil", "")
	if s.Result.Scores["alice"] != s.Result.Scores["bob"] || !slices.Equal(s.Result.WinnerIDs, []string{"alice"}) {
		t.Fatal("blue tie breaker")
	}
}
func TestReplayGoldenAndDefinition(t *testing.T) {
	s := testState(t, 42)
	b, e := json.MarshalIndent(replayFrame(s), "", "  ")
	if e != nil {
		t.Fatal(e)
	}
	path := "testdata/replay_frame_golden.json"
	if os.Getenv("UPDATE_SEVENWONDERS_GOLDEN") == "1" {
		if e = os.MkdirAll("testdata", 0755); e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(path, append(b, '\n'), 0644); e != nil {
			t.Fatal(e)
		}
	}
	gold, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(bytes.TrimSpace(gold), b) {
		t.Fatal("replay schema changed")
	}
	d := Definition()
	r := game.NewRegistry(d)
	if len(r.Versions()) != 1 || r.Versions()[GameType] != EngineVersion {
		t.Fatal("isolated engine registry")
	}
	decoded, e := d.LegacyReplay.DecodeReplayState(context.Background(), nil, nil, mustState(t, s), nil)
	if e != nil || decoded == nil {
		t.Fatal(e)
	}
}
func mustState(t *testing.T, s *State) []byte {
	t.Helper()
	b, e := (&Plugin{}).EncodeState(context.Background(), s)
	if e != nil {
		t.Fatal(e)
	}
	return b
}

func playingState(t *testing.T) *State {
	t.Helper()
	s := testState(t, 42)
	for i := 0; i < 8; i++ {
		testCommand(t, s, s.CurrentPlayer, CommandDraft, Decision{TurnNumber: s.TurnNumber, WonderID: s.DraftPool[0]})
	}
	s.CurrentPlayer = "alice"
	s.Roster["alice"].Board.Coins = 100
	return s
}
func foundation(s *State) string {
	for _, slot := range s.Board {
		if accessible(s, slot) {
			return slot.CardID
		}
	}
	return ""
}
func TestSpecialWondersAndExtraTurns(t *testing.T) {
	s := playingState(t)
	s.Roster["alice"].Board.Wonders = []string{"artemis"}
	before := s.Roster["alice"].Board.Coins
	testCommand(t, s, "alice", CommandPlay, Decision{TurnNumber: s.TurnNumber, Mode: "wonder", CardID: foundation(s), WonderID: "artemis"})
	if s.CurrentPlayer != "alice" || s.Roster["alice"].Board.Coins != before-8+12 {
		t.Fatal("Artemis extra turn and bank cost")
	}
	s = playingState(t)
	s.Roster["alice"].Board.Wonders = []string{"great-library"}
	testCommand(t, s, "alice", CommandPlay, Decision{TurnNumber: s.TurnNumber, Mode: "wonder", CardID: foundation(s), WonderID: "great-library"})
	if s.Status != StatusProgress || len(s.Pending) != 3 {
		t.Fatal("Great Library must offer three box tokens")
	}
	chosen := s.Pending[0]
	testCommand(t, s, "alice", CommandProgress, Decision{TurnNumber: s.TurnNumber, TokenID: chosen})
	if !slices.Contains(s.Roster["alice"].Board.Tokens, chosen) || slices.Contains(s.HiddenTokens, chosen) {
		t.Fatal("library token ownership")
	}
	for _, w := range []string{"zeus", "circus-maximus"} {
		s = playingState(t)
		s.Roster["alice"].Board.Wonders = []string{w}
		target := "lumber-yard"
		if w == "circus-maximus" {
			target = "glassworks"
		}
		s.Roster["bob"].Board.Cards = []string{target}
		testCommand(t, s, "alice", CommandPlay, Decision{TurnNumber: s.TurnNumber, Mode: "wonder", CardID: foundation(s), WonderID: w})
		if s.Status != StatusResolve || !slices.Contains(s.Pending, target) {
			t.Fatal("destruction target")
		}
		testCommand(t, s, "alice", CommandResolve, Decision{TurnNumber: s.TurnNumber, CardID: target})
		if slices.Contains(s.Roster["bob"].Board.Cards, target) || !slices.Contains(s.Discard, target) {
			t.Fatal("destroyed building not in discard")
		}
	}
	s = playingState(t)
	s.Roster["alice"].Board.Wonders = []string{"mausoleum"}
	s.Discard = []string{"theater"}
	testCommand(t, s, "alice", CommandPlay, Decision{TurnNumber: s.TurnNumber, Mode: "wonder", CardID: foundation(s), WonderID: "mausoleum"})
	if s.Status != StatusResolve {
		t.Fatal("mausoleum requires decision")
	}
	coins := s.Roster["alice"].Board.Coins
	testCommand(t, s, "alice", CommandResolve, Decision{TurnNumber: s.TurnNumber, CardID: "theater"})
	if !slices.Contains(s.Roster["alice"].Board.Cards, "theater") || s.Roster["alice"].Board.Coins != coins || len(s.Discard) != 0 {
		t.Fatal("mausoleum free construction")
	}
}
func TestSciencePairAndAgeThreeOverlap(t *testing.T) {
	s := playingState(t)
	dealAge(s, 3)
	if s.Board[9].X != 3 || s.Board[10].X != 7 {
		t.Fatal("Age III separated middle positions")
	}
	for i := 5; i <= 8; i++ {
		if len(s.Board[i].Covers) != 1 {
			t.Fatal("Age III four cards each covered by one middle card")
		}
	}
	s = playingState(t)
	s.Roster["alice"].Board.Cards = []string{"scriptorium"}
	s.Board[19].CardID = "library"
	testCommand(t, s, "alice", CommandPlay, Decision{TurnNumber: s.TurnNumber, Mode: "build", CardID: "library"})
	if s.Status != StatusProgress || s.CurrentPlayer != "alice" {
		t.Fatal("science pair requires token decision before turn advances")
	}
	testCommand(t, s, "alice", CommandProgress, Decision{TurnNumber: s.TurnNumber, TokenID: s.Pending[0]})
	if s.Status != StatusPlaying || s.CurrentPlayer != "bob" {
		t.Fatal("token selection advances turn")
	}
}

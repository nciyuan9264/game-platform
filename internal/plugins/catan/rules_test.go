package catan

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
)

func clearBuildings(s *State) {
	for i := range s.Board.Vertices {
		s.Board.Vertices[i].Owner = ""
		s.Board.Vertices[i].Level = 0
	}
	for i := range s.Board.Edges {
		s.Board.Edges[i].Owner = ""
	}
}
func TestResourceShortageIsPerResourceNotSeatOrder(t *testing.T) {
	s := testState(t, 11)
	clearBuildings(s)
	tile := s.Board.Tiles[0]
	s.Board.Tiles[0].Resource = Wood
	s.Board.Tiles[0].Number = 6
	s.Robber = 18
	for i := 1; i < 19; i++ {
		s.Board.Tiles[i].Number = 5
	}
	s.Board.Vertices[tile.Vertices[0]].Owner = "p0"
	s.Board.Vertices[tile.Vertices[0]].Level = 2
	grant(s, "p2", Wood, 18)
	produce(s, 6)
	if s.Roster["p0"].Resources[Wood] != 1 || s.Bank[Wood] != 0 {
		t.Fatal("single beneficiary should get remaining stock")
	}
	s = testState(t, 11)
	clearBuildings(s)
	tile = s.Board.Tiles[0]
	s.Board.Tiles[0].Resource = Wood
	s.Board.Tiles[0].Number = 6
	s.Robber = 18
	for i := 1; i < 19; i++ {
		s.Board.Tiles[i].Number = 5
	}
	for i, id := range []string{"p0", "p1"} {
		s.Board.Vertices[tile.Vertices[i*2]].Owner = id
		s.Board.Vertices[tile.Vertices[i*2]].Level = 1
	}
	grant(s, "p2", Wood, 18)
	produce(s, 6)
	if s.Roster["p0"].Resources[Wood] != 0 || s.Roster["p1"].Resources[Wood] != 0 || s.Bank[Wood] != 1 {
		t.Fatal("multiple beneficiaries must receive none when bank is short")
	}
}
func TestLongestRoadStopsAtOpponentAndRetainsTie(t *testing.T) {
	s := testState(t, 12)
	clearBuildings(s)
	tile := s.Board.Tiles[9]
	for i := 0; i < 5; i++ {
		a, b := tile.Vertices[i], tile.Vertices[(i+1)%6]
		for n, e := range s.Board.Edges {
			if e.A == a && e.B == b || e.A == b && e.B == a {
				s.Board.Edges[n].Owner = "p0"
			}
		}
	}
	if roadLength(s, "p0") != 5 {
		t.Fatal("five segment trail")
	}
	updateAchievements(s)
	if s.LongestRoadOwner != "p0" {
		t.Fatal("longest road not awarded")
	}
	v := &s.Board.Vertices[tile.Vertices[2]]
	v.Owner = "p1"
	v.Level = 1
	if roadLength(s, "p0") >= 5 {
		t.Fatal("opponent did not split road")
	}
	updateAchievements(s)
	if s.LongestRoadOwner != "" {
		t.Fatal("short road retained award")
	}
	if achievementHolder(s, "p0", 5, func(string) int { return 5 }) != "p0" {
		t.Fatal("holder lost tie")
	}
	if achievementHolder(s, "", 5, func(string) int { return 5 }) != "" {
		t.Fatal("tied challengers got award")
	}
}
func TestPortRequiresBuildingAndBankTradeIsConserved(t *testing.T) {
	s := testState(t, 13)
	clearBuildings(s)
	port := s.Board.Ports[0]
	resource := port.Resource
	if resource < 0 {
		resource = Wood
	}
	if portRatio(s, "p0", resource) != 4 {
		t.Fatal("port without building")
	}
	for i, e := range s.Board.Edges {
		if e.A == port.A && e.B == port.B || e.A == port.B && e.B == port.A {
			s.Board.Edges[i].Owner = "p0"
		}
	}
	if portRatio(s, "p0", resource) != 4 {
		t.Fatal("road granted port")
	}
	s.Board.Vertices[port.A].Owner = "p0"
	s.Board.Vertices[port.A].Level = 1
	ratio := portRatio(s, "p0", resource)
	if ratio != port.Ratio {
		t.Fatal("building did not grant port")
	}
	s.Status = StatusAction
	s.CurrentPlayer = "p0"
	give, want := Resources{}, Resources{}
	give[resource] = ratio
	want[(resource+1)%5] = 1
	grant(s, "p0", resource, ratio)
	if err := bankTrade(s, "p0", give, want); err != nil {
		t.Fatal(err)
	}
	if err := validateState(s); err != nil {
		t.Fatal(err)
	}
}
func TestNewCardsCannotBePlayedAndPlentyCanRepeat(t *testing.T) {
	s := testState(t, 14)
	opening(t, s)
	id := s.CurrentPlayer
	grantCard(s, id, Knight)
	s.Roster[id].Development[Knight]--
	s.Roster[id].NewDevelopment[Knight]++
	if err := playDevelopment(s, id, Knight, Resources{}, -1); err == nil {
		t.Fatal("new knight played")
	}
	grantCard(s, id, Plenty)
	before := s.Roster[id].Resources[Ore]
	if err := playDevelopment(s, id, Plenty, Resources{0, 0, 0, 0, 2}, -1); err != nil {
		t.Fatal(err)
	}
	if s.Roster[id].Resources[Ore] != before+2 {
		t.Fatal("same-resource plenty")
	}
	if err := validateState(s); err != nil {
		t.Fatal(err)
	}
}
func TestVictoryWaitsForOwnTurnAndIncludesNewVictoryCards(t *testing.T) {
	s := testState(t, 15)
	opening(t, s)
	id := s.PlayerOrder[1]
	s.CurrentPlayer = s.PlayerOrder[0]
	for n := 0; n < 5; n++ {
		grantCard(s, id, VictoryPoint)
	}
	s.Roster[id].NewDevelopment[VictoryPoint] = 1
	s.Roster[id].Development[VictoryPoint]--
	s.LongestRoadOwner = id
	s.LargestArmyOwner = id
	finishIfWon(s)
	if s.Result != nil {
		t.Fatal("opponent won off turn")
	}
	s.CurrentPlayer = id
	s.Status = StatusRoll
	finishIfWon(s)
	if s.Result == nil || s.Result.WinnerIDs[0] != id || s.Result.Scores[id] != 11 {
		t.Fatal("own turn victory ignored")
	}
}
func TestTimeoutRejectsBrowserAndOldPhase(t *testing.T) {
	s := testState(t, 16)
	opening(t, s)
	s.TurnDeadline = testTime
	payload := turnPayload(s)
	before, _ := json.Marshal(s)
	_, err := (&Plugin{}).ApplyCommand(context.Background(), s, contracts.RoomCommand{Type: "turn_timeout", PlayerID: s.CurrentPlayer, SentAt: testTime.Add(time.Second), Payload: payload, ConnectionRef: contracts.ConnectionRef{GatewayNode: "browser", SessionID: "session"}})
	after, _ := json.Marshal(s)
	if err == nil || !bytes.Equal(before, after) {
		t.Fatal("browser invoked reserved timeout")
	}
	*payload.PhaseVersion = 999
	_, err = (&Plugin{}).ApplyCommand(context.Background(), s, contracts.RoomCommand{Type: "turn_timeout", PlayerID: s.CurrentPlayer, SentAt: testTime.Add(time.Second), Payload: payload})
	if err == nil {
		t.Fatal("stale timeout accepted")
	}
}
func TestSpectatorAndPublicReplayContainNoHands(t *testing.T) {
	s := testState(t, 17)
	opening(t, s)
	view, err := (&Plugin{}).BuildSpectatorView(context.Background(), s, 4)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(view)
	for _, token := range []string{"\"self\"", "\"resources\"", "\"development\"", "randomSeed"} {
		if bytes.Contains(raw, []byte(token)) {
			t.Fatal("spectator secret", token)
		}
	}
	request := game.ViewRequest{PlayerID: "p0", Seq: 4}
	if _, err = (&Plugin{}).BuildPlayerView(context.Background(), s, request); err != nil {
		t.Fatal(err)
	}
}
func TestResourceVectorsHaveExactLength(t *testing.T) {
	for _, payload := range []string{`{"turnNumber":1,"phaseVersion":1,"resources":[1]}`, `{"turnNumber":1,"phaseVersion":1,"give":[1,0,0,0,0,3]}`, `{"turnNumber":1,"phaseVersion":1,"want":[-1,0,0,0,0]}`} {
		var action actionPayload
		if err := decode([]byte(payload), &action); err == nil {
			t.Fatal("invalid vector accepted", payload)
		}
	}
}
func TestInitializationIsDeterministic(t *testing.T) {
	for seed := uint64(1); seed <= 50; seed++ {
		a := testState(t, seed)
		b := testState(t, seed)
		first, _ := json.Marshal(a)
		second, _ := json.Marshal(b)
		if !bytes.Equal(first, second) {
			t.Fatalf("initialization differs for seed %d", seed)
		}
	}
}
func TestActionTimeoutEndsTurnWithoutSpendingResources(t *testing.T) {
	s := testState(t, 18)
	opening(t, s)
	s.Status = StatusAction
	s.TurnDeadline = testTime
	id := s.CurrentPlayer
	before := s.Roster[id].Resources
	turn := s.TurnNumber
	_, err := (&Plugin{}).ApplyCommand(context.Background(), s, contracts.RoomCommand{Type: "turn_timeout", PlayerID: id, Payload: turnPayload(s), SentAt: testTime.Add(time.Second)})
	if err != nil {
		t.Fatal(err)
	}
	if s.CurrentPlayer == id || s.TurnNumber != turn+1 || s.Roster[id].Resources != before {
		t.Fatal("timeout did not end turn fairly")
	}
}
func TestFourPlayersOpenAndCompleteAGame(t *testing.T) {
	state, err := (&Plugin{}).InitRoom(context.Background(), game.RoomConfig{RoomID: "four", OwnerPlayerID: "p0", MaxPlayers: 4, RandomSeed: 9})
	if err != nil {
		t.Fatal(err)
	}
	s := state.(*State)
	for _, id := range []string{"p0", "p1", "p2", "p3"} {
		if err = connect(s, id, id); err != nil {
			t.Fatal(err)
		}
		s.Roster[id].Ready = true
	}
	s.GameStartTime = testTime
	startGame(s)
	opening(t, s)
	for _, id := range s.PlayerOrder {
		r, v, c := pieces(s, id)
		if r != 2 || v != 2 || c != 0 {
			t.Fatal("four-player opening")
		}
	}
	for n := 0; n < 6000 && s.Status != StatusEnd; n++ {
		id := s.CurrentPlayer
		if s.Status == StatusDiscard {
			for _, p := range s.PlayerOrder {
				if s.Discards[p] > 0 {
					id = p
					break
				}
			}
		}
		command, e := chooseAction(context.Background(), decisionState(s, id), id)
		if e != nil {
			t.Fatal(e)
		}
		apply(t, s, id, command.Type, command.Payload)
	}
	if s.Result == nil {
		t.Fatalf("four-player AI did not finish in %d rounds", s.Round)
	}
}

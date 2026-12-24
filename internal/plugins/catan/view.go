package catan

import (
	"context"
	"errors"
	"time"

	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
)

type PublicPlayer struct {
	Score            int `json:"score"`
	ResourceCount    int `json:"resourceCount"`
	DevelopmentCount int `json:"developmentCount"`
	Knights          int `json:"knights"`
	Roads            int `json:"roads"`
	Settlements      int `json:"settlements"`
	Cities           int `json:"cities"`
}
type PrivatePlayer struct {
	Resources       Resources `json:"resources"`
	Development     Resources `json:"development"`
	NewDevelopment  Resources `json:"newDevelopment"`
	UsedDevelopment bool      `json:"usedDevelopment"`
	Score           Score     `json:"score"`
}

func playerViews(s *State, profiles map[string]game.PlayerProfile) map[string]any {
	out := map[string]any{}
	for _, id := range s.PlayerOrder {
		p := s.Roster[id]
		profile := profiles[id]
		name := profile.DisplayName
		if p.AI {
			name = p.DisplayName
		}
		if name == "" {
			name = "玩家 " + id
		}
		out[id] = map[string]any{"userID": p.UserID, "playerID": id, "displayName": name, "avatar": profile.Avatar, "online": p.Online, "ready": p.Ready, "ai": p.AI, "seatIndex": p.SeatIndex}
	}
	return out
}
func publicPlayerData(s *State) map[string]PublicPlayer {
	out := map[string]PublicPlayer{}
	for _, id := range s.PlayerOrder {
		p := s.Roster[id]
		roads, settlements, cities := pieces(s, id)
		out[id] = PublicPlayer{Score: playerScore(s, id, false).Total, ResourceCount: p.Resources.Total(), DevelopmentCount: p.Development.Total() + p.NewDevelopment.Total(), Knights: p.Knights, Roads: roads, Settlements: settlements, Cities: cities}
	}
	return out
}
func deadline(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t.UTC().Format(time.RFC3339Nano)
}
func roomData(s *State, players map[string]any, id string) map[string]any {
	log := s.Log[max(0, len(s.Log)-60):]
	eligible := []string{}
	if s.Status == StatusSteal && s.CurrentPlayer == id {
		eligible = victims(s, id)
	}
	ratios := Resources{4, 4, 4, 4, 4}
	if s.Roster[id] != nil {
		for resource := range ratios {
			ratios[resource] = portRatio(s, id, resource)
		}
	}
	return map[string]any{"gameStatus": s.Status, "currentPlayer": s.CurrentPlayer, "round": s.Round, "turnNumber": s.TurnNumber, "phaseVersion": s.PhaseVersion, "board": s.Board, "bank": s.Bank, "deckCount": len(s.Deck), "dice": s.Dice, "robber": s.Robber, "legalBuilds": legalBuilds(s, id), "victims": eligible, "discards": s.Discards, "freeRoads": s.FreeRoads, "longestRoadOwner": s.LongestRoadOwner, "largestArmyOwner": s.LargestArmyOwner, "offer": s.Offer, "activityLog": log, "turnDeadline": deadline(s.TurnDeadline), "turnTimeoutMs": turnTimeout.Milliseconds(), "players": players, "playerOrder": s.PlayerOrder, "portRatios": ratios}
}
func roomView(s *State, id, matchID string, seq int64, players map[string]any) map[string]any {
	out := map[string]any{"type": contracts.MessageTypeRoomSync, "roomID": s.RoomID, "matchID": matchID, "seq": seq, "playerId": id, "ownerID": s.OwnerID, "visibility": s.Visibility, "playerData": publicPlayerData(s), "roomData": roomData(s, players, id), "result": s.Result}
	if p := s.Roster[id]; p != nil {
		out["self"] = PrivatePlayer{Resources: p.Resources, Development: p.Development, NewDevelopment: p.NewDevelopment, UsedDevelopment: p.UsedDevelopment, Score: playerScore(s, id, true)}
	}
	return out
}
func (*Plugin) BuildPlayerView(_ context.Context, state game.State, req game.ViewRequest) (any, error) {
	s, err := asState(state)
	if err != nil {
		return nil, err
	}
	if s.Roster[req.PlayerID] == nil {
		return nil, errors.New("player is not seated")
	}
	players := playerViews(s, req.PlayerProfiles)
	if s.Status == StatusMatch {
		return map[string]any{"type": contracts.MessageTypeMatchSync, "roomID": s.RoomID, "matchID": req.MatchID, "ownerID": s.OwnerID, "status": s.Status, "playerID": req.PlayerID, "visibility": s.Visibility, "maxPlayers": s.MaxPlayers, "players": players, "playerOrder": s.PlayerOrder}, nil
	}
	return roomView(s, req.PlayerID, req.MatchID, req.Seq, players), nil
}
func (*Plugin) BuildSpectatorView(_ context.Context, state game.State, seq int64) (any, error) {
	s, err := asState(state)
	if err != nil {
		return nil, err
	}
	return roomView(s, "", "", seq, playerViews(s, nil)), nil
}

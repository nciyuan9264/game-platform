package cascadia

import (
	"context"
	"errors"
	"time"

	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
)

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
func publicPlayerData(s *State) map[string]any {
	out := map[string]any{}
	scores := allScores(s, s.Status == StatusEnd)
	for _, id := range s.PlayerOrder {
		p := s.Roster[id]
		out[id] = map[string]any{"board": p.Board, "nature": p.Nature, "turns": p.Turns, "score": scores[id]}
	}
	return out
}
func roomData(s *State, players map[string]any, id string) map[string]any {
	points := []Point{}
	if s.Status == StatusPlaying && s.CurrentPlayer == id {
		occupied := map[Point]bool{}
		for _, c := range s.Roster[id].Board {
			occupied[c.Point] = true
		}
		points = frontier(occupied)
	}
	var deadline any
	if !s.TurnDeadline.IsZero() {
		deadline = s.TurnDeadline.UTC().Format(time.RFC3339Nano)
	}
	return map[string]any{"gameStatus": s.Status, "currentPlayer": s.CurrentPlayer, "turnNumber": s.TurnNumber, "completedTurns": s.CompletedTurns, "totalTurns": len(s.PlayerOrder) * 20, "cards": s.Cards, "marketTiles": s.MarketTiles, "marketAnimals": s.MarketAnimals, "legalPlacements": points, "overpopulation": overpopulation(s), "freeRefreshUsed": s.FreeRefreshUsed, "activityLog": s.Log, "turnDeadline": deadline, "turnTimeoutMs": s.TurnTimeoutSeconds * 1000, "players": players, "playerOrder": s.PlayerOrder}
}
func roomView(s *State, id, matchID string, seq int64, players map[string]any) map[string]any {
	return map[string]any{"type": contracts.MessageTypeRoomSync, "roomID": s.RoomID, "matchID": matchID, "seq": seq, "playerId": id, "ownerID": s.OwnerID, "visibility": s.Visibility, "playerData": publicPlayerData(s), "roomData": roomData(s, players, id), "result": s.Result}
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
		return map[string]any{"type": contracts.MessageTypeMatchSync, "roomID": s.RoomID, "matchID": req.MatchID, "ownerID": s.OwnerID, "status": s.Status, "playerID": req.PlayerID, "visibility": s.Visibility, "maxPlayers": s.MaxPlayers, "players": players, "playerOrder": s.PlayerOrder, "setup": map[string]any{"cascadia": map[string]any{"cards": s.Cards}}}, nil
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

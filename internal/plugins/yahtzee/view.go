package yahtzee

import (
	"context"
	"errors"
	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
	"time"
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
func playerData(s *State) map[string]any {
	out := map[string]any{}
	for _, id := range s.PlayerOrder {
		p := s.Roster[id]
		out[id] = map[string]any{"scores": p.Scores, "summary": tally(p)}
	}
	return out
}
func roomData(s *State, players map[string]any) map[string]any {
	var deadline any
	if !s.TurnDeadline.IsZero() {
		deadline = s.TurnDeadline.UTC().Format(time.RFC3339Nano)
	}
	return map[string]any{"gameStatus": s.Status, "currentPlayer": s.CurrentPlayer, "turnNumber": s.TurnNumber, "phaseVersion": s.PhaseVersion, "dice": s.Dice, "held": s.Held, "rollCount": s.RollCount, "scoreOptions": options(s), "activityLog": s.Log[max(0, len(s.Log)-60):], "turnDeadline": deadline, "turnTimeoutMs": turnTimeout.Milliseconds(), "players": players, "playerOrder": s.PlayerOrder}
}
func roomView(s *State, id, matchID string, seq int64, players map[string]any) map[string]any {
	return map[string]any{"type": contracts.MessageTypeRoomSync, "roomID": s.RoomID, "matchID": matchID, "seq": seq, "playerId": id, "ownerID": s.OwnerID, "visibility": s.Visibility, "playerData": playerData(s), "roomData": roomData(s, players), "result": s.Result}
}
func (*Plugin) BuildPlayerView(_ context.Context, state game.State, req game.ViewRequest) (any, error) {
	s, e := asState(state)
	if e != nil {
		return nil, e
	}
	if s.Roster[req.PlayerID] == nil {
		return nil, errors.New("player is not seated")
	}
	players := playerViews(s, req.PlayerProfiles)
	if s.Status == "match" {
		return map[string]any{"type": contracts.MessageTypeMatchSync, "roomID": s.RoomID, "matchID": req.MatchID, "ownerID": s.OwnerID, "status": s.Status, "playerID": req.PlayerID, "visibility": s.Visibility, "maxPlayers": s.MaxPlayers, "players": players, "playerOrder": s.PlayerOrder}, nil
	}
	return roomView(s, req.PlayerID, req.MatchID, req.Seq, players), nil
}
func (*Plugin) BuildSpectatorView(_ context.Context, state game.State, seq int64) (any, error) {
	s, e := asState(state)
	if e != nil {
		return nil, e
	}
	return roomView(s, "", "", seq, playerViews(s, nil)), nil
}

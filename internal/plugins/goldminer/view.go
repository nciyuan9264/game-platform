package goldminer

import (
	"context"
	"errors"
	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
)

func playerViews(s *State, profiles map[string]game.PlayerProfile) map[string]any {
	out := map[string]any{}
	for _, id := range s.Order {
		p := s.Players[id]
		profile := profiles[id]
		name := profile.DisplayName
		if p.AI {
			name = p.Name
		}
		if name == "" {
			name = "玩家 " + id
		}
		out[id] = map[string]any{"userID": p.UserID, "playerID": id, "displayName": name, "avatar": profile.Avatar, "seatIndex": p.Seat, "online": p.Online, "ai": p.AI, "ready": p.Ready}
	}
	return out
}
func roomData(s *State, profiles map[string]game.PlayerProfile) map[string]any {
	t := 0
	if s.Round > 0 {
		t = target(s)
	}
	name := "准备开工"
	if s.Round > 0 {
		name = roundNames[s.Round-1]
	}
	players := map[string]any{}
	for _, id := range s.Order {
		p := s.Players[id]
		x, y := origin(s, p)
		players[id] = map[string]any{"money": p.Money, "earned": p.Earned, "roundEarned": p.RoundEarned, "eliminated": p.Eliminated, "eliminatedRound": p.EliminatedRound, "dynamite": p.Dynamite, "buffs": p.Buffs, "nextBuffs": p.NextBuffs, "shopReady": p.ShopReady, "hook": p.Hook, "x": x, "y": y}
	}
	return map[string]any{"gameStatus": s.Status, "mode": s.Mode, "round": s.Round, "totalRounds": 8, "roundName": name, "target": t, "serverTime": iso(s.At), "roundStart": iso(s.RoundStart), "turnDeadline": iso(s.Deadline), "turnTimeoutMs": s.Rules.RoundSeconds * 1000, "turnNumber": s.Round, "phaseVersion": s.Revision, "players": playerViews(s, profiles), "playerOrder": s.Order, "miners": players, "minerals": s.Minerals, "activityLog": s.Events[max(0, len(s.Events)-60):], "roundResults": s.Rounds, "shop": Shop, "rules": s.Rules}
}
func roomView(s *State, id, match string, seq int64, profiles map[string]game.PlayerProfile) map[string]any {
	return map[string]any{"type": contracts.MessageTypeRoomSync, "roomID": s.RoomID, "matchID": match, "seq": seq, "playerId": id, "ownerID": s.OwnerID, "visibility": s.Visibility, "roomData": roomData(s, profiles), "result": s.Result}
}
func (*Plugin) BuildPlayerView(_ context.Context, v game.State, r game.ViewRequest) (any, error) {
	s, e := state(v)
	if e != nil {
		return nil, e
	}
	if s.Players[r.PlayerID] == nil {
		return nil, errors.New("player not seated")
	}
	if s.Status == "match" {
		return map[string]any{"type": contracts.MessageTypeMatchSync, "roomID": s.RoomID, "matchID": r.MatchID, "seq": r.Seq, "ownerID": s.OwnerID, "playerID": r.PlayerID, "status": s.Status, "visibility": s.Visibility, "maxPlayers": s.MaxPlayers, "players": playerViews(s, r.PlayerProfiles), "playerOrder": s.Order, "setup": map[string]any{"goldminer": map[string]any{"mode": s.Mode, "rules": s.Rules}}}, nil
	}
	return roomView(s, r.PlayerID, r.MatchID, r.Seq, r.PlayerProfiles), nil
}
func (*Plugin) BuildSpectatorView(_ context.Context, v game.State, seq int64) (any, error) {
	s, e := state(v)
	if e != nil {
		return nil, e
	}
	return roomView(s, "", "", seq, nil), nil
}

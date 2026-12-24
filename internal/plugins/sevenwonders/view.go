package sevenwonders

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
func publicPlayerData(s *State) map[string]Board {
	out := map[string]Board{}
	for _, id := range s.PlayerOrder {
		out[id] = s.Roster[id].Board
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
	var last *Action
	if len(s.Log) > 0 {
		last = &s.Log[len(s.Log)-1]
	}
	return map[string]any{"gameStatus": s.Status, "age": s.Age, "turnNumber": s.TurnNumber, "currentPlayer": s.CurrentPlayer, "military": s.Military, "militaryPenalties": s.Penalties, "board": boardView(s), "draftPool": s.DraftPool, "draftStep": s.DraftStep, "progressTokens": s.ProgressTokens, "pendingOptions": pendingOptions(s, id), "legalMoves": legalMoves(s, id), "discard": s.Discard, "builtWonderCount": builtCount(s), "activityLog": s.Log, "lastAction": last, "turnDeadline": deadline(s.TurnDeadline), "turnTimeoutMs": turnTimeout.Milliseconds(), "players": players, "playerOrder": s.PlayerOrder, "starterChooser": s.StarterChooser}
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

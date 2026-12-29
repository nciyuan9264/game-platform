package azul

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
		ready := p.Ready
		if s.Status == StatusRoundResult {
			ready = p.AI || s.NextRoundReady[id]
		}
		out[id] = map[string]any{"userID": p.UserID, "playerID": id, "displayName": name, "avatar": profile.Avatar, "online": p.Online, "ready": ready, "ai": p.AI, "seatIndex": p.SeatIndex}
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

// Preview uses the same round settlement as committed scoring on a detached
// copy. It does not change the live board, score, phase or random state.
func roundPreview(s *State) map[string]RoundResult {
	if s.Status != StatusDraft {
		return nil
	}
	preview := cloneState(s)
	settleRound(preview)
	return preview.RoundResults
}

func roomData(s *State, players map[string]any, id string) map[string]any {
	var last *Action
	if len(s.Log) > 0 {
		last = &s.Log[len(s.Log)-1]
	}
	data := map[string]any{"gameStatus": s.Status, "currentPlayer": s.CurrentPlayer, "nextStarter": s.NextStarter, "round": s.Round, "turnNumber": s.TurnNumber, "factories": s.Factories, "center": s.Center, "firstAvailable": s.FirstAvailable, "bagCount": len(s.Bag), "legalMoves": legalMoves(s, id), "roundResults": s.RoundResults, "activityLog": s.Log, "lastAction": last, "turnDeadline": deadline(s.TurnDeadline), "turnTimeoutMs": turnTimeout.Milliseconds(), "transitionDeadline": deadline(s.TransitionDeadline), "players": players, "playerOrder": s.PlayerOrder}
	if s.Status == StatusRoundResult && len(roundHumans(s)) > 0 {
		data["transitionDeadline"] = nil
	}
	return data
}
func roomView(s *State, id, matchID string, seq int64, players map[string]any) map[string]any {
	data := roomData(s, players, id)
	if preview := roundPreview(s); preview != nil {
		data["roundPreview"] = preview
	}
	return map[string]any{"type": contracts.MessageTypeRoomSync, "roomID": s.RoomID, "matchID": matchID, "seq": seq, "playerId": id, "ownerID": s.OwnerID, "visibility": s.Visibility, "playerData": publicPlayerData(s), "roomData": data, "result": s.Result}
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

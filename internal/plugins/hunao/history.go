package hunao

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/nciyuan9264/game-platform/internal/game"
)

func (*Plugin) IsRecordableCommand(kind string) bool {
	return strings.HasPrefix(kind, "game_") && kind != "game_ready" || kind == "turn_timeout"
}
func replayFrame(s *State) map[string]any {
	return map[string]any{"roomData": roomData(s, "", playerViews(s, nil)), "playersData": playerData(s), "result": s.Result}
}
func (*Plugin) ProjectHistory(_ context.Context, state game.State) (game.HistoryProjection, error) {
	s, e := asState(state)
	if e != nil {
		return game.HistoryProjection{}, e
	}
	if s.GameStartTime.IsZero() {
		return game.HistoryProjection{}, nil
	}
	blob, e := json.Marshal(s)
	if e != nil {
		return game.HistoryProjection{}, e
	}
	players := []game.HistoryPlayer{}
	finished := s.Status == "end"
	for _, id := range s.PlayerOrder {
		p := s.Roster[id]
		score := p.Score
		var rank *int
		win := false
		if finished {
			rank = ptr(s.Result.Ranks[id])
			win = *rank == 1
		}
		players = append(players, game.HistoryPlayer{UserID: p.UserID, PlayerID: id, DisplayName: p.DisplayName, SeatIndex: p.SeatIndex, IsAI: p.AI, FinalScore: &score, FinalRank: rank, IsWinner: win})
	}
	winner := ""
	if finished && len(s.Result.WinnerIDs) > 0 {
		winner = s.Result.WinnerIDs[0]
	}
	return game.HistoryProjection{Started: true, Finished: finished, AbandonedEligible: true, StartedAt: s.GameStartTime, MaxPlayers: s.MaxPlayers, ReplaySchemaVersion: ReplaySchemaVersion, ReplayFrame: replayFrame(s), InitialState: blob, StateBlob: blob, FinalResult: s.Result, WinnerPlayerID: winner, Players: players}, nil
}
func (p *Plugin) DecodeReplayState(ctx context.Context, initial, snapshot, blob []byte, _ []game.HistoryPlayer) (game.State, error) {
	data := blob
	if len(data) == 0 {
		data = snapshot
	}
	if len(data) == 0 {
		data = initial
	}
	if len(data) == 0 {
		return nil, errors.New("Hunao replay state unavailable")
	}
	return p.DecodeState(ctx, data)
}
func (*Plugin) BuildReplaySnapshot(_ context.Context, state game.State, seq, total int, kind, id string, _ any) (any, error) {
	s, e := asState(state)
	if e != nil {
		return nil, e
	}
	out := replayFrame(s)
	out["seq"] = seq
	out["totalEvents"] = total
	if kind != "" {
		out["currentEvent"] = map[string]any{"seq": seq, "playerID": id, "cmdType": kind, "payloadJSON": "{}"}
	}
	return out, nil
}

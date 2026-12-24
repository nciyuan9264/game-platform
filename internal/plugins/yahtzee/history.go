package yahtzee

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/nciyuan9264/game-platform/internal/game"
)

func (*Plugin) IsRecordableCommand(kind string) bool {
	return kind == "game_roll_dice" || kind == "game_hold_die" || kind == "game_score" || kind == "turn_timeout"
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
	finished := s.Status == "end"
	players := []game.HistoryPlayer{}
	for _, id := range s.PlayerOrder {
		p := s.Roster[id]
		score := tally(p).Total
		var rank *int
		win := false
		if finished {
			r := s.Result.Ranks[id]
			rank = &r
			win = r == 1
		}
		players = append(players, game.HistoryPlayer{UserID: p.UserID, PlayerID: id, DisplayName: p.DisplayName, SeatIndex: p.SeatIndex, IsAI: p.AI, FinalScore: &score, FinalRank: rank, IsWinner: win})
	}
	winner := ""
	if finished && len(s.Result.WinnerIDs) > 0 {
		winner = s.Result.WinnerIDs[0]
	}
	return game.HistoryProjection{Started: true, Finished: finished, AbandonedEligible: len(s.Log) > 0, StartedAt: s.GameStartTime, MaxPlayers: s.MaxPlayers, ReplaySchemaVersion: ReplaySchemaVersion, ReplayFrame: replayFrame(s), InitialState: blob, StateBlob: blob, FinalResult: s.Result, WinnerPlayerID: winner, Players: players}, nil
}
func replayFrame(s *State) map[string]any {
	return map[string]any{"roomData": roomData(s, playerViews(s, nil)), "playersData": playerData(s), "result": s.Result}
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
		return nil, errors.New("Yahtzee replay state unavailable")
	}
	return p.DecodeState(ctx, data)
}
func (*Plugin) BuildReplaySnapshot(_ context.Context, state game.State, seq, total int, kind, id string, payload any) (any, error) {
	s, e := asState(state)
	if e != nil {
		return nil, e
	}
	frame := replayFrame(s)
	frame["seq"] = seq
	frame["totalEvents"] = total
	if kind != "" {
		body, e := json.Marshal(payload)
		if e != nil {
			return nil, e
		}
		frame["currentEvent"] = map[string]any{"seq": seq, "playerID": id, "cmdType": kind, "payloadJSON": string(body)}
	}
	return frame, nil
}

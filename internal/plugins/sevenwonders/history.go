package sevenwonders

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/nciyuan9264/game-platform/internal/game"
)

func (*Plugin) IsRecordableCommand(t string) bool {
	return t == CommandDraft || t == CommandPlay || t == CommandProgress || t == CommandChooseStarter || t == CommandResolve || t == CommandTimeout
}
func replayFrame(s *State) map[string]any {
	return map[string]any{"roomData": roomData(s, playerViews(s, nil), ""), "playersData": publicPlayerData(s), "result": s.Result}
}
func (*Plugin) ProjectHistory(_ context.Context, state game.State) (game.HistoryProjection, error) {
	s, err := asState(state)
	if err != nil {
		return game.HistoryProjection{}, err
	}
	if s.GameStartTime.IsZero() {
		return game.HistoryProjection{}, nil
	}
	data, err := json.Marshal(s)
	if err != nil {
		return game.HistoryProjection{}, err
	}
	out := game.HistoryProjection{Started: true, Finished: s.Status == StatusEnd, AbandonedEligible: len(s.Log) > 0, StartedAt: s.GameStartTime, MaxPlayers: len(s.PlayerOrder), ReplaySchemaVersion: ReplaySchemaVersion, ReplayFrame: replayFrame(s), InitialState: data, StateBlob: data, FinalResult: s.Result}
	for _, id := range s.PlayerOrder {
		p := s.Roster[id]
		score := p.Board.Score
		item := game.HistoryPlayer{UserID: p.UserID, PlayerID: id, DisplayName: p.DisplayName, SeatIndex: p.SeatIndex, IsAI: p.AI, FinalScore: &score}
		if s.Result != nil {
			rank := s.Result.Ranks[id]
			item.FinalRank = &rank
			item.IsWinner = rank == 1
		}
		out.Players = append(out.Players, item)
	}
	if s.Result != nil && len(s.Result.WinnerIDs) == 1 {
		out.WinnerPlayerID = s.Result.WinnerIDs[0]
		out.WinnerUserID = s.Roster[out.WinnerPlayerID].UserID
	}
	return out, nil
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
		return nil, errors.New("7 Wonders Duel replay state is unavailable")
	}
	return p.DecodeState(ctx, data)
}
func (*Plugin) BuildReplaySnapshot(_ context.Context, state game.State, seq, total int, command, id string, payload any) (any, error) {
	s, err := asState(state)
	if err != nil {
		return nil, err
	}
	frame := replayFrame(s)
	frame["seq"] = seq
	frame["totalEvents"] = total
	if command != "" {
		data, _ := json.Marshal(payload)
		frame["currentEvent"] = map[string]any{"seq": seq, "playerID": id, "cmdType": command, "payloadJSON": string(data)}
	}
	return frame, nil
}

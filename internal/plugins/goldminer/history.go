package goldminer

import (
	"context"
	"encoding/json"
	"github.com/nciyuan9264/game-platform/internal/game"
)

func (*Plugin) IsRecordableCommand(kind string) bool {
	return kind == "mining_event" || kind == "game_drop" || kind == "game_dynamite" || kind == "game_buy" || kind == "game_shop_ready"
}
func (*Plugin) ProjectHistory(_ context.Context, v game.State) (game.HistoryProjection, error) {
	s, e := state(v)
	if e != nil {
		return game.HistoryProjection{}, e
	}
	if s.StartedAt.IsZero() {
		return game.HistoryProjection{}, nil
	}
	blob, e := json.Marshal(s)
	if e != nil {
		return game.HistoryProjection{}, e
	}
	players := []game.HistoryPlayer{}
	for _, id := range s.Order {
		p := s.Players[id]
		money := p.Money
		var rank *int
		win := false
		if s.Result != nil {
			r := s.Result.Ranks[id]
			rank = &r
			for _, w := range s.Result.WinnerIDs {
				win = win || w == id
			}
		}
		players = append(players, game.HistoryPlayer{UserID: p.UserID, PlayerID: id, DisplayName: p.Name, SeatIndex: p.Seat, IsAI: p.AI, FinalMoney: &money, FinalScore: &money, FinalRank: rank, IsWinner: win})
	}
	return game.HistoryProjection{Started: true, Finished: s.Status == "end", AbandonedEligible: len(s.Events) > 0, StartedAt: s.StartedAt, MaxPlayers: s.MaxPlayers, ReplaySchemaVersion: 1, ReplayFrame: replayFrame(s), InitialState: blob, StateBlob: blob, FinalResult: s.Result, Players: players}, nil
}
func replayFrame(s *State) map[string]any {
	data := roomData(s, nil)
	return map[string]any{"roomData": data, "playersData": data["miners"], "result": s.Result}
}
func (p *Plugin) DecodeReplayState(ctx context.Context, initial, snapshot, blob []byte, _ []game.HistoryPlayer) (game.State, error) {
	if len(blob) == 0 {
		blob = snapshot
	}
	if len(blob) == 0 {
		blob = initial
	}
	return p.DecodeState(ctx, blob)
}
func (*Plugin) BuildReplaySnapshot(_ context.Context, v game.State, seq, total int, kind, id string, payload any) (any, error) {
	s, e := state(v)
	if e != nil {
		return nil, e
	}
	return map[string]any{"seq": seq, "totalEvents": total, "roomData": roomData(s, nil), "result": s.Result}, nil
}

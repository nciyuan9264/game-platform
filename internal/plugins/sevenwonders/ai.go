package sevenwonders

import (
	"context"
	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
)

func (*Plugin) Decide(ctx context.Context, req game.AIRequest) (contracts.RoomCommand, error) {
	s, e := asState(req.State)
	if e != nil {
		return contracts.RoomCommand{}, e
	}
	v, kind, e := chooseMove(ctx, s, req.PlayerID)
	return contracts.RoomCommand{RoomID: req.RoomID, GameType: GameType, PlayerID: req.PlayerID, Type: kind, Payload: v}, e
}

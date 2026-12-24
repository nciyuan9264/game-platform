package azul

import (
	"context"
	"errors"
	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
)

// The planner evaluates only publicly visible sources and boards. It never
// consults Bag, Discard, RandomSeed or RandomCounter.
func chooseMove(ctx context.Context, s *State, id string) (TakeTiles, error) {
	moves := legalMoves(s, id)
	if len(moves) == 0 {
		return TakeTiles{}, errors.New("no legal Azul move")
	}
	best := moves[0].TakeTiles
	bestValue := -1e9
	for _, m := range moves {
		select {
		case <-ctx.Done():
			return best, nil
		default:
		}
		value := float64(m.Placed)*.7 - float64(m.Penalty)*2 - float64(m.Overflow)*.15
		if m.Complete {
			value += float64(m.Points) + 3
		}
		if m.Row >= 0 {
			b := s.Roster[id].Board
			col := wallColumn(m.Row, m.Color)
			rowCount, colCount, colorCount := 0, 0, 0
			for i := 0; i < 5; i++ {
				if b.Wall[m.Row][i] {
					rowCount++
				}
				if b.Wall[i][col] {
					colCount++
				}
				if b.Wall[i][wallColumn(i, m.Color)] {
					colorCount++
				}
			}
			value += float64(rowCount)*.35 + float64(colCount)*.5 + float64(colorCount)*.6
			if rowCount == 4 && m.Complete {
				value += 4
			}
		}
		// Denying an opponent a nearly completed pattern line is useful even when
		// our immediate placement has the same value as another move.
		for _, other := range s.PlayerOrder {
			if other == id {
				continue
			}
			for r, line := range s.Roster[other].Board.Lines {
				if line.Color == m.Color && line.Count > 0 && r+1-line.Count <= m.Count {
					value += .12
				}
			}
		}
		if value > bestValue {
			bestValue = value
			best = m.TakeTiles
		}
	}
	return best, nil
}
func (*Plugin) Decide(ctx context.Context, req game.AIRequest) (contracts.RoomCommand, error) {
	s, err := asState(req.State)
	if err != nil {
		return contracts.RoomCommand{}, err
	}
	m, err := chooseMove(ctx, s, req.PlayerID)
	if err != nil {
		return contracts.RoomCommand{}, err
	}
	return contracts.RoomCommand{Type: CommandTake, PlayerID: req.PlayerID, Payload: m}, nil
}

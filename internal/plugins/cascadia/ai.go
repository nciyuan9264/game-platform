package cascadia

import (
	"context"
	"errors"
	"sort"

	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
)

// The planner only reads the public display, boards and scoring cards. It never
// consults the hidden deck, wildlife bag, random seed or counter.
func chooseMove(ctx context.Context, s *State, id string) (Commit, error) {
	if err := requireTurn(s, id, s.TurnNumber); err != nil {
		return Commit{}, err
	}
	p := s.Roster[id]
	occupied := map[Point]bool{}
	for _, c := range p.Board {
		occupied[c.Point] = true
	}
	points := frontier(occupied)
	cells := boardMap(p.Board)
	bestValue := -1e9
	best := Commit{}
	type placement struct {
		point    Point
		rotation int
		value    float64
	}
	for ti, tile := range s.MarketTiles {
		placements := []placement{}
		for _, point := range points {
			for rotation := 0; rotation < 6; rotation++ {
				v := -float64(distance(point, Point{})) * .03
				for side := range directions {
					if other, ok := cells[neighbor(point, side)]; ok && habitatEdge(tile.Habitats, rotation, side) == habitatEdge(other.Habitats, other.Rotation, side+3) {
						v += 1
					}
				}
				placements = append(placements, placement{point, rotation, v})
			}
		}
		sort.SliceStable(placements, func(i, j int) bool { return placements[i].value > placements[j].value })
		for _, place := range placements[:min(4, len(placements))] {
			for ai, animal := range s.MarketAnimals {
				if ai != ti && p.Nature == 0 {
					continue
				}
				board := append(append([]Cell{}, p.Board...), Cell{Tile: tile, Point: place.point})
				board[len(board)-1].Rotation = place.rotation
				positions := []int{-1}
				for i, c := range board {
					if c.Animal == "" && contains(c.Wildlife, animal) {
						positions = append(positions, i)
					}
				}
				for _, at := range positions {
					select {
					case <-ctx.Done():
						if bestValue > -1e9 {
							return best, nil
						}
						return Commit{}, ctx.Err()
					default:
					}
					candidate := Player{Board: append([]Cell{}, board...), Nature: p.Nature}
					useNature := ai != ti
					if useNature {
						candidate.Nature--
					}
					move := Commit{TurnNumber: s.TurnNumber, TileIndex: ti, AnimalIndex: ai, Point: place.point, Rotation: place.rotation, UseNature: useNature, DiscardAnimal: at < 0}
					if at >= 0 {
						c := &candidate.Board[at]
						c.Animal = animal
						q, r := c.Q, c.R
						move.AnimalQ = &q
						move.AnimalR = &r
						if len(c.Habitats) == 1 && s.NatureSupply > 0 {
							candidate.Nature++
						}
					}
					value := float64(scorePlayer(&candidate, s.Cards).Total) + place.value*.3
					if at < 0 {
						value -= .3
					}
					if value > bestValue {
						bestValue = value
						best = move
					}
				}
			}
		}
	}
	if bestValue == -1e9 {
		return Commit{}, errors.New("no legal Cascadia move")
	}
	return best, nil
}
func (*Plugin) Decide(ctx context.Context, req game.AIRequest) (contracts.RoomCommand, error) {
	s, err := asState(req.State)
	if err != nil {
		return contracts.RoomCommand{}, err
	}
	m, err := chooseMove(ctx, s, req.PlayerID)
	return contracts.RoomCommand{Type: CommandCommit, PlayerID: req.PlayerID, Payload: m}, err
}

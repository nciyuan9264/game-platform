package carcassonne

import (
	"context"
	"errors"
	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
)

// Uses only the current tile, public map, claims and player supplies. Future deck
// order and random seed are never consulted by the planner.
func choosePlacement(ctx context.Context, s *State, id string) (Move, error) {
	moves := legalMoves(s, id)
	if len(moves) == 0 {
		return Move{}, errors.New("no legal placement")
	}
	best := moves[0]
	bestValue := -1e9
	for _, m := range moves {
		select {
		case <-ctx.Done():
			return best, nil
		default:
		}
		t := Tile{m.X, m.Y, s.CurrentTile, m.Rot}
		board := append(append([]Tile{}, s.Board...), t)
		value := -float64(abs(m.X)+abs(m.Y)) * .03
		for _, c := range s.Claims {
			r := region(board, c.X, c.Y, c.Feature)
			if c.Owner == id {
				value += float64(len(r.Tiles)) * .08
				if r.Complete {
					value += float64(len(r.Tiles)+r.Shields) * 3
				}
			} else if r.Complete {
				value -= float64(len(r.Tiles)) * .5
			}
		}
		for _, f := range features(t) {
			r := region(board, t.X, t.Y, f.ID)
			if f.Kind != "field" && len(regionClaims(s, r)) == 0 && s.Roster[id].Supply > 0 {
				value += .3
				if r.Complete {
					value += float64(len(r.Tiles) + r.Shields)
				}
			}
		}
		if value > bestValue {
			bestValue = value
			best = m
		}
	}
	return best, nil
}
func chooseClaim(s *State, id string) ClaimMove {
	best := ClaimMove{TurnNumber: s.TurnNumber}
	value := .25
	for _, o := range claimOptions(s, id) {
		if !o.Available {
			continue
		}
		v := float64(len(o.Region.Tiles)) * .2
		if o.Feature.Kind == "city" {
			v += .9 + float64(o.Region.Shields)*.5
		}
		if o.Feature.Kind == "monastery" {
			v += float64(len(o.Region.Tiles)) * .25
		}
		if o.Region.Complete {
			v += float64(len(o.Region.Tiles)) + 2
		}
		if o.Feature.Kind == "field" {
			v = float64(o.Cities) * 1.5
			if s.DrawIndex < 40 || s.Roster[id].Supply < 3 {
				v -= 3
			}
		}
		if s.Roster[id].Supply < 3 && !o.Region.Complete {
			v -= 1.5
		}
		if v > value {
			value = v
			best.Feature = o.Feature.ID
		}
	}
	return best
}
func chooseCommand(ctx context.Context, s *State, id string) (contracts.RoomCommand, error) {
	if s.Status == StatusPlace {
		m, e := choosePlacement(ctx, s, id)
		return contracts.RoomCommand{Type: CommandPlace, PlayerID: id, Payload: m}, e
	}
	if s.Status == StatusClaim && id == s.CurrentPlayer {
		return contracts.RoomCommand{Type: CommandClaim, PlayerID: id, Payload: chooseClaim(s, id)}, nil
	}
	return contracts.RoomCommand{}, errors.New("no AI task")
}
func (*Plugin) Decide(ctx context.Context, req game.AIRequest) (contracts.RoomCommand, error) {
	s, e := asState(req.State)
	if e != nil {
		return contracts.RoomCommand{}, e
	}
	return chooseCommand(ctx, s, req.PlayerID)
}

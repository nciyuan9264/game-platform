package yahtzee

import (
	"context"
	"errors"
	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
)

func bestOption(s *State) Option {
	best := Option{}
	utility := -1000
	for _, o := range options(s) {
		value := o.Score + o.YahtzeeBonus + o.UpperBonus
		for i, c := range Categories[:6] {
			if o.Category == c {
				value += o.Score - 3*(i+1)
			}
		}
		if o.Category == "chance" {
			value -= 8
		}
		if o.Score == 0 {
			switch o.Category {
			case "yahtzee":
				value -= 8
			case "large-straight":
				value -= 12
			default:
				value -= 18
			}
		}
		if value > utility {
			utility = value
			best = o
		}
	}
	return best
}
func desiredHolds(s *State) [5]bool {
	ct := counts(s.Dice)
	face := 1
	for i := 2; i <= 6; i++ {
		if ct[i] >= ct[face] {
			face = i
		}
	}
	var held [5]bool
	for i, d := range s.Dice {
		held[i] = d == face
	}
	p := s.Roster[s.CurrentPlayer]
	_, largeFilled := p.Scores["large-straight"]
	_, smallFilled := p.Scores["small-straight"]
	if ct[face] < 3 && (!largeFilled || !smallFilled) {
		start, length, bestStart, bestLength := 1, 0, 1, 0
		for i := 1; i <= 6; i++ {
			if ct[i] > 0 {
				if length == 0 {
					start = i
				}
				length++
				if length > bestLength {
					bestStart, bestLength = start, length
				}
			} else {
				length = 0
			}
		}
		if bestLength >= 3 {
			seen := map[int]bool{}
			for i, d := range s.Dice {
				held[i] = d >= bestStart && d < bestStart+bestLength && !seen[d]
				seen[d] = true
			}
		}
	}
	return held
}
func chooseAction(s *State, id string) (contracts.RoomCommand, error) {
	if s.Status != "play" || s.CurrentPlayer != id {
		return contracts.RoomCommand{}, errors.New("AI has no current action")
	}
	p := turnPayload(s)
	kind := "game_roll_dice"
	if s.RollCount > 0 {
		best := bestOption(s)
		if s.RollCount == 3 || fiveKind(s.Dice) || best.Score >= 25 && best.Category != "chance" {
			kind = "game_score"
			p.Category = best.Category
		} else {
			desired := desiredHolds(s)
			changed := false
			for i := range desired {
				if desired[i] != s.Held[i] {
					index := i
					p.Index = &index
					kind = "game_hold_die"
					changed = true
					break
				}
			}
			all := true
			for _, h := range desired {
				all = all && h
			}
			if !changed && all {
				kind = "game_score"
				p.Category = best.Category
			}
		}
	}
	return contracts.RoomCommand{PlayerID: id, Type: kind, Payload: p}, nil
}
func (*Plugin) Decide(ctx context.Context, req game.AIRequest) (contracts.RoomCommand, error) {
	if e := ctx.Err(); e != nil {
		return contracts.RoomCommand{}, e
	}
	s, e := asState(req.State)
	if e != nil {
		return contracts.RoomCommand{}, e
	}
	return chooseAction(s, req.PlayerID)
}

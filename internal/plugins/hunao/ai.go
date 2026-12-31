package hunao

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
)

var weights = map[string]int{"rocket_scientist": 9, "legs": 8, "hare": 8, "blimp": 8, "leaptoad": 7, "cheerleader": 7, "genius": 7, "alchemist": 6, "coach": 6, "scoocher": 6, "mastermind": 5, "sisyphus": 5, "egg": 5, "copycat": 2, "twin": 3}

func weight(id string) int {
	if n, ok := weights[id]; ok {
		return n
	}
	return 4
}
func bestAthlete(ids []string) string {
	best := ""
	for _, id := range ids {
		if best == "" || weight(id) > weight(best) {
			best = id
		}
	}
	return best
}
func aiState(s *State, id string) *State {
	safe := clone(*s)
	safe.RandomSeed = 1
	safe.RandomCounter = 0
	safe.Deck = nil
	for key, p := range safe.Roster {
		if key != id {
			p.Team = nil
			p.Lineup = ""
		}
	}
	if safe.Race != nil {
		safe.Race.Deck = nil
		safe.Race.Queue = nil
		if safe.Race.Pending != nil && safe.PlayerOrder[safe.Race.Pending.Actor] != id {
			safe.Race.Pending = nil
		}
	}
	return &safe
}
func chooseDecision(r *Race) string {
	d := r.Pending
	if d == nil {
		return "begin"
	}
	p := d.Actor
	ref := &referee{s: r}
	has := func(v string) bool {
		return slices.ContainsFunc(d.Options, func(o Option) bool { return o.Value == v })
	}
	fallback := d.Options[0].Value
	skip := fallback
	if has("skip") {
		skip = "skip"
	}
	switch d.Kind {
	case "main":
		if has("recover") {
			return "recover"
		}
		if has("five") && ref.canStep(p, ref.mainAmount(p, 5)) {
			return "five"
		}
		if has("copy") && r.Context != nil && !r.Context.CopyChanged && !ref.possibleMain(p) {
			return "copy"
		}
		best := -1
		for _, o := range d.Options {
			if strings.HasPrefix(o.Value, "swap:") && o.Player != nil && (best < 0 || r.Racers[*o.Player].Pos > r.Racers[best].Pos) {
				best = *o.Player
			}
		}
		if best >= 0 && r.Racers[best].Pos > r.Racers[p].Pos+3 {
			return "swap:" + strconv.Itoa(best)
		}
		return "roll"
	case "reroll":
		if r.Context.Die >= 3 || 30-r.Racers[p].Pos <= 2 {
			return "keep"
		}
		if has("magician") {
			return "magician"
		}
		return "merchant"
	case "modify":
		if has("four") && ref.canStep(p, 4+ref.mainAmount(p, 0)) {
			return "four"
		}
		if has("double") && r.Context.Die >= 3 && ref.canStep(p, r.Context.Die*2+ref.mainAmount(p, 0)) {
			return "double"
		}
		return "keep"
	case "duel":
		for _, o := range d.Options {
			if o.Player != nil && (ref.canStep(p, 2) || ref.canStep(*o.Player, 2)) {
				return o.Value
			}
		}
		return skip
	case "ride":
		for _, o := range d.Options {
			if o.Player != nil {
				for _, x := range d.Resume.Specs {
					if x.P == *o.Player && x.N > 0 {
						return o.Value
					}
				}
			}
		}
		return skip
	case "start":
		if has("cheer") {
			if r.Racers[p].Pos < 22 {
				return "cheer"
			}
			return skip
		}
		best := skip
		pos := r.Racers[p].Pos
		for _, o := range d.Options {
			if o.Value == "skip" {
				continue
			}
			if o.Player != nil {
				q := *o.Player
				if r.Racers[q].Pos > pos && !slices.Contains([]string{"baba_yaga", "huge_baby", "mouth"}, powerOf(r.Racers[q])) {
					best = o.Value
					pos = r.Racers[q].Pos
				}
			} else {
				n, e := strconv.Atoi(o.Value)
				if e == nil && n > pos {
					best = o.Value
					pos = n
				}
			}
		}
		return best
	case "prediction":
		if d.Resume.Type == "prediction" {
			return "6"
		}
		best := fallback
		pos := -1
		for _, o := range d.Options {
			if o.Player != nil && r.Racers[*o.Player].Pos > pos {
				pos = r.Racers[*o.Player].Pos
				best = o.Value
			}
		}
		return best
	}
	best := fallback
	score := -1
	for _, o := range d.Options {
		if o.Value == "skip" {
			continue
		}
		id := o.AthleteID
		if o.Player != nil {
			id = ref.resolveCopy(*o.Player, nil)
		}
		if weight(id) > score {
			best = o.Value
			score = weight(id)
		}
	}
	return best
}
func chooseAction(s *State, id string) (contracts.RoomCommand, error) {
	p := turnPayload(s)
	kind := ""
	switch s.Phase {
	case "draft":
		if currentActor(s) != id {
			return contracts.RoomCommand{}, errors.New("not current drafter")
		}
		kind = "game_draft_athlete"
		p.AthleteID = bestAthlete(s.Pool)
	case "lineup":
		pl := s.Roster[id]
		if pl == nil || pl.Lineup != "" {
			return contracts.RoomCommand{}, errors.New("lineup already locked")
		}
		kind = "game_lock_athlete"
		available := []string{}
		for _, a := range pl.Team {
			if !slices.Contains(pl.Used, a) {
				available = append(available, a)
			}
		}
		p.AthleteID = bestAthlete(available)
	case "race":
		if currentActor(s) != id {
			return contracts.RoomCommand{}, errors.New("not current actor")
		}
		kind = "game_race_action"
		p.Answer = chooseDecision(s.Race)
		if s.Race.Pending != nil {
			p.DecisionKey = ptr(s.Race.Pending.Key)
		}
	case "race-result":
		kind = "game_next_race"
	default:
		return contracts.RoomCommand{}, errors.New("no available action")
	}
	return contracts.RoomCommand{RoomID: s.RoomID, GameType: GameType, PlayerID: id, Type: kind, Payload: p}, nil
}
func automaticStep(s *State, id string) error {
	if !slices.Contains(eligibleActors(s), id) {
		return errors.New("stale timeout actor")
	}
	cmd, e := chooseAction(aiState(s, id), id)
	if e != nil {
		return e
	}
	return applyAction(s, id, cmd.Type, cmd.Payload.(actionPayload))
}
func (*Plugin) Decide(_ context.Context, req game.AIRequest) (contracts.RoomCommand, error) {
	s, e := asState(req.State)
	if e != nil {
		return contracts.RoomCommand{}, e
	}
	return chooseAction(s, req.PlayerID)
}

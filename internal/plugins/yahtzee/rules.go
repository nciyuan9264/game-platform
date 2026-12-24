package yahtzee

import (
	"errors"
	"sort"
)

func tally(p *Player) Score {
	s := Score{YahtzeeBonus: p.YahtzeeBonus, Filled: len(p.Scores)}
	for i, c := range Categories {
		if i < 6 {
			s.Upper += p.Scores[c]
		} else {
			s.Lower += p.Scores[c]
		}
	}
	if s.Upper >= 63 {
		s.UpperBonus = 35
	}
	s.Total = s.Upper + s.UpperBonus + s.Lower + s.YahtzeeBonus
	return s
}
func counts(dice [5]int) [7]int {
	var out [7]int
	for _, d := range dice {
		if d > 0 && d < 7 {
			out[d]++
		}
	}
	return out
}
func fiveKind(dice [5]int) bool {
	return dice[0] > 0 && dice[0] == dice[1] && dice[1] == dice[2] && dice[2] == dice[3] && dice[3] == dice[4]
}
func joker(dice [5]int, p *Player) bool {
	_, filled := p.Scores["yahtzee"]
	return filled && fiveKind(dice)
}
func legalCategories(dice [5]int, p *Player) []string {
	open := []string{}
	for _, c := range Categories {
		if _, filled := p.Scores[c]; !filled {
			open = append(open, c)
		}
	}
	if !joker(dice, p) {
		return open
	}
	matching := Categories[dice[0]-1]
	if _, filled := p.Scores[matching]; !filled {
		return []string{matching}
	}
	lower := []string{}
	for _, c := range Categories[6:] {
		if _, filled := p.Scores[c]; !filled {
			lower = append(lower, c)
		}
	}
	if len(lower) > 0 {
		return lower
	}
	return open
}
func scoreValue(category string, dice [5]int, p *Player) int {
	ct := counts(dice)
	total, highest := 0, 0
	for face := 1; face <= 6; face++ {
		total += face * ct[face]
		highest = max(highest, ct[face])
	}
	for i, c := range Categories[:6] {
		if c == category {
			return (i + 1) * ct[i+1]
		}
	}
	switch category {
	case "three-kind":
		if highest >= 3 {
			return total
		}
	case "four-kind":
		if highest >= 4 {
			return total
		}
	case "chance":
		return total
	case "yahtzee":
		if highest == 5 {
			return 50
		}
	case "full-house":
		if joker(dice, p) {
			return 25
		}
		has2, has3 := false, false
		for _, n := range ct {
			has2 = has2 || n == 2
			has3 = has3 || n == 3
		}
		if has2 && has3 {
			return 25
		}
	case "small-straight", "large-straight":
		n, value := 4, 30
		if category == "large-straight" {
			n, value = 5, 40
		}
		if joker(dice, p) {
			return value
		}
		chain := 0
		for i := 1; i <= 6; i++ {
			if ct[i] > 0 {
				chain++
			} else {
				chain = 0
			}
			if chain >= n {
				return value
			}
		}
	}
	return 0
}
func options(s *State) []Option {
	out := []Option{}
	p := s.Roster[s.CurrentPlayer]
	if p == nil || s.Status != "play" || s.RollCount == 0 {
		return out
	}
	bonus := 0
	if fiveKind(s.Dice) && p.Scores["yahtzee"] == 50 {
		bonus = 100
	}
	for _, c := range legalCategories(s.Dice, p) {
		value := scoreValue(c, s.Dice, p)
		upper := 0
		for _, u := range Categories[:6] {
			if c == u && tally(p).Upper < 63 && tally(p).Upper+value >= 63 {
				upper = 35
			}
		}
		out = append(out, Option{Category: c, Score: value, YahtzeeBonus: bonus, UpperBonus: upper})
	}
	return out
}

// Counter-based private randomness survives snapshots and does not enter views.
func randomFace(s *State) int {
	for {
		s.RandomCounter++
		z := s.RandomSeed + s.RandomCounter*0x9e3779b97f4a7c15
		z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
		z = (z ^ (z >> 27)) * 0x94d049bb133111eb
		z ^= z >> 31
		// Rejection avoids modulo bias for a six-sided die.
		if z < ^uint64(0)-(^uint64(0)%6) {
			return int(z%6) + 1
		}
	}
}
func appendAction(s *State, id, kind string, automatic bool, opt Option) {
	s.Log = append(s.Log, Action{ID: len(s.Log) + 1, TurnNumber: s.TurnNumber, PlayerID: id, Kind: kind, Dice: append([]int{}, s.Dice[:]...), Held: append([]bool{}, s.Held[:]...), RollCount: s.RollCount, Category: opt.Category, Score: opt.Score, YahtzeeBonus: opt.YahtzeeBonus, UpperBonus: opt.UpperBonus, Automatic: automatic})
}
func roll(s *State, id string, automatic bool) error {
	if s.Status != "play" || s.CurrentPlayer != id || s.RollCount >= 3 {
		return errors.New("当前无法掷骰")
	}
	n := 0
	for i := range s.Dice {
		if s.RollCount == 0 || !s.Held[i] {
			s.Dice[i] = randomFace(s)
			n++
		}
	}
	if n == 0 {
		return errors.New("请先松开至少一颗骰子")
	}
	s.RollCount++
	appendAction(s, id, "roll", automatic, Option{})
	s.PhaseVersion++
	return nil
}
func hold(s *State, id string, index int) error {
	if s.Status != "play" || s.CurrentPlayer != id || s.RollCount == 0 || s.RollCount >= 3 || index < 0 || index >= 5 {
		return errors.New("当前无法保留这颗骰子")
	}
	s.Held[index] = !s.Held[index]
	appendAction(s, id, "hold", false, Option{})
	s.PhaseVersion++
	return nil
}
func scoreTurn(s *State, id, category string, automatic bool) error {
	if s.Status != "play" || s.CurrentPlayer != id || s.RollCount == 0 {
		return errors.New("先掷骰，再选择计分类别")
	}
	var selected *Option
	for _, o := range options(s) {
		if o.Category == category {
			v := o
			selected = &v
			break
		}
	}
	if selected == nil {
		return errors.New("该类别已填写或不符合 Joker 顺序")
	}
	p := s.Roster[id]
	p.Scores[category] = selected.Score
	p.YahtzeeBonus += selected.YahtzeeBonus
	appendAction(s, id, "score", automatic, *selected)
	s.PhaseVersion++
	finished := true
	for _, p := range s.Roster {
		finished = finished && len(p.Scores) == 13
	}
	if finished {
		s.Status = "end"
		s.Result = finalResult(s)
		s.TurnDeadline = zeroTime()
		return nil
	}
	index := 0
	for i, other := range s.PlayerOrder {
		if other == id {
			index = i
			break
		}
	}
	for n := 1; n <= len(s.PlayerOrder); n++ {
		next := s.PlayerOrder[(index+n)%len(s.PlayerOrder)]
		if len(s.Roster[next].Scores) < 13 {
			s.CurrentPlayer = next
			break
		}
	}
	s.TurnNumber++
	s.RollCount = 0
	s.Dice = [5]int{}
	s.Held = [5]bool{}
	return nil
}
func finalResult(s *State) *Result {
	ids := append([]string{}, s.PlayerOrder...)
	sort.SliceStable(ids, func(i, j int) bool { return tally(s.Roster[ids[i]]).Total > tally(s.Roster[ids[j]]).Total })
	r := &Result{WinnerIDs: []string{}, Ranks: map[string]int{}, Breakdown: map[string]Score{}, Reason: "十三项填写完成，按总分排名；同分并列"}
	for i, id := range ids {
		score := tally(s.Roster[id])
		rank := i + 1
		if i > 0 && score.Total == tally(s.Roster[ids[i-1]]).Total {
			rank = r.Ranks[ids[i-1]]
		}
		r.Ranks[id] = rank
		r.Breakdown[id] = score
		if rank == 1 {
			r.WinnerIDs = append(r.WinnerIDs, id)
		}
	}
	return r
}

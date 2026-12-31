package hunao

import (
	"errors"
	"slices"
	"time"
)

func beginRace(s *State) error {
	racers := []Racer{}
	bank := []int{}
	for p, id := range s.PlayerOrder {
		pl := s.Roster[id]
		racers = append(racers, Racer{Player: p, ID: pl.Lineup, Awards: []int{}})
		bank = append(bank, pl.Score)
	}
	r := &Race{Racers: racers, Turn: s.Starter, Lap: s.Lap, TurnCount: 1, Ranked: []int{}, Wild: s.Schedule == "alternating" && s.Lap%2 == 1, Phase: "setup", Queue: []Task{}, Deck: slices.Clone(s.Deck), Champions: clone(s.Champions), Bank: bank, DuelDeclines: map[int]string{}, History: []Event{}}
	for i := range racers {
		p := (s.Starter + i) % len(racers)
		r.Queue = append(r.Queue, Task{Type: "setup", P: p, Ability: racers[p].ID})
	}
	r.Queue = append(r.Queue, Task{Type: "barrier"}, Task{Type: "ready"})
	s.Race = r
	s.Phase = "race"
	f := &referee{s: r, die: func() int { return 1 + int(random(s, 6)) }}
	f.log("所有选手已揭晓", "先结算赛前能力，再开始主移动。", "system", -1, "")
	return f.run()
}
func currentActor(s *State) string {
	switch s.Phase {
	case "draft":
		if s.DraftIndex < len(s.DraftOrder) {
			return s.DraftOrder[s.DraftIndex]
		}
	case "race":
		if s.Race != nil {
			p := s.Race.Turn
			if s.Race.Pending != nil {
				p = s.Race.Pending.Actor
			}
			return s.PlayerOrder[p]
		}
	case "waiting":
		return s.OwnerID
	}
	return ""
}
func checkAction(s *State, p actionPayload) error {
	if p.TurnNumber == nil || p.PhaseVersion == nil || *p.TurnNumber != s.TurnNumber || *p.PhaseVersion != s.PhaseVersion {
		return errors.New("操作已过期，请根据最新对局继续")
	}
	return nil
}
func applyAction(s *State, id, kind string, p actionPayload) error {
	if s.Roster[id] == nil {
		return errors.New("玩家未入席")
	}
	if e := checkAction(s, p); e != nil {
		return e
	}
	switch kind {
	case "game_configure":
		if e := requireLobby(s, id, true); e != nil {
			return e
		}
		if !slices.Contains([]string{"draft", "random"}, p.Mode) || !slices.Contains([]string{"alternating", "mild"}, p.Schedule) {
			return errors.New("无效赛事设置")
		}
		s.Mode = p.Mode
		s.Schedule = p.Schedule
		s.PhaseVersion++
	case "game_draft_athlete":
		if s.Phase != "draft" || currentActor(s) != id || !slices.Contains(s.Pool, p.AthleteID) {
			return errors.New("当前不能招募这名选手")
		}
		s.Roster[id].Team = append(s.Roster[id].Team, p.AthleteID)
		s.Pool = slices.DeleteFunc(s.Pool, func(x string) bool { return x == p.AthleteID })
		s.DraftIndex++
		s.TurnNumber++
		s.PhaseVersion++
		if s.DraftIndex == len(s.DraftOrder) {
			s.DraftRound++
			if s.DraftRound == 2 {
				s.Phase = "lineup"
				s.Pool = []string{}
				s.DraftOrder = []string{}
			} else {
				draftPool(s)
			}
		}
	case "game_lock_athlete":
		pl := s.Roster[id]
		if s.Phase != "lineup" || pl.Lineup != "" || !slices.Contains(pl.Team, p.AthleteID) || slices.Contains(pl.Used, p.AthleteID) {
			return errors.New("当前不能派出这名选手")
		}
		pl.Lineup = p.AthleteID
		all := true
		for _, pl := range s.Roster {
			all = all && pl.Lineup != ""
		}
		if all {
			s.PhaseVersion++
			return beginRace(s)
		}
	case "game_race_action":
		if s.Phase != "race" || s.Race == nil || currentActor(s) != id {
			return errors.New("请等待当前行动者")
		}
		r := s.Race
		f := &referee{s: r, die: func() int { return 1 + int(random(s, 6)) }}
		before := r.TurnCount
		if r.Pending == nil {
			if r.Phase != "ready" || p.Answer != "begin" || p.DecisionKey != nil {
				return errors.New("当前不能开始回合")
			}
			r.Queue = append(r.Queue, Task{Type: "copies"}, Task{Type: "turn-start"})
		} else {
			d := r.Pending
			if p.DecisionKey == nil || *p.DecisionKey != d.Key || !slices.ContainsFunc(d.Options, func(o Option) bool { return o.Value == p.Answer }) {
				return errors.New("能力选择已过期或不合法")
			}
			r.Pending = nil
			t := d.Resume
			t.Answer = p.Answer
			f.add(t)
		}
		if e := f.run(); e != nil {
			return e
		}
		s.PhaseVersion++
		if r.TurnCount != before {
			s.TurnNumber++
		}
		if r.Done {
			finishRace(s)
		}
	case "game_next_race":
		if s.Phase != "race-result" {
			return errors.New("本场还未结算")
		}
		s.Roster[id].NextReady = true
		all := true
		for _, pl := range s.Roster {
			all = all && pl.NextReady
		}
		if all {
			s.Lap++
			s.Race = nil
			s.Phase = "lineup"
			s.PhaseVersion++
			s.TurnNumber++
			for _, pl := range s.Roster {
				pl.Lineup = ""
				pl.NextReady = false
			}
		}
	default:
		return errors.New("unsupported Hunao action")
	}
	return nil
}
func finishRace(s *State) {
	r := s.Race
	s.Deck = slices.Clone(r.Deck)
	for p, id := range s.PlayerOrder {
		pl := s.Roster[id]
		pl.Score = max(0, pl.Score+r.Racers[p].Points)
		pl.RoundScores = append(pl.RoundScores, r.Racers[p].Points)
		pl.Used = append(pl.Used, pl.Lineup)
		pl.Lineup = ""
		pl.NextReady = pl.AI
	}
	if len(r.Ranked) > 0 {
		p := r.Ranked[0]
		s.Champions = append(s.Champions, Champion{ID: r.Racers[p].ID, Player: p, Lap: s.Lap})
	}
	s.Starter = nextStarter(r)
	s.Phase = "race-result"
	if s.Lap == 3 {
		result := &Result{WinnerIDs: []string{}, Ranks: map[string]int{}, Scores: map[string]int{}, Reason: "four-races"}
		for _, id := range s.PlayerOrder {
			score := s.Roster[id].Score
			rank := 1
			for _, other := range s.Roster {
				if other.Score > score {
					rank++
				}
			}
			result.Scores[id] = score
			result.Ranks[id] = rank
			if rank == 1 {
				result.WinnerIDs = append(result.WinnerIDs, id)
			}
		}
		s.Result = result
		s.Status = "end"
		s.Phase = "end"
		s.TurnDeadline = time.Time{}
	}
}
func nextStarter(r *Race) int {
	chosen := -1
	for p, x := range r.Racers {
		if x.Eliminated && (chosen < 0 || x.EliminationOrder < r.Racers[chosen].EliminationOrder) {
			chosen = p
		}
	}
	if chosen >= 0 {
		return chosen
	}
	for p, x := range r.Racers {
		if x.Rank == 0 && (chosen < 0 || x.Pos < r.Racers[chosen].Pos) {
			chosen = p
		}
	}
	if chosen >= 0 {
		return chosen
	}
	return r.Ranked[len(r.Ranked)-1]
}

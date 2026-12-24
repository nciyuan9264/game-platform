package catan

import (
	"sort"
	"time"
)

func roadLength(s *State, id string) int {
	best := 0
	used := make([]bool, len(s.Board.Edges))
	var walk func(int, int)
	walk = func(v, depth int) {
		best = max(best, depth)
		node := s.Board.Vertices[v]
		if depth > 0 && node.Owner != "" && node.Owner != id {
			return
		}
		for _, n := range node.Edges {
			e := s.Board.Edges[n]
			if e.Owner != id || used[n] {
				continue
			}
			used[n] = true
			walk(otherEnd(e, v), depth+1)
			used[n] = false
		}
	}
	for _, v := range s.Board.Vertices {
		walk(v.ID, 0)
	}
	return best
}
func achievementHolder(s *State, current string, threshold int, value func(string) int) string {
	highest := threshold - 1
	ids := []string{}
	for _, id := range s.PlayerOrder {
		n := value(id)
		if n > highest {
			highest = n
			ids = []string{id}
		} else if n == highest {
			ids = append(ids, id)
		}
	}
	if highest < threshold {
		return ""
	}
	for _, id := range ids {
		if id == current {
			return current
		}
	}
	if len(ids) == 1 {
		return ids[0]
	}
	return ""
}
func updateAchievements(s *State) {
	s.LongestRoadOwner = achievementHolder(s, s.LongestRoadOwner, 5, func(id string) int { return roadLength(s, id) })
	s.LargestArmyOwner = achievementHolder(s, s.LargestArmyOwner, 3, func(id string) int { return s.Roster[id].Knights })
}
func playerScore(s *State, id string, private bool) Score {
	out := Score{}
	for _, v := range s.Board.Vertices {
		if v.Owner == id {
			out.Buildings += v.Level
		}
	}
	if s.LongestRoadOwner == id {
		out.LongestRoad = 2
	}
	if s.LargestArmyOwner == id {
		out.LargestArmy = 2
	}
	if private && s.Roster[id] != nil {
		out.VictoryPoints = s.Roster[id].Development[VictoryPoint] + s.Roster[id].NewDevelopment[VictoryPoint]
	}
	out.Total = out.Buildings + out.LongestRoad + out.LargestArmy + out.VictoryPoints
	return out
}
func finishIfWon(s *State) {
	if s.Status == StatusMatch || s.Status == StatusWaiting || s.Status == StatusSettlement || s.Status == StatusRoad || s.Status == StatusEnd || s.CurrentPlayer == "" {
		return
	}
	winner := s.CurrentPlayer
	if playerScore(s, winner, true).Total < 10 {
		return
	}
	result := &Result{WinnerIDs: []string{winner}, Scores: map[string]int{}, Ranks: map[string]int{winner: 1}, Breakdown: map[string]Score{}, Rounds: s.Round, Reason: "ten_points"}
	ids := []string{}
	for _, id := range s.PlayerOrder {
		score := playerScore(s, id, true)
		result.Breakdown[id] = score
		result.Scores[id] = score.Total
		if id != winner {
			ids = append(ids, id)
		}
	}
	sort.SliceStable(ids, func(i, j int) bool { return result.Scores[ids[i]] > result.Scores[ids[j]] })
	for i, id := range ids {
		rank := i + 2
		if i > 0 && result.Scores[id] == result.Scores[ids[i-1]] {
			rank = result.Ranks[ids[i-1]]
		}
		result.Ranks[id] = rank
	}
	s.Result = result
	s.Status = StatusEnd
	s.PhaseVersion++
	s.Offer = nil
	s.TurnDeadline = time.Time{}
}

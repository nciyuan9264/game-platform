package hunao

import (
	"slices"
	"time"
)

func draftPool(s *State) {
	n := len(s.PlayerOrder)
	start := (s.DraftStarter + s.DraftRound) % n
	s.Pool = slices.Clone(s.Deck[:2*n])
	s.Deck = s.Deck[2*n:]
	s.DraftOrder = []string{}
	for i := 0; i < n; i++ {
		s.DraftOrder = append(s.DraftOrder, s.PlayerOrder[(start+i)%n])
	}
	for i := n - 1; i >= 0; i-- {
		s.DraftOrder = append(s.DraftOrder, s.PlayerOrder[(start+i)%n])
	}
	s.DraftIndex = 0
}
func startGame(s *State, at time.Time) {
	s.Status = "play"
	s.GameStartTime = at.UTC()
	s.TurnNumber = 1
	s.PhaseVersion++
	s.TurnDeadline = at.Add(turnTimeout)
	all := []string{}
	for _, a := range Athletes {
		all = append(all, a.ID)
	}
	s.Deck = shuffle(s, all)
	s.DraftStarter = rollOff(s)
	s.Starter = rollOff(s)
	if s.Mode == "random" {
		for _, id := range s.PlayerOrder {
			s.Roster[id].Team = slices.Clone(s.Deck[:4])
			s.Deck = s.Deck[4:]
		}
		s.Phase = "lineup"
	} else {
		s.Phase = "draft"
		draftPool(s)
	}
}

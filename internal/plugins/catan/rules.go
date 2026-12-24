package catan

import (
	"errors"
	"fmt"
)

func debit(s *State, id string, cost Resources) error {
	p := s.Roster[id]
	if p == nil || !p.Resources.Has(cost) {
		return errors.New("资源不足")
	}
	for i, n := range cost {
		p.Resources[i] -= n
		s.Bank[i] += n
	}
	return nil
}
func phase(s *State, status string) { s.Status = status; s.PhaseVersion++ }
func appendAction(s *State, id, kind string, target int, message string) {
	s.Log = append(s.Log, Action{ID: len(s.Log) + 1, TurnNumber: s.TurnNumber, PlayerID: id, Kind: kind, Target: target, Message: message})
}
func startGame(s *State) {
	s.Round = 1
	s.TurnNumber = 1
	s.SetupOrder = []string{}
	offset := (s.MatchRoundNo - 1 + randomIndex(s, len(s.PlayerOrder))) % len(s.PlayerOrder)
	s.PlayerOrder = append(append([]string{}, s.PlayerOrder[offset:]...), s.PlayerOrder[:offset]...)
	s.SetupOrder = append(s.SetupOrder, s.PlayerOrder...)
	for i := len(s.PlayerOrder) - 1; i >= 0; i-- {
		s.SetupOrder = append(s.SetupOrder, s.PlayerOrder[i])
	}
	s.CurrentPlayer = s.SetupOrder[0]
	s.SetupIndex = 0
	s.SetupVertex = -1
	phase(s, StatusSettlement)
}
func build(s *State, id, kind string, target int) error {
	valid := false
	cost := Resources{}
	for _, option := range legalBuilds(s, id) {
		if option.Kind == kind && option.Target == target {
			valid = true
			cost = option.Cost
			break
		}
	}
	if !valid {
		return errors.New("当前不能在此位置建造，或资源不足")
	}
	if err := debit(s, id, cost); err != nil {
		return err
	}
	initial := s.Status == StatusSettlement || s.Status == StatusRoad
	if kind == "road" {
		s.Board.Edges[target].Owner = id
	} else {
		v := &s.Board.Vertices[target]
		v.Owner = id
		if kind == "city" {
			v.Level = 2
		} else {
			v.Level = 1
		}
	}
	appendAction(s, id, "build_"+kind, target, "建造"+map[string]string{"road": "道路", "settlement": "村庄", "city": "城市"}[kind])
	if initial {
		if s.Status == StatusSettlement {
			s.SetupVertex = target
			if s.SetupIndex >= len(s.PlayerOrder) {
				for _, hex := range s.Board.Vertices[target].Hexes {
					resource := s.Board.Tiles[hex].Resource
					if resource >= 0 && s.Bank[resource] > 0 {
						s.Roster[id].Resources[resource]++
						s.Bank[resource]--
					}
				}
			}
			phase(s, StatusRoad)
		} else {
			s.SetupIndex++
			s.SetupVertex = -1
			if s.SetupIndex < len(s.SetupOrder) {
				s.CurrentPlayer = s.SetupOrder[s.SetupIndex]
				phase(s, StatusSettlement)
			} else {
				s.CurrentPlayer = s.PlayerOrder[0]
				phase(s, StatusRoll)
			}
		}
	} else if s.Status == StatusFreeRoads {
		s.FreeRoads--
		if s.FreeRoads <= 0 || len(legalBuilds(s, id)) == 0 {
			s.FreeRoads = 0
			phase(s, s.ResumePhase)
		}
	}
	updateAchievements(s)
	return nil
}
func produce(s *State, total int) {
	needs := map[string]Resources{}
	for _, id := range s.PlayerOrder {
		needs[id] = Resources{}
	}
	for _, tile := range s.Board.Tiles {
		if tile.Resource < 0 || tile.ID == s.Robber || tile.Number != total {
			continue
		}
		for _, v := range tile.Vertices {
			node := s.Board.Vertices[v]
			if node.Owner != "" {
				r := needs[node.Owner]
				r[tile.Resource] += node.Level
				needs[node.Owner] = r
			}
		}
	}
	for resource := 0; resource < 5; resource++ {
		sum, recipients := 0, []string{}
		for _, id := range s.PlayerOrder {
			n := needs[id][resource]
			sum += n
			if n > 0 {
				recipients = append(recipients, id)
			}
		}
		if sum > s.Bank[resource] && len(recipients) > 1 {
			continue
		}
		for _, id := range recipients {
			n := min(needs[id][resource], s.Bank[resource])
			s.Roster[id].Resources[resource] += n
			s.Bank[resource] -= n
		}
	}
}
func roll(s *State, id string) error {
	if s.Status != StatusRoll || s.CurrentPlayer != id {
		return errors.New("当前不能掷骰")
	}
	s.Dice = [2]int{randomIndex(s, 6) + 1, randomIndex(s, 6) + 1}
	total := s.Dice[0] + s.Dice[1]
	appendAction(s, id, "roll", total, fmt.Sprintf("掷出 %d + %d = %d", s.Dice[0], s.Dice[1], total))
	if total != 7 {
		produce(s, total)
		phase(s, StatusAction)
		return nil
	}
	s.ResumePhase = StatusAction
	s.Discards = map[string]int{}
	for _, player := range s.PlayerOrder {
		n := s.Roster[player].Resources.Total()
		if n > 7 {
			s.Discards[player] = n / 2
		}
	}
	if len(s.Discards) > 0 {
		phase(s, StatusDiscard)
	} else {
		phase(s, StatusRobber)
	}
	return nil
}
func endTurn(s *State, id string) error {
	if s.Status != StatusAction || s.CurrentPlayer != id {
		return errors.New("请先完成本回合操作")
	}
	s.Offer = nil
	appendAction(s, id, "end_turn", 0, "结束回合")
	index := 0
	for i, player := range s.PlayerOrder {
		if player == id {
			index = i
			break
		}
	}
	index = (index + 1) % len(s.PlayerOrder)
	if index == 0 {
		s.Round++
	}
	s.CurrentPlayer = s.PlayerOrder[index]
	s.TurnNumber++
	s.Dice = [2]int{}
	p := s.Roster[s.CurrentPlayer]
	for i, n := range p.NewDevelopment {
		p.Development[i] += n
		p.NewDevelopment[i] = 0
	}
	p.UsedDevelopment = false
	phase(s, StatusRoll)
	return nil
}
func validateState(s *State) error {
	if s == nil || s.RoomID == "" || s.OwnerID == "" || s.RandomSeed == 0 || (s.MaxPlayers != 3 && s.MaxPlayers != 4) || (s.Visibility != "public" && s.Visibility != "private") || s.Roster == nil || s.Discards == nil {
		return errors.New("invalid Catan state")
	}
	switch s.Status {
	case StatusMatch, StatusWaiting, StatusSettlement, StatusRoad, StatusRoll, StatusAction, StatusDiscard, StatusRobber, StatusSteal, StatusFreeRoads, StatusEnd:
	default:
		return errors.New("invalid Catan phase")
	}
	if err := validateBoard(s.Board); err != nil {
		return err
	}
	if len(s.Roster) != len(s.PlayerOrder) || len(s.Roster) > s.MaxPlayers {
		return errors.New("invalid Catan roster")
	}
	seats := map[int]bool{}
	ids := map[string]bool{}
	total := s.Bank
	cards := s.PlayedCards
	for _, id := range s.PlayerOrder {
		p := s.Roster[id]
		if p == nil || ids[id] || p.PlayerID != id || seats[p.SeatIndex] || p.SeatIndex < 0 || p.SeatIndex >= s.MaxPlayers {
			return errors.New("invalid Catan player")
		}
		ids[id] = true
		seats[p.SeatIndex] = true
		for i, n := range p.Resources {
			if n < 0 {
				return errors.New("negative resources")
			}
			total[i] += n
		}
		for i, n := range p.Development {
			if n < 0 || p.NewDevelopment[i] < 0 {
				return errors.New("negative cards")
			}
			cards[i] += n + p.NewDevelopment[i]
		}
		roads, settlements, cities := pieces(s, id)
		if roads > 15 || settlements > 5 || cities > 4 {
			return errors.New("Catan piece limit exceeded")
		}
	}
	for i, n := range total {
		if s.Bank[i] < 0 || n != 19 {
			return errors.New("Catan resources are not conserved")
		}
	}
	for _, card := range s.Deck {
		if card < 0 || card > 4 {
			return errors.New("invalid development card")
		}
		cards[card]++
	}
	if cards != (Resources{14, 2, 2, 2, 5}) {
		return errors.New("Catan development cards are not conserved")
	}
	for _, v := range s.Board.Vertices {
		if v.Owner != "" && s.Roster[v.Owner] == nil {
			return errors.New("unknown building owner")
		}
	}
	for _, e := range s.Board.Edges {
		if e.Owner != "" && s.Roster[e.Owner] == nil {
			return errors.New("unknown road owner")
		}
	}
	if s.Status != StatusMatch && (len(s.Roster) < 3) {
		return errors.New("Catan requires three players")
	}
	if s.Status != StatusMatch && s.Status != StatusWaiting && (s.Roster[s.CurrentPlayer] == nil || s.TurnNumber < 1 || s.PhaseVersion < 1 || s.Robber < 0 || s.Robber >= 19) {
		return errors.New("invalid Catan active turn")
	}
	if (s.Status == StatusEnd) != (s.Result != nil) {
		return errors.New("invalid Catan result")
	}
	return nil
}

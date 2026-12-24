package catan

import "errors"

func buyDevelopment(s *State, id string) error {
	if s.Status != StatusAction || s.CurrentPlayer != id || len(s.Deck) == 0 {
		return errors.New("当前不能购买发展卡")
	}
	if err := debit(s, id, costs["development"]); err != nil {
		return err
	}
	last := len(s.Deck) - 1
	card := s.Deck[last]
	s.Deck = s.Deck[:last]
	s.Roster[id].NewDevelopment[card]++
	appendAction(s, id, "buy_development", 0, "购买一张发展卡")
	return nil
}
func discard(s *State, id string, resources Resources) error {
	n := s.Discards[id]
	if s.Status != StatusDiscard || n <= 0 || resources.Total() != n || !s.Roster[id].Resources.Has(resources) {
		return errors.New("请选择应弃的准确资源数量")
	}
	if err := debit(s, id, resources); err != nil {
		return err
	}
	delete(s.Discards, id)
	appendAction(s, id, "discard", n, "完成强制弃牌")
	if len(s.Discards) == 0 {
		phase(s, StatusRobber)
	}
	return nil
}
func victims(s *State, id string) []string {
	out := []string{}
	if s.Robber < 0 || s.Robber >= len(s.Board.Tiles) {
		return out
	}
	adjacent := map[string]bool{}
	for _, v := range s.Board.Tiles[s.Robber].Vertices {
		owner := s.Board.Vertices[v].Owner
		if owner != "" && owner != id {
			adjacent[owner] = true
		}
	}
	for _, player := range s.PlayerOrder {
		if adjacent[player] && resourceCount(s, player) > 0 {
			out = append(out, player)
		}
	}
	return out
}
func moveRobber(s *State, id string, target int) error {
	if s.Status != StatusRobber || s.CurrentPlayer != id || target < 0 || target >= len(s.Board.Tiles) || target == s.Robber {
		return errors.New("请选择另一块地形")
	}
	s.Robber = target
	appendAction(s, id, "move_robber", target, "移动强盗")
	if len(victims(s, id)) == 0 {
		phase(s, s.ResumePhase)
	} else {
		phase(s, StatusSteal)
	}
	return nil
}
func steal(s *State, id, other string) error {
	if s.Status != StatusSteal || s.CurrentPlayer != id {
		return errors.New("当前不能偷取资源")
	}
	valid := false
	for _, victim := range victims(s, id) {
		valid = valid || victim == other
	}
	if !valid {
		return errors.New("请选择有资源的相邻对手")
	}
	n := randomIndex(s, s.Roster[other].Resources.Total())
	for resource, count := range s.Roster[other].Resources {
		if n < count {
			s.Roster[other].Resources[resource]--
			s.Roster[id].Resources[resource]++
			break
		}
		n -= count
	}
	appendAction(s, id, "steal", 0, "随机取得一张资源")
	phase(s, s.ResumePhase)
	return nil
}
func playDevelopment(s *State, id string, card int, resources Resources, target int) error {
	p := s.Roster[id]
	if p == nil || s.CurrentPlayer != id || (s.Status != StatusRoll && s.Status != StatusAction) || card < 0 || card >= VictoryPoint || p.UsedDevelopment || p.Development[card] <= 0 {
		return errors.New("当前不能打出此发展卡")
	}
	switch card {
	case Knight:
		s.ResumePhase = s.Status
		p.Knights++
		phase(s, StatusRobber)
	case RoadBuilding:
		s.ResumePhase = s.Status
		phase(s, StatusFreeRoads)
		s.FreeRoads = 2
		if len(legalBuilds(s, id)) == 0 {
			return errors.New("没有可建造的道路")
		}
	case Plenty:
		if resources.Total() != 2 || !s.Bank.Has(resources) {
			return errors.New("请选择银行可提供的两张资源")
		}
		for i, n := range resources {
			p.Resources[i] += n
			s.Bank[i] -= n
		}
	case Monopoly:
		if target < 0 || target > 4 {
			return errors.New("请选择一种资源")
		}
		for _, other := range s.PlayerOrder {
			if other != id {
				n := s.Roster[other].Resources[target]
				p.Resources[target] += n
				s.Roster[other].Resources[target] = 0
			}
		}
	}
	p.Development[card]--
	s.PlayedCards[card]++
	p.UsedDevelopment = true
	updateAchievements(s)
	appendAction(s, id, "play_development", card, "打出"+[]string{"骑士", "修路", "丰收", "垄断"}[card])
	return nil
}

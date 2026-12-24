package carcassonne

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

func randomIndex(s *State, n int) int {
	s.RandomCounter++
	z := s.RandomSeed + s.RandomCounter*0x9e3779b97f4a7c15
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	z ^= z >> 31
	return int(z % uint64(n))
}
func start(s *State) {
	s.Board = []Tile{{0, 0, "D", 0}}
	s.Deck = []string{}
	for id := 'A'; id <= 'X'; id++ {
		d := Tiles[string(id)]
		n := d.Count
		if id == 'D' {
			n--
		}
		for i := 0; i < n; i++ {
			s.Deck = append(s.Deck, d.ID)
		}
	}
	for i := len(s.Deck) - 1; i > 0; i-- {
		j := randomIndex(s, i+1)
		s.Deck[i], s.Deck[j] = s.Deck[j], s.Deck[i]
	}
	s.TurnNumber = 1
	s.CurrentPlayer = s.PlayerOrder[(s.MatchRoundNo-1)%len(s.PlayerOrder)]
	draw(s)
}
func draw(s *State) {
	s.Status = StatusPlace
	s.LastTile = nil
	s.CurrentTile = ""
	for s.DrawIndex < len(s.Deck) {
		s.CurrentTile = s.Deck[s.DrawIndex]
		s.DrawIndex++
		if len(legalMoves(s, s.CurrentPlayer)) > 0 {
			return
		}
		s.Discard = append(s.Discard, s.CurrentTile)
		s.Log = append(s.Log, Action{ID: len(s.Log) + 1, TurnNumber: s.TurnNumber, PlayerID: s.CurrentPlayer, Kind: "discard"})
	}
	settle(s, true)
	finish(s)
}
func place(s *State, id string, m Move, auto bool) error {
	if s.Status != StatusPlace || id != s.CurrentPlayer || m.TurnNumber != s.TurnNumber {
		return errors.New("地块操作已过期或不是你的回合")
	}
	t := Tile{m.X, m.Y, s.CurrentTile, m.Rot}
	if !match(s.Board, t) {
		return errors.New("地块必须相邻且所有地形边匹配")
	}
	s.Board = append(s.Board, t)
	s.LastTile = &t
	s.CurrentTile = ""
	s.Status = StatusClaim
	s.Log = append(s.Log, Action{ID: len(s.Log) + 1, TurnNumber: s.TurnNumber, PlayerID: id, Kind: "place", Tile: &t, Automatic: auto})
	return nil
}
func claim(s *State, id string, m ClaimMove, auto bool) error {
	if s.Status != StatusClaim || id != s.CurrentPlayer || m.TurnNumber != s.TurnNumber {
		return errors.New("随从操作已过期或不是你的回合")
	}
	if m.Feature != "" {
		allowed := false
		for _, o := range claimOptions(s, id) {
			if o.Feature.ID == m.Feature && o.Available {
				allowed = true
			}
		}
		if !allowed {
			return errors.New("不能在已占领区域或没有随从时驻守")
		}
		s.Claims = append(s.Claims, Claim{s.LastTile.X, s.LastTile.Y, m.Feature, id})
		s.Roster[id].Supply--
	}
	s.Log = append(s.Log, Action{ID: len(s.Log) + 1, TurnNumber: s.TurnNumber, PlayerID: id, Kind: "claim", Feature: m.Feature, Automatic: auto})
	settle(s, false)
	s.Status = StatusScore
	if s.DrawIndex >= len(s.Deck) {
		settle(s, true)
		finish(s)
	}
	return nil
}
func settle(s *State, final bool) {
	if !final {
		s.Awards = []Award{}
	}
	seen := map[string]bool{}
	returned := map[string]bool{}
	for _, c := range s.Claims {
		k := partKey(c.X, c.Y, c.Feature)
		if seen[k] {
			continue
		}
		r := region(s.Board, c.X, c.Y, c.Feature)
		for _, p := range r.Parts {
			seen[p.Key] = true
		}
		if !final && !r.Complete {
			continue
		}
		kind := strings.Split(c.Feature, ":")[0]
		group := regionClaims(s, r)
		counts := map[string]int{}
		maximum := 0
		for _, a := range group {
			counts[a.Owner]++
			maximum = max(maximum, counts[a.Owner])
		}
		winners := []string{}
		for _, id := range s.PlayerOrder {
			if counts[id] == maximum && maximum > 0 {
				winners = append(winners, id)
			}
		}
		points := len(r.Tiles)
		cities := 0
		if kind == "city" {
			mult := 2
			if !r.Complete {
				mult = 1
			}
			points = (len(r.Tiles) + r.Shields) * mult
		}
		if kind == "field" {
			cities = fieldCities(s.Board, r)
			points = cities * 3
		}
		for _, id := range winners {
			p := s.Roster[id]
			p.Score += points
			p.Breakdown[kind] += points
		}
		for _, a := range group {
			s.Roster[a.Owner].Supply++
			returned[partKey(a.X, a.Y, a.Feature)] = true
		}
		s.Awards = append(s.Awards, Award{kind, points, winners, group, r, cities})
	}
	rest := []Claim{}
	for _, c := range s.Claims {
		if !returned[partKey(c.X, c.Y, c.Feature)] {
			rest = append(rest, c)
		}
	}
	s.Claims = rest
}
func nextTurn(s *State) error {
	if s.Status != StatusScore {
		return errors.New("回合计分尚未完成")
	}
	for i, id := range s.PlayerOrder {
		if id == s.CurrentPlayer {
			s.CurrentPlayer = s.PlayerOrder[(i+1)%len(s.PlayerOrder)]
			break
		}
	}
	s.TurnNumber++
	s.Awards = []Award{}
	draw(s)
	return nil
}
func finish(s *State) {
	ids := append([]string{}, s.PlayerOrder...)
	sort.SliceStable(ids, func(i, j int) bool { return s.Roster[ids[i]].Score > s.Roster[ids[j]].Score })
	s.Result = &Result{WinnerIDs: []string{}, Scores: map[string]int{}, Ranks: map[string]int{}, Turns: s.TurnNumber, Reason: "tiles_exhausted"}
	rank := 1
	for i, id := range ids {
		if i > 0 && s.Roster[id].Score != s.Roster[ids[i-1]].Score {
			rank = i + 1
		}
		s.Result.Scores[id] = s.Roster[id].Score
		s.Result.Ranks[id] = rank
		if rank == 1 {
			s.Result.WinnerIDs = append(s.Result.WinnerIDs, id)
		}
	}
	s.Status = StatusEnd
	s.CurrentPlayer = ""
	s.CurrentTile = ""
}
func validateState(s *State) error {
	if s.RandomSeed == 0 || s.MaxPlayers < 2 || s.MaxPlayers > 5 || s.Roster == nil || len(s.PlayerOrder) != len(s.Roster) || len(s.Roster) > s.MaxPlayers {
		return errors.New("invalid Carcassonne room state")
	}
	if s.Visibility != "public" && s.Visibility != "private" {
		return errors.New("invalid visibility")
	}
	switch s.Status {
	case StatusMatch, StatusWaiting, StatusPlace, StatusClaim, StatusScore, StatusEnd:
	default:
		return errors.New("invalid phase")
	}
	ids := map[string]bool{}
	seats := map[int]bool{}
	for _, id := range s.PlayerOrder {
		p := s.Roster[id]
		if p == nil || p.PlayerID != id || ids[id] || p.SeatIndex < 0 || p.SeatIndex >= s.MaxPlayers || seats[p.SeatIndex] || p.Supply < 0 || p.Supply > 7 || p.Score < 0 || p.Breakdown == nil {
			return errors.New("invalid roster")
		}
		ids[id] = true
		seats[p.SeatIndex] = true
		sum := 0
		for _, v := range p.Breakdown {
			if v < 0 {
				return errors.New("negative score")
			}
			sum += v
		}
		if sum != p.Score {
			return errors.New("score breakdown mismatch")
		}
	}
	positions := map[string]bool{}
	for i, t := range s.Board {
		k := coord(t.X, t.Y)
		if positions[k] || t.Rot < 0 || t.Rot > 3 {
			return errors.New("invalid board")
		}
		if _, ok := Tiles[t.Type]; !ok {
			return errors.New("unknown tile")
		}
		if i > 0 && !match(s.Board[:i], t) {
			return errors.New("disconnected or mismatched board")
		}
		positions[k] = true
	}
	claims := map[string]bool{}
	for _, c := range s.Claims {
		p := s.Roster[c.Owner]
		r := region(s.Board, c.X, c.Y, c.Feature)
		k := partKey(c.X, c.Y, c.Feature)
		if p == nil || len(r.Parts) == 0 || claims[k] {
			return errors.New("invalid claim")
		}
		claims[k] = true
	}
	for _, id := range s.PlayerOrder {
		n := 0
		for _, c := range s.Claims {
			if c.Owner == id {
				n++
			}
		}
		if n+s.Roster[id].Supply != 7 {
			return errors.New("meeple inventory mismatch")
		}
	}
	if s.Status == StatusMatch || s.Status == StatusWaiting {
		if len(s.Board) != 0 || len(s.Deck) != 0 {
			return errors.New("preparation has a board")
		}
		return nil
	}
	if len(s.PlayerOrder) < 2 || len(s.Deck) != 71 || s.DrawIndex < 1 || s.DrawIndex > 71 || len(s.Board) < 1 || s.Board[0] != (Tile{0, 0, "D", 0}) || s.GameStartTime.IsZero() {
		return errors.New("invalid running state")
	}
	counts := map[string]int{"D": 1}
	for _, id := range s.Deck {
		counts[id]++
	}
	for id, d := range Tiles {
		if counts[id] != d.Count {
			return fmt.Errorf("tile %s inventory mismatch", id)
		}
	}
	drawn := map[string]int{}
	for _, id := range s.Deck[:s.DrawIndex] {
		drawn[id]++
	}
	used := map[string]int{}
	for _, t := range s.Board[1:] {
		used[t.Type]++
	}
	for _, id := range s.Discard {
		used[id]++
	}
	if s.CurrentTile != "" {
		used[s.CurrentTile]++
	}
	for id, n := range drawn {
		if used[id] != n {
			return errors.New("drawn tile inventory mismatch")
		}
	}
	if s.Status != StatusEnd && s.Roster[s.CurrentPlayer] == nil {
		return errors.New("missing current player")
	}
	if s.Status == StatusPlace && (s.CurrentTile == "" || len(legalMoves(s, s.CurrentPlayer)) == 0) {
		return errors.New("no legal placement")
	}
	if (s.Status == StatusClaim || s.Status == StatusScore) && s.LastTile == nil {
		return errors.New("missing last tile")
	}
	if s.Status == StatusEnd && (s.Result == nil || len(s.Claims) > 0) {
		return errors.New("missing final settlement")
	}
	return nil
}

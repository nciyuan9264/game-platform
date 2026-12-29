package azul

import (
	"errors"
	"fmt"
	"sort"
	"time"
)

func randomIndex(s *State, n int) int {
	s.RandomCounter++
	z := s.RandomSeed + s.RandomCounter*0x9e3779b97f4a7c15
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	z ^= z >> 31
	return int(z % uint64(n))
}
func shuffle(s *State, tiles []int) {
	for i := len(tiles) - 1; i > 0; i-- {
		j := randomIndex(s, i+1)
		tiles[i], tiles[j] = tiles[j], tiles[i]
	}
}
func deal(s *State) {
	s.Factories = make([][]int, len(s.PlayerOrder)*2+1)
	for i := range s.Factories {
		s.Factories[i] = []int{}
		for j := 0; j < 4; j++ {
			if len(s.Bag) == 0 && len(s.Discard) > 0 {
				s.Bag = s.Discard
				s.Discard = []int{}
				shuffle(s, s.Bag)
			}
			if len(s.Bag) > 0 {
				last := len(s.Bag) - 1
				s.Factories[i] = append(s.Factories[i], s.Bag[last])
				s.Bag = s.Bag[:last]
			}
		}
	}
	s.Center = []int{}
	s.FirstAvailable = true
}
func sourceTiles(s *State, source int) []int {
	if source == -1 {
		return s.Center
	}
	if source < 0 || source >= len(s.Factories) {
		return nil
	}
	return s.Factories[source]
}
func previewMove(s *State, id string, m TakeTiles) (MoveOption, bool) {
	out := MoveOption{TakeTiles: m, Horizontal: 1, Vertical: 1}
	if m.Color < 0 || m.Color > 4 || m.Source < -1 || m.Source >= len(s.Factories) || m.Row < -1 || m.Row > 4 {
		return out, false
	}
	player := s.Roster[id]
	if player == nil {
		return out, false
	}
	b := player.Board
	for _, c := range sourceTiles(s, m.Source) {
		if c == m.Color {
			out.Count++
		}
	}
	if out.Count == 0 {
		return out, false
	}
	if m.Row >= 0 {
		l := b.Lines[m.Row]
		if l.Count == m.Row+1 || (l.Count > 0 && l.Color != m.Color) || b.Wall[m.Row][wallColumn(m.Row, m.Color)] {
			return out, false
		}
		out.Placed = min(out.Count, m.Row+1-l.Count)
		out.Complete = l.Count+out.Placed == m.Row+1
		if out.Complete {
			wall := b.Wall
			for r := 0; r < m.Row; r++ {
				if b.Lines[r].Count == r+1 {
					wall[r][wallColumn(r, b.Lines[r].Color)] = true
				}
			}
			col := wallColumn(m.Row, m.Color)
			wall[m.Row][col] = true
			out.Points, out.Horizontal, out.Vertical = scoreTile(wall, m.Row, col)
		}
	}
	out.Overflow = out.Count - out.Placed
	out.First = m.Source == -1 && s.FirstAvailable
	extra := out.Overflow
	if out.First {
		extra++
	}
	out.Penalty = floorPenalty(len(b.Floor)+extra) - floorPenalty(len(b.Floor))
	return out, true
}
func legalMoves(s *State, id string) []MoveOption {
	out := []MoveOption{}
	if s.Status != StatusDraft || s.CurrentPlayer != id {
		return out
	}
	for source := -1; source < len(s.Factories); source++ {
		for color := 0; color < 5; color++ {
			for row := -1; row < 5; row++ {
				if option, ok := previewMove(s, id, TakeTiles{source, color, row}); ok {
					out = append(out, option)
				}
			}
		}
	}
	return out
}
func addFloor(s *State, b *Board, color int) {
	if len(b.Floor) < 7 {
		b.Floor = append(b.Floor, color)
	} else if color < 5 {
		s.Discard = append(s.Discard, color)
	}
}
func takeTiles(s *State, id string, m TakeTiles, automatic bool) error {
	if s.Status != StatusDraft || s.CurrentPlayer != id {
		return errors.New("not your drafting turn")
	}
	option, ok := previewMove(s, id, m)
	if !ok {
		return errors.New("invalid tile source, color or pattern line")
	}
	b := &s.Roster[id].Board
	if m.Source == -1 {
		rest := []int{}
		for _, c := range s.Center {
			if c != m.Color {
				rest = append(rest, c)
			}
		}
		s.Center = rest
		if option.First {
			s.FirstAvailable = false
			s.NextStarter = id
			addFloor(s, b, 5)
		}
	} else {
		for _, c := range s.Factories[m.Source] {
			if c != m.Color {
				s.Center = append(s.Center, c)
			}
		}
		s.Factories[m.Source] = []int{}
	}
	if m.Row >= 0 {
		b.Lines[m.Row].Color = m.Color
		b.Lines[m.Row].Count += option.Placed
	}
	for i := 0; i < option.Overflow; i++ {
		addFloor(s, b, m.Color)
	}
	s.Log = append(s.Log, Action{ID: len(s.Log) + 1, Round: s.Round, PlayerID: id, Kind: "take", TakeTiles: m, Count: option.Count, Placed: option.Placed, Overflow: option.Overflow, First: option.First, Automatic: automatic})
	s.TurnNumber++
	if len(s.Center) == 0 {
		empty := true
		for _, factory := range s.Factories {
			empty = empty && len(factory) == 0
		}
		if empty {
			settleRound(s)
			return nil
		}
	}
	for i, p := range s.PlayerOrder {
		if p == id {
			s.CurrentPlayer = s.PlayerOrder[(i+1)%len(s.PlayerOrder)]
			break
		}
	}
	return nil
}
func nextRound(s *State) error {
	if s.Status != StatusRoundResult {
		return errors.New("round result is not available")
	}
	s.Round++
	s.NextRoundReady = nil
	s.TransitionDeadline = time.Time{}
	s.CurrentPlayer = s.NextStarter
	s.RoundResults = map[string]RoundResult{}
	s.Status = StatusDraft
	deal(s)
	return nil
}

func roundHumans(s *State) []string {
	ids := []string{}
	for _, id := range s.PlayerOrder {
		if p := s.Roster[id]; p != nil && !p.AI {
			ids = append(ids, id)
		}
	}
	return ids
}

// A confirmation belongs to this seated human, never to an AI or the owner
// on behalf of someone else. Offline humans remain required until reconnect.
func confirmNextRound(s *State, id string) error {
	if s.Status != StatusRoundResult {
		return errors.New("round result is not available")
	}
	p := s.Roster[id]
	if p == nil {
		return errors.New("player is not seated")
	}
	humans := roundHumans(s)
	if len(humans) == 0 {
		return nextRound(s)
	}
	if p.AI {
		return errors.New("only human players confirm the next round")
	}
	if s.NextRoundReady == nil {
		s.NextRoundReady = map[string]bool{}
	}
	s.NextRoundReady[id] = true
	s.TransitionDeadline = time.Time{}
	for _, human := range humans {
		if !s.NextRoundReady[human] {
			return nil
		}
	}
	return nextRound(s)
}
func finish(s *State) {
	ids := append([]string{}, s.PlayerOrder...)
	sort.SliceStable(ids, func(i, j int) bool {
		a, b := s.Roster[ids[i]].Board, s.Roster[ids[j]].Board
		if a.Score != b.Score {
			return a.Score > b.Score
		}
		return wallBonus(a).Rows > wallBonus(b).Rows
	})
	s.Result = &Result{WinnerIDs: []string{}, Scores: map[string]int{}, Ranks: map[string]int{}, Rounds: s.Round, Reason: "completed_row"}
	rank := 1
	for i, id := range ids {
		b := s.Roster[id].Board
		if i > 0 {
			previous := s.Roster[ids[i-1]].Board
			if b.Score != previous.Score || wallBonus(b).Rows != wallBonus(previous).Rows {
				rank = i + 1
			}
		}
		s.Result.Scores[id] = b.Score
		s.Result.Ranks[id] = rank
		if rank == 1 {
			s.Result.WinnerIDs = append(s.Result.WinnerIDs, id)
		}
	}
	s.Status = StatusEnd
	s.CurrentPlayer = ""
}
func validateState(s *State) error {
	if s.RandomSeed == 0 || s.MaxPlayers < 2 || s.MaxPlayers > 4 || s.Roster == nil || len(s.PlayerOrder) != len(s.Roster) || len(s.Roster) > s.MaxPlayers {
		return errors.New("invalid Azul room state")
	}
	if s.Visibility != "public" && s.Visibility != "private" {
		return errors.New("invalid visibility")
	}
	switch s.Status {
	case StatusMatch, StatusWaiting, StatusDraft, StatusRoundResult, StatusEnd:
	default:
		return errors.New("invalid Azul phase")
	}
	seen := map[int]bool{}
	ids := map[string]bool{}
	counts := [5]int{}
	markers := 0
	add := func(c int) error {
		if c < 0 || c > 4 {
			return errors.New("invalid tile color")
		}
		counts[c]++
		return nil
	}
	for _, id := range s.PlayerOrder {
		p := s.Roster[id]
		if p == nil || p.PlayerID != id || ids[id] || p.SeatIndex < 0 || p.SeatIndex >= s.MaxPlayers || seen[p.SeatIndex] {
			return errors.New("invalid Azul roster")
		}
		ids[id] = true
		seen[p.SeatIndex] = true
		b := p.Board
		if b.Score < 0 || len(b.Floor) > 7 {
			return errors.New("invalid Azul board")
		}
		for r, l := range b.Lines {
			if l.Count < 0 || l.Count > r+1 || (l.Count == 0 && l.Color != -1) || (l.Count > 0 && (l.Color < 0 || l.Color > 4)) {
				return errors.New("invalid pattern line")
			}
			if l.Count > 0 {
				if b.Wall[r][wallColumn(r, l.Color)] {
					return errors.New("pattern line duplicates wall color")
				}
				counts[l.Color] += l.Count
			}
			for c, full := range b.Wall[r] {
				if full {
					counts[wallColor(r, c)]++
				}
			}
		}
		for _, c := range b.Floor {
			if c == 5 {
				markers++
			} else if err := add(c); err != nil {
				return err
			}
		}
	}
	if markers > 1 || (s.FirstAvailable && markers > 0) {
		return errors.New("invalid first player marker")
	}
	for _, tiles := range [][]int{s.Bag, s.Discard, s.Center} {
		for _, c := range tiles {
			if err := add(c); err != nil {
				return err
			}
		}
	}
	for _, factory := range s.Factories {
		if len(factory) > 4 {
			return errors.New("invalid factory")
		}
		for _, c := range factory {
			if err := add(c); err != nil {
				return err
			}
		}
	}
	if s.Status == StatusMatch || s.Status == StatusWaiting {
		if s.Round != 0 {
			return errors.New("preparation contains a running round")
		}
		return nil
	}
	if len(s.PlayerOrder) < 2 || len(s.Factories) != len(s.PlayerOrder)*2+1 || s.Round < 1 || s.NextStarter == "" || s.Roster[s.NextStarter] == nil {
		return errors.New("invalid running state")
	}
	for color, count := range counts {
		if count != 20 {
			return fmt.Errorf("color %d inventory is %d, expected 20", color, count)
		}
	}
	if s.Status == StatusDraft && (s.CurrentPlayer == "" || s.Roster[s.CurrentPlayer] == nil || len(legalMoves(s, s.CurrentPlayer)) == 0) {
		return errors.New("drafting has no legal active move")
	}
	if s.Status == StatusEnd && s.Result == nil {
		return errors.New("missing final result")
	}
	return nil
}

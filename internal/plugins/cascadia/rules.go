package cascadia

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
	return int((z ^ (z >> 31)) % uint64(n))
}
func shuffleTiles(s *State, tiles []Tile) {
	for i := len(tiles) - 1; i > 0; i-- {
		j := randomIndex(s, i+1)
		tiles[i], tiles[j] = tiles[j], tiles[i]
	}
}
func drawAnimal(s *State) string {
	i := randomIndex(s, len(s.Bag))
	a := s.Bag[i]
	s.Bag = append(s.Bag[:i], s.Bag[i+1:]...)
	return a
}
func drawTile(s *State) Tile { i := len(s.Deck) - 1; t := s.Deck[i]; s.Deck = s.Deck[:i]; return t }
func overpopulation(s *State) []int {
	counts := map[string][]int{}
	for i, a := range s.MarketAnimals {
		counts[a] = append(counts[a], i)
	}
	for _, a := range animals {
		if len(counts[a]) >= 3 {
			return counts[a]
		}
	}
	return []int{}
}
func replaceWildlife(s *State, indices []int) error {
	wiped := []string{}
	replace := func(indices []int) error {
		if len(s.Bag) < len(indices) {
			return errors.New("wildlife supply cannot resolve overpopulation")
		}
		for _, i := range indices {
			wiped = append(wiped, s.MarketAnimals[i])
		}
		for _, i := range indices {
			s.MarketAnimals[i] = drawAnimal(s)
		}
		return nil
	}
	if err := replace(indices); err != nil {
		return err
	}
	for len(overpopulation(s)) == 4 {
		// A finite bag containing only one species cannot be made more diverse.
		diverse := false
		for _, a := range s.Bag {
			if a != s.MarketAnimals[0] {
				diverse = true
				break
			}
		}
		if !diverse {
			break
		}
		if err := replace([]int{0, 1, 2, 3}); err != nil {
			return err
		}
	}
	s.Bag = append(s.Bag, wiped...)
	return nil
}
func resolveFour(s *State) error {
	if len(overpopulation(s)) == 4 {
		return replaceWildlife(s, []int{0, 1, 2, 3})
	}
	return nil
}
func startGame(s *State) error {
	s.Deck = append([]Tile{}, catalog.Tiles...)
	shuffleTiles(s, s.Deck)
	n := len(s.PlayerOrder)*20 + 3
	if len(s.PlayerOrder) == 1 {
		n = 43
	}
	s.Deck = s.Deck[:n]
	starters := []int{0, 1, 2, 3, 4}
	for i := len(starters) - 1; i > 0; i-- {
		j := randomIndex(s, i+1)
		starters[i], starters[j] = starters[j], starters[i]
	}
	for i, id := range s.PlayerOrder {
		p := s.Roster[id]
		p.Board = []Cell{}
		for j, t := range catalog.Starters[starters[i]] {
			p.Board = append(p.Board, Cell{Tile: t, Point: []Point{{0, 0}, {1, 0}, {0, 1}}[j]})
		}
	}
	s.Bag = []string{}
	for _, a := range animals {
		for i := 0; i < 20; i++ {
			s.Bag = append(s.Bag, a)
		}
	}
	s.MarketTiles = []Tile{}
	s.MarketAnimals = []string{}
	for i := 0; i < 4; i++ {
		s.MarketTiles = append(s.MarketTiles, drawTile(s))
		s.MarketAnimals = append(s.MarketAnimals, drawAnimal(s))
	}
	s.Status = StatusPlaying
	s.TurnNumber = 1
	s.CurrentPlayer = s.PlayerOrder[0]
	return resolveFour(s)
}
func requireTurn(s *State, id string, turn int) error {
	if s.Status != StatusPlaying || s.Roster[id] == nil || s.CurrentPlayer != id || turn != s.TurnNumber {
		return errors.New("turn is stale or not available to this player")
	}
	return nil
}
func validCommit(s *State, id string, m Commit) (Cell, int, error) {
	if err := requireTurn(s, id, m.TurnNumber); err != nil {
		return Cell{}, -1, err
	}
	if m.TileIndex < 0 || m.TileIndex >= 4 || m.AnimalIndex < 0 || m.AnimalIndex >= 4 || m.Rotation < 0 || m.Rotation > 5 {
		return Cell{}, -1, errors.New("invalid market selection or rotation")
	}
	p := s.Roster[id]
	if m.TileIndex != m.AnimalIndex && !m.UseNature || m.UseNature && p.Nature < 1 {
		return Cell{}, -1, errors.New("a nature token is required for this selection")
	}
	occupied := map[Point]bool{}
	for _, c := range p.Board {
		occupied[c.Point] = true
	}
	legal := false
	for _, candidate := range frontier(occupied) {
		legal = legal || candidate == m.Point
	}
	if !legal {
		return Cell{}, -1, errors.New("habitat must touch an existing hex and cannot overlap")
	}
	cell := Cell{Tile: s.MarketTiles[m.TileIndex], Point: m.Point}
	cell.Rotation = m.Rotation
	if m.DiscardAnimal {
		if m.AnimalQ != nil || m.AnimalR != nil {
			return Cell{}, -1, errors.New("discarded wildlife cannot have a placement")
		}
		return cell, -1, nil
	}
	if m.AnimalQ == nil || m.AnimalR == nil {
		return Cell{}, -1, errors.New("wildlife placement or discard is required")
	}
	board := append(append([]Cell{}, p.Board...), cell)
	for i, c := range board {
		if c.Q == *m.AnimalQ && c.R == *m.AnimalR {
			if c.Animal != "" || !contains(c.Wildlife, s.MarketAnimals[m.AnimalIndex]) {
				return Cell{}, -1, errors.New("wildlife does not fit this habitat")
			}
			return cell, i, nil
		}
	}
	return Cell{}, -1, errors.New("wildlife habitat is not on the board")
}
func commit(s *State, id string, m Commit, automatic bool) error {
	cell, animalAt, err := validCommit(s, id, m)
	if err != nil {
		return err
	}
	p := s.Roster[id]
	animal := s.MarketAnimals[m.AnimalIndex]
	if m.UseNature {
		p.Nature--
		s.NatureSupply++
	}
	p.Board = append(p.Board, cell)
	gain := 0
	if animalAt >= 0 {
		p.Board[animalAt].Animal = animal
		if len(p.Board[animalAt].Habitats) == 1 && s.NatureSupply > 0 {
			p.Nature++
			s.NatureSupply--
			gain = 1
		}
	} else {
		s.Bag = append(s.Bag, animal)
	}
	s.Log = append(s.Log, Action{ID: len(s.Log) + 1, TurnNumber: s.TurnNumber, PlayerID: id, Kind: "commit", Move: &m, Cell: &cell, Animal: animal, NatureGain: gain, Automatic: automatic})
	p.Turns++
	s.CompletedTurns++
	s.MarketTiles = append(s.MarketTiles[:m.TileIndex], s.MarketTiles[m.TileIndex+1:]...)
	s.MarketAnimals = append(s.MarketAnimals[:m.AnimalIndex], s.MarketAnimals[m.AnimalIndex+1:]...)
	if s.CompletedTurns == len(s.PlayerOrder)*20 {
		finish(s)
		return nil
	}
	if len(s.PlayerOrder) == 1 {
		s.RemovedTiles = append(s.RemovedTiles, s.MarketTiles[2])
		s.MarketTiles = s.MarketTiles[:2]
		s.RemovedAnimals = append(s.RemovedAnimals, s.MarketAnimals[2])
		s.MarketAnimals = s.MarketAnimals[:2]
		// Solo display drifts away from the draw stacks, then receives two pairs.
		s.MarketTiles = append([]Tile{drawTile(s), drawTile(s)}, s.MarketTiles...)
		s.MarketAnimals = append([]string{drawAnimal(s), drawAnimal(s)}, s.MarketAnimals...)
	} else {
		s.MarketTiles = append(s.MarketTiles, Tile{})
		copy(s.MarketTiles[m.TileIndex+1:], s.MarketTiles[m.TileIndex:])
		s.MarketTiles[m.TileIndex] = drawTile(s)
		s.MarketAnimals = append(s.MarketAnimals, "")
		copy(s.MarketAnimals[m.AnimalIndex+1:], s.MarketAnimals[m.AnimalIndex:])
		s.MarketAnimals[m.AnimalIndex] = drawAnimal(s)
	}
	s.TurnNumber++
	s.FreeRefreshUsed = false
	for i, player := range s.PlayerOrder {
		if player == id {
			s.CurrentPlayer = s.PlayerOrder[(i+1)%len(s.PlayerOrder)]
			break
		}
	}
	return resolveFour(s)
}
func refresh(s *State, id string, m Refresh, automatic bool) error {
	if err := requireTurn(s, id, m.TurnNumber); err != nil {
		return err
	}
	if len(m.Indices) == 0 || len(m.Indices) > 4 {
		return errors.New("select one to four wildlife tokens")
	}
	seen := map[int]bool{}
	for _, i := range m.Indices {
		if i < 0 || i >= 4 || seen[i] {
			return errors.New("invalid wildlife refresh indices")
		}
		seen[i] = true
	}
	if m.UseNature {
		if s.Roster[id].Nature < 1 {
			return errors.New("no nature token available")
		}
		s.Roster[id].Nature--
		s.NatureSupply++
	} else {
		if s.FreeRefreshUsed || len(m.Indices) != 3 {
			return errors.New("free overpopulation refresh unavailable")
		}
		first := s.MarketAnimals[m.Indices[0]]
		for _, i := range m.Indices {
			if s.MarketAnimals[i] != first {
				return errors.New("free refresh requires three matching wildlife")
			}
		}
		s.FreeRefreshUsed = true
	}
	if err := replaceWildlife(s, m.Indices); err != nil {
		return err
	}
	s.Log = append(s.Log, Action{ID: len(s.Log) + 1, TurnNumber: s.TurnNumber, PlayerID: id, Kind: "refresh", Automatic: automatic})
	return nil
}
func finish(s *State) {
	s.Status = StatusEnd
	s.CurrentPlayer = ""
	s.TurnDeadline = time.Time{}
	scores := allScores(s, true)
	ids := append([]string{}, s.PlayerOrder...)
	sort.SliceStable(ids, func(i, j int) bool {
		a, b := scores[ids[i]], scores[ids[j]]
		if a.Total != b.Total {
			return a.Total > b.Total
		}
		return a.Nature > b.Nature
	})
	s.Result = &Result{WinnerIDs: []string{}, Scores: map[string]int{}, Ranks: map[string]int{}, Reason: "twenty_turns"}
	rank := 1
	for i, id := range ids {
		if i > 0 && (scores[id].Total != scores[ids[i-1]].Total || scores[id].Nature != scores[ids[i-1]].Nature) {
			rank = i + 1
		}
		s.Result.Scores[id] = scores[id].Total
		s.Result.Ranks[id] = rank
		if rank == 1 {
			s.Result.WinnerIDs = append(s.Result.WinnerIDs, id)
		}
	}
}
func validateState(s *State) error {
	if s == nil || s.RoomID == "" || s.OwnerID == "" || s.MaxPlayers < 1 || s.MaxPlayers > 4 || s.TurnTimeoutSeconds < 30 || s.TurnTimeoutSeconds > 300 || (s.Visibility != "public" && s.Visibility != "private") {
		return errors.New("invalid Cascadia room state")
	}
	if !contains([]string{StatusMatch, StatusWaiting, StatusPlaying, StatusEnd}, s.Status) {
		return errors.New("invalid game phase")
	}
	if len(s.Roster) != len(s.PlayerOrder) || len(s.Roster) > s.MaxPlayers {
		return errors.New("invalid player order")
	}
	seen := map[string]bool{}
	seats := map[int]bool{}
	turns, nature := 0, s.NatureSupply
	for _, id := range s.PlayerOrder {
		p := s.Roster[id]
		if p == nil || p.PlayerID != id || seen[id] || seats[p.SeatIndex] || p.SeatIndex < 0 || p.SeatIndex >= s.MaxPlayers || p.Nature < 0 || p.Turns < 0 || p.Turns > 20 {
			return errors.New("invalid player state")
		}
		seen[id] = true
		seats[p.SeatIndex] = true
		turns += p.Turns
		nature += p.Nature
		occupied := map[Point]bool{}
		for _, c := range p.Board {
			if occupied[c.Point] || c.Rotation < 0 || c.Rotation > 5 || c.Animal != "" && !contains(c.Wildlife, c.Animal) {
				return errors.New("invalid habitat board")
			}
			occupied[c.Point] = true
		}
		if (s.Status == StatusPlaying || s.Status == StatusEnd) && len(p.Board) != p.Turns+3 {
			return errors.New("habitat count does not match completed turns")
		}
	}
	if turns != s.CompletedTurns || nature != 25 || s.NatureSupply < 0 {
		return errors.New("turn or nature token conservation failed")
	}
	for _, a := range animals {
		if !contains([]string{"A", "B", "C", "D"}, s.Cards[a]) {
			return errors.New("invalid scoring cards")
		}
	}
	if len(s.Cards) != 5 {
		return errors.New("invalid scoring card count")
	}
	if s.Status == StatusPlaying || s.Status == StatusEnd {
		if len(s.PlayerOrder) == 0 || len(s.MarketTiles) != len(s.MarketAnimals) || s.Status == StatusPlaying && (len(s.MarketTiles) != 4 || s.Roster[s.CurrentPlayer] == nil || s.TurnNumber != s.CompletedTurns+1) {
			return errors.New("invalid market or active turn")
		}
		counts := map[string]int{}
		for _, a := range append(append([]string{}, s.Bag...), s.RemovedAnimals...) {
			counts[a]++
		}
		for _, a := range s.MarketAnimals {
			counts[a]++
		}
		for _, p := range s.Roster {
			for _, c := range p.Board {
				if c.Animal != "" {
					counts[c.Animal]++
				}
			}
		}
		for _, a := range animals {
			if counts[a] != 20 {
				return fmt.Errorf("wildlife conservation failed for %s", a)
			}
		}
	}
	return nil
}

package azul

var penalties = [...]int{1, 1, 2, 2, 2, 3, 3}

func wallColumn(row, color int) int { return (row + color) % 5 }
func wallColor(row, col int) int    { return (col - row + 5) % 5 }
func floorPenalty(count int) int {
	total := 0
	for i := 0; i < min(count, len(penalties)); i++ {
		total += penalties[i]
	}
	return total
}
func scoreTile(wall [5][5]bool, row, col int) (points, horizontal, vertical int) {
	horizontal, vertical = 1, 1
	for c := col - 1; c >= 0 && wall[row][c]; c-- {
		horizontal++
	}
	for c := col + 1; c < 5 && wall[row][c]; c++ {
		horizontal++
	}
	for r := row - 1; r >= 0 && wall[r][col]; r-- {
		vertical++
	}
	for r := row + 1; r < 5 && wall[r][col]; r++ {
		vertical++
	}
	if horizontal == 1 && vertical == 1 {
		return 1, horizontal, vertical
	}
	if horizontal > 1 {
		points += horizontal
	}
	if vertical > 1 {
		points += vertical
	}
	return
}
func wallBonus(b Board) Bonus {
	out := Bonus{}
	for i := 0; i < 5; i++ {
		row, col, color := true, true, true
		for j := 0; j < 5; j++ {
			row = row && b.Wall[i][j]
			col = col && b.Wall[j][i]
			color = color && b.Wall[j][wallColumn(j, i)]
		}
		if row {
			out.Rows++
		}
		if col {
			out.Columns++
		}
		if color {
			out.Colors++
		}
	}
	out.Total = out.Rows*2 + out.Columns*7 + out.Colors*10
	return out
}
func settleRound(s *State) {
	s.NextRoundReady = nil
	s.RoundResults = map[string]RoundResult{}
	ended := false
	for _, id := range s.PlayerOrder {
		b := &s.Roster[id].Board
		summary := RoundResult{Before: b.Score, Moves: []WallMove{}}
		for row := 0; row < 5; row++ {
			line := b.Lines[row]
			if line.Count != row+1 {
				continue
			}
			col := wallColumn(row, line.Color)
			b.Wall[row][col] = true
			points, h, v := scoreTile(b.Wall, row, col)
			summary.Moves = append(summary.Moves, WallMove{row, col, line.Color, points, h, v})
			summary.Gain += points
			for i := 1; i < line.Count; i++ {
				s.Discard = append(s.Discard, line.Color)
			}
			b.Lines[row] = PatternLine{Color: -1}
		}
		summary.Penalty = floorPenalty(len(b.Floor))
		b.Score = max(0, b.Score+summary.Gain-summary.Penalty)
		for _, color := range b.Floor {
			if color < 5 {
				s.Discard = append(s.Discard, color)
			}
		}
		b.Floor = []int{}
		summary.After = b.Score
		s.RoundResults[id] = summary
		ended = ended || wallBonus(*b).Rows > 0
	}
	s.Status = StatusRoundResult
	s.CurrentPlayer = ""
	if ended {
		for _, id := range s.PlayerOrder {
			b := &s.Roster[id].Board
			summary := s.RoundResults[id]
			summary.Bonus = wallBonus(*b)
			b.Score += summary.Bonus.Total
			summary.After = b.Score
			s.RoundResults[id] = summary
		}
		finish(s)
	}
}

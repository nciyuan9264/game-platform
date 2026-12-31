package cascadia

import "math/bits"

func animalPoints(board []Cell, animal string) map[Point]bool {
	out := map[Point]bool{}
	for _, cell := range board {
		if cell.Animal == animal {
			out[cell.Point] = true
		}
	}
	return out
}
func boardMap(board []Cell) map[Point]Cell {
	out := map[Point]Cell{}
	for _, cell := range board {
		out[cell.Point] = cell
	}
	return out
}
func table(n int, points []int) int { return points[min(n, len(points)-1)] }

func scoreBears(board []Cell, card string) int {
	groups := components(animalPoints(board, "bear"))
	total, pairs := 0, 0
	sizes := map[int]bool{}
	for _, group := range groups {
		n := len(group)
		sizes[n] = true
		if n == 2 {
			pairs++
		}
		switch card {
		case "B":
			if n == 3 {
				total += 10
			}
		case "C":
			if n <= 3 {
				total += []int{0, 2, 5, 8}[n]
			}
		case "D":
			if n >= 2 && n <= 4 {
				total += []int{0, 0, 5, 8, 13}[n]
			}
		}
	}
	if card == "A" {
		return table(pairs, []int{0, 4, 11, 19, 27})
	}
	if card == "C" && sizes[1] && sizes[2] && sizes[3] {
		total += 3
	}
	return total
}

type scoringPattern struct {
	mask   uint32
	points int
}

// Exact disjoint packing is needed for elk, hawk D and fox D. A greedy choice
// can score less than two smaller formations, and is not a legal score oracle.
func maximumPacking(n int, patterns []scoringPattern) int {
	byPoint := make([][]scoringPattern, n)
	for _, pattern := range patterns {
		for m := pattern.mask; m != 0; m &= m - 1 {
			i := bits.TrailingZeros32(m)
			byPoint[i] = append(byPoint[i], pattern)
		}
	}
	memo := map[uint32]int{0: 0}
	var solve func(uint32) int
	solve = func(remaining uint32) int {
		if v, ok := memo[remaining]; ok {
			return v
		}
		i := bits.TrailingZeros32(remaining)
		best := solve(remaining &^ (1 << i))
		for _, p := range byPoint[i] {
			if remaining&p.mask == p.mask {
				best = max(best, p.points+solve(remaining&^p.mask))
			}
		}
		memo[remaining] = best
		return best
	}
	return solve(uint32(1)<<n - 1)
}

func scoreElk(board []Cell, card string) int {
	set := animalPoints(board, "elk")
	if card == "C" {
		total := 0
		for _, group := range components(set) {
			total += table(len(group), []int{0, 2, 4, 7, 10, 14, 18, 23, 28})
		}
		return total
	}
	points := sortedPoints(set)
	index := map[Point]int{}
	for i, p := range points {
		index[p] = i
	}
	patterns := []scoringPattern{}
	seen := map[uint32]bool{}
	add := func(group []Point, score int) {
		mask := uint32(0)
		for _, p := range group {
			i, ok := index[p]
			if !ok {
				return
			}
			mask |= 1 << i
		}
		if bits.OnesCount32(mask) != len(group) || seen[mask] {
			return
		}
		seen[mask] = true
		patterns = append(patterns, scoringPattern{mask, score})
	}
	for _, p := range points {
		add([]Point{p}, 2)
		for side := range directions {
			if card == "A" {
				group := []Point{p}
				next := p
				for n := 2; n <= 4; n++ {
					next = neighbor(next, side)
					group = append(group, next)
					add(group, []int{0, 2, 5, 9, 13}[n])
				}
			}
			if card == "B" {
				a, b := neighbor(p, side), neighbor(p, side+1)
				add([]Point{p, a}, 5)
				add([]Point{p, a, b}, 9)
				add([]Point{p, a, b, neighbor(a, side+1)}, 13)
			}
		}
	}
	if card == "D" {
		centers := map[Point]bool{}
		for p := range set {
			for side := range directions {
				centers[neighbor(p, side)] = true
			}
		}
		for center := range centers {
			for start := range directions {
				group := []Point{}
				for n := 1; n <= 6; n++ {
					group = append(group, neighbor(center, start+n-1))
					add(group, []int{0, 2, 5, 8, 12, 16, 21}[n])
				}
			}
		}
	}
	return maximumPacking(len(points), patterns)
}

func scoreSalmon(board []Cell, card string) int {
	set := animalPoints(board, "salmon")
	cells := boardMap(board)
	total := 0
	for _, group := range components(set) {
		valid := true
		adjacent := map[Point]bool{}
		for _, p := range group {
			count := 0
			for side := range directions {
				n := neighbor(p, side)
				if set[n] {
					count++
				} else if cells[n].Animal != "" {
					adjacent[n] = true
				}
			}
			if count > 2 {
				valid = false
			}
		}
		if !valid {
			continue
		}
		n := len(group)
		switch card {
		case "A":
			total += table(n, []int{0, 2, 5, 8, 12, 16, 20, 25})
		case "B":
			total += table(n, []int{0, 2, 4, 9, 11, 17})
		case "C":
			if n >= 3 {
				total += table(n, []int{0, 0, 0, 10, 12, 15})
			}
		case "D":
			total += n + len(adjacent)
		}
	}
	return total
}

// Sight passes through empty spaces and all wildlife except another hawk.
func hawkSight(a, b Point, hawks map[Point]bool) ([]Point, bool) {
	d := distance(a, b)
	if d == 0 {
		return nil, false
	}
	for _, dir := range directions {
		if a.Q+dir.Q*d != b.Q || a.R+dir.R*d != b.R {
			continue
		}
		between := []Point{}
		for step := 1; step < d; step++ {
			p := Point{a.Q + dir.Q*step, a.R + dir.R*step}
			if hawks[p] {
				return nil, false
			}
			between = append(between, p)
		}
		return between, true
	}
	return nil, false
}
func scoreHawks(board []Cell, card string) int {
	set := animalPoints(board, "hawk")
	points := sortedPoints(set)
	cells := boardMap(board)
	isolated := 0
	patterns := []scoringPattern{}
	lines := 0
	for i, p := range points {
		adjacent, visible := false, false
		for side := range directions {
			adjacent = adjacent || set[neighbor(p, side)]
		}
		for j, q := range points {
			if j == i {
				continue
			}
			between, ok := hawkSight(p, q, set)
			visible = visible || ok
			if !ok || j <= i {
				continue
			}
			lines++
			kinds := map[string]bool{}
			for _, n := range between {
				if a := cells[n].Animal; a != "" && a != "hawk" {
					kinds[a] = true
				}
			}
			if len(kinds) > 0 {
				patterns = append(patterns, scoringPattern{1<<i | 1<<j, table(len(kinds), []int{0, 4, 7, 9})})
			}
		}
		if !adjacent && (card != "B" || visible) {
			isolated++
		}
	}
	switch card {
	case "A":
		return table(isolated, []int{0, 2, 5, 8, 11, 14, 18, 22, 26})
	case "B":
		return table(isolated, []int{0, 0, 5, 9, 12, 16, 20, 24, 28})
	case "C":
		return lines * 3
	case "D":
		return maximumPacking(len(points), patterns)
	}
	return 0
}

func scoreFoxes(board []Cell, card string) int {
	set := animalPoints(board, "fox")
	cells := boardMap(board)
	points := sortedPoints(set)
	counts := func(group []Point) map[string]int {
		adj := map[Point]bool{}
		for _, p := range group {
			for side := range directions {
				adj[neighbor(p, side)] = true
			}
		}
		for _, p := range group {
			delete(adj, p)
		}
		out := map[string]int{}
		for p := range adj {
			if a := cells[p].Animal; a != "" {
				out[a]++
			}
		}
		return out
	}
	total := 0
	patterns := []scoringPattern{}
	for i, p := range points {
		c := counts([]Point{p})
		switch card {
		case "A":
			total += len(c)
		case "B":
			pairs := 0
			for a, n := range c {
				if a != "fox" && n >= 2 {
					pairs++
				}
			}
			total += table(pairs, []int{0, 3, 5, 7})
		case "C":
			largest := 0
			for a, n := range c {
				if a != "fox" {
					largest = max(largest, n)
				}
			}
			total += largest
		case "D":
			for j, q := range points {
				if j <= i || distance(p, q) != 1 {
					continue
				}
				pairs := 0
				for a, n := range counts([]Point{p, q}) {
					if a != "fox" && n >= 2 {
						pairs++
					}
				}
				patterns = append(patterns, scoringPattern{1<<i | 1<<j, table(pairs, []int{0, 5, 7, 9, 11})})
			}
		}
	}
	if card == "D" {
		return maximumPacking(len(points), patterns)
	}
	return total
}

func corridorScores(board []Cell) map[string]int {
	cells := boardMap(board)
	scores := map[string]int{}
	for _, h := range habitats {
		visited := map[Point]bool{}
		largest := 0
		for _, cell := range board {
			if visited[cell.Point] || !contains(cell.Habitats, h) {
				continue
			}
			queue := []Point{cell.Point}
			visited[cell.Point] = true
			for i := 0; i < len(queue); i++ {
				p := queue[i]
				c := cells[p]
				for side := range directions {
					n := neighbor(p, side)
					other, ok := cells[n]
					if ok && !visited[n] && habitatEdge(c.Habitats, c.Rotation, side) == h && habitatEdge(other.Habitats, other.Rotation, side+3) == h {
						visited[n] = true
						queue = append(queue, n)
					}
				}
			}
			largest = max(largest, len(queue))
		}
		scores[h] = largest
	}
	return scores
}
func contains(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}
func scorePlayer(p *Player, cards map[string]string) Score {
	a := map[string]int{"bear": scoreBears(p.Board, cards["bear"]), "elk": scoreElk(p.Board, cards["elk"]), "salmon": scoreSalmon(p.Board, cards["salmon"]), "hawk": scoreHawks(p.Board, cards["hawk"]), "fox": scoreFoxes(p.Board, cards["fox"])}
	h := corridorScores(p.Board)
	score := Score{Animals: a, Habitats: h, Bonuses: map[string]int{}, Nature: p.Nature, Total: p.Nature}
	for _, v := range a {
		score.Total += v
	}
	for _, v := range h {
		score.Total += v
	}
	return score
}
func allScores(s *State, final bool) map[string]Score {
	out := map[string]Score{}
	for _, id := range s.PlayerOrder {
		out[id] = scorePlayer(s.Roster[id], s.Cards)
	}
	if !final {
		return out
	}
	for _, h := range habitats {
		first, second := 0, 0
		for _, score := range out {
			v := score.Habitats[h]
			if v > first {
				second = first
				first = v
			} else if v < first && v > second {
				second = v
			}
		}
		leaders, runners := []string{}, []string{}
		for _, id := range s.PlayerOrder {
			v := out[id].Habitats[h]
			if v == first {
				leaders = append(leaders, id)
			} else if v == second {
				runners = append(runners, id)
			}
		}
		award := func(ids []string, n int) {
			for _, id := range ids {
				score := out[id]
				score.Bonuses[h] = n
				score.Total += n
				out[id] = score
			}
		}
		switch len(out) {
		case 1:
			if first >= 7 {
				award(leaders, 2)
			}
		case 2:
			if len(leaders) == 1 {
				award(leaders, 2)
			} else {
				award(leaders, 1)
			}
		default:
			if len(leaders) == 1 {
				award(leaders, 3)
				if len(runners) == 1 {
					award(runners, 1)
				}
			} else if len(leaders) == 2 {
				award(leaders, 2)
			} else {
				award(leaders, 1)
			}
		}
	}
	return out
}

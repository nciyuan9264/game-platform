package catan

import (
	"fmt"
	"math"
	"sort"
)

func randomIndex(s *State, n int) int {
	s.RandomCounter++
	z := s.RandomSeed + s.RandomCounter*0x9e3779b97f4a7c15
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	z ^= z >> 31
	return int(z % uint64(n))
}
func shuffle(s *State, v []int) {
	for i := len(v) - 1; i > 0; i-- {
		j := randomIndex(s, i+1)
		v[i], v[j] = v[j], v[i]
	}
}
func newBoard(s *State) (Board, error) {
	b := Board{Tiles: []Tile{}, Vertices: []Vertex{}, Edges: []Edge{}, Ports: []Port{}}
	vertices := map[[2]int]int{}
	edges := map[[2]int]int{}
	uses := map[int]int{}
	offsets := [][2]int{{0, -2}, {1, -1}, {1, 1}, {0, 2}, {-1, 1}, {-1, -1}}
	for r := -2; r <= 2; r++ {
		for q := max(-2, -r-2); q <= min(2, -r+2); q++ {
			t := Tile{ID: len(b.Tiles), Q: q, R: r, Resource: -1, Vertices: []int{}}
			for _, d := range offsets {
				key := [2]int{2*q + r + d[0], 3*r + d[1]}
				id, ok := vertices[key]
				if !ok {
					id = len(b.Vertices)
					vertices[key] = id
					b.Vertices = append(b.Vertices, Vertex{ID: id, X: key[0], Y: key[1], Hexes: []int{}, Edges: []int{}})
				}
				b.Vertices[id].Hexes = append(b.Vertices[id].Hexes, t.ID)
				t.Vertices = append(t.Vertices, id)
			}
			for i, a := range t.Vertices {
				c := t.Vertices[(i+1)%6]
				key := [2]int{min(a, c), max(a, c)}
				id, ok := edges[key]
				if !ok {
					id = len(b.Edges)
					edges[key] = id
					b.Edges = append(b.Edges, Edge{ID: id, A: key[0], B: key[1]})
					b.Vertices[a].Edges = append(b.Vertices[a].Edges, id)
					b.Vertices[c].Edges = append(b.Vertices[c].Edges, id)
				}
				uses[id]++
			}
			b.Tiles = append(b.Tiles, t)
		}
	}
	terrain := []int{Wood, Wood, Wood, Wood, Brick, Brick, Brick, Wool, Wool, Wool, Wool, Grain, Grain, Grain, Grain, Ore, Ore, Ore, -1}
	shuffle(s, terrain)
	for i := range b.Tiles {
		b.Tiles[i].Resource = terrain[i]
		if terrain[i] < 0 {
			s.Robber = i
		}
	}
	numbers := []int{2, 3, 3, 4, 4, 5, 5, 6, 6, 8, 8, 9, 9, 10, 10, 11, 11, 12}
	// Rejection sampling produces layouts with no adjacent red number tokens.
	for attempt := 0; ; attempt++ {
		shuffle(s, numbers)
		j := 0
		for i := range b.Tiles {
			b.Tiles[i].Number = 0
			if b.Tiles[i].Resource >= 0 {
				b.Tiles[i].Number = numbers[j]
				j++
			}
		}
		valid := true
		for _, t := range b.Tiles {
			if t.Number != 6 && t.Number != 8 {
				continue
			}
			for _, other := range b.Tiles {
				if other.ID <= t.ID || other.Number != 6 && other.Number != 8 {
					continue
				}
				dq, dr := t.Q-other.Q, t.R-other.R
				if max(abs(dq), abs(dr), abs(dq+dr)) == 1 {
					valid = false
				}
			}
		}
		if valid {
			break
		}
		if attempt >= 256 {
			positions := []int{}
			var find func(int) bool
			find = func(start int) bool {
				if len(positions) == 4 {
					return true
				}
				for i := start; i < len(b.Tiles); i++ {
					t := b.Tiles[i]
					if t.Resource < 0 {
						continue
					}
					valid := true
					for _, p := range positions {
						o := b.Tiles[p]
						if max(abs(t.Q-o.Q), abs(t.R-o.R), abs(t.Q-o.Q+t.R-o.R)) == 1 {
							valid = false
						}
					}
					if valid {
						positions = append(positions, i)
						if find(i + 1) {
							return true
						}
						positions = positions[:len(positions)-1]
					}
				}
				return false
			}
			if !find(0) {
				return b, fmt.Errorf("cannot assign Catan number tokens")
			}
			red := map[int]int{}
			for i, p := range positions {
				red[p] = []int{6, 6, 8, 8}[i]
			}
			rest := []int{2, 3, 3, 4, 4, 5, 5, 9, 9, 10, 10, 11, 11, 12}
			shuffle(s, rest)
			index := 0
			for i := range b.Tiles {
				if b.Tiles[i].Resource < 0 {
					b.Tiles[i].Number = 0
				} else if number, ok := red[i]; ok {
					b.Tiles[i].Number = number
				} else {
					b.Tiles[i].Number = rest[index]
					index++
				}
			}
			break
		}
	}
	coast := []int{}
	for id, n := range uses {
		if n == 1 {
			coast = append(coast, id)
		}
	}
	sort.Slice(coast, func(i, j int) bool {
		a, c := b.Edges[coast[i]], b.Edges[coast[j]]
		av, bv := b.Vertices[a.A], b.Vertices[a.B]
		cv, dv := b.Vertices[c.A], b.Vertices[c.B]
		aa, ba := math.Atan2(float64(av.Y+bv.Y), float64(av.X+bv.X)*math.Sqrt(3)), math.Atan2(float64(cv.Y+dv.Y), float64(cv.X+dv.X)*math.Sqrt(3))
		if aa == ba {
			return coast[i] < coast[j]
		}
		return aa < ba
	})
	kinds := []int{-1, -1, -1, -1, Wood, Brick, Wool, Grain, Ore}
	shuffle(s, kinds)
	for i, kind := range kinds {
		e := b.Edges[coast[i*len(coast)/9]]
		ratio := 2
		if kind < 0 {
			ratio = 3
		}
		b.Ports = append(b.Ports, Port{A: e.A, B: e.B, Resource: kind, Ratio: ratio})
	}
	return b, nil
}
func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
func otherEnd(e Edge, id int) int {
	if e.A == id {
		return e.B
	}
	return e.A
}
func pieces(s *State, id string) (roads, settlements, cities int) {
	for _, e := range s.Board.Edges {
		if e.Owner == id {
			roads++
		}
	}
	for _, v := range s.Board.Vertices {
		if v.Owner == id {
			if v.Level == 1 {
				settlements++
			} else if v.Level == 2 {
				cities++
			}
		}
	}
	return
}
func connected(s *State, id string, v Vertex) bool {
	if v.Owner != "" {
		return v.Owner == id
	}
	for _, edge := range v.Edges {
		if s.Board.Edges[edge].Owner == id {
			return true
		}
	}
	return false
}
func canSettlement(s *State, id string, target int, initial bool) bool {
	if target < 0 || target >= len(s.Board.Vertices) {
		return false
	}
	v := s.Board.Vertices[target]
	if v.Owner != "" {
		return false
	}
	for _, edge := range v.Edges {
		if s.Board.Vertices[otherEnd(s.Board.Edges[edge], target)].Owner != "" {
			return false
		}
	}
	_, n, _ := pieces(s, id)
	return n < 5 && (initial || connected(s, id, v))
}
func canRoad(s *State, id string, target int, initial bool) bool {
	if target < 0 || target >= len(s.Board.Edges) {
		return false
	}
	e := s.Board.Edges[target]
	if e.Owner != "" {
		return false
	}
	n, _, _ := pieces(s, id)
	if n >= 15 {
		return false
	}
	if initial {
		return e.A == s.SetupVertex || e.B == s.SetupVertex
	}
	return connected(s, id, s.Board.Vertices[e.A]) || connected(s, id, s.Board.Vertices[e.B])
}
func canCity(s *State, id string, target int) bool {
	if target < 0 || target >= len(s.Board.Vertices) {
		return false
	}
	v := s.Board.Vertices[target]
	_, _, n := pieces(s, id)
	return v.Owner == id && v.Level == 1 && n < 4
}
func legalBuilds(s *State, id string) []BuildOption {
	out := []BuildOption{}
	if s.CurrentPlayer != id || s.Roster[id] == nil {
		return out
	}
	initial := s.Status == StatusSettlement || s.Status == StatusRoad
	for _, kind := range []string{"road", "settlement", "city"} {
		if initial && (s.Status == StatusSettlement && kind != "settlement" || s.Status == StatusRoad && kind != "road") {
			continue
		}
		if !initial && s.Status != StatusAction && (s.Status != StatusFreeRoads || kind != "road") {
			continue
		}
		cost := costs[kind]
		if initial || s.Status == StatusFreeRoads {
			cost = Resources{}
		}
		if !s.Roster[id].Resources.Has(cost) {
			continue
		}
		n := len(s.Board.Vertices)
		if kind == "road" {
			n = len(s.Board.Edges)
		}
		for i := 0; i < n; i++ {
			valid := false
			switch kind {
			case "road":
				valid = canRoad(s, id, i, initial)
			case "settlement":
				valid = canSettlement(s, id, i, initial)
			case "city":
				valid = canCity(s, id, i)
			}
			if valid {
				out = append(out, BuildOption{Kind: kind, Target: i, Cost: cost})
			}
		}
	}
	return out
}
func portRatio(s *State, id string, resource int) int {
	ratio := 4
	for _, p := range s.Board.Ports {
		if p.Resource >= 0 && p.Resource != resource {
			continue
		}
		if s.Board.Vertices[p.A].Owner == id || s.Board.Vertices[p.B].Owner == id {
			ratio = min(ratio, p.Ratio)
		}
	}
	return ratio
}
func validateBoard(b Board) error {
	if len(b.Tiles) != 19 || len(b.Vertices) != 54 || len(b.Edges) != 72 || len(b.Ports) != 9 {
		return fmt.Errorf("invalid Catan board dimensions")
	}
	for i, v := range b.Vertices {
		if v.ID != i || v.Level < 0 || v.Level > 2 || (v.Owner == "") != (v.Level == 0) {
			return fmt.Errorf("invalid vertex")
		}
		for _, e := range v.Edges {
			if e < 0 || e >= len(b.Edges) || b.Edges[e].A != i && b.Edges[e].B != i {
				return fmt.Errorf("invalid vertex adjacency")
			}
		}
	}
	for i, e := range b.Edges {
		if e.ID != i || e.A < 0 || e.B < 0 || e.A >= 54 || e.B >= 54 || e.A == e.B {
			return fmt.Errorf("invalid edge")
		}
	}
	for i, t := range b.Tiles {
		if t.ID != i || t.Resource < -1 || t.Resource > 4 || len(t.Vertices) != 6 {
			return fmt.Errorf("invalid terrain")
		}
		for _, v := range t.Vertices {
			if v < 0 || v >= 54 {
				return fmt.Errorf("invalid terrain adjacency")
			}
		}
	}
	for _, port := range b.Ports {
		if port.A < 0 || port.B < 0 || port.A >= 54 || port.B >= 54 || port.Resource < -1 || port.Resource > 4 || (port.Resource == -1 && port.Ratio != 3) || (port.Resource >= 0 && port.Ratio != 2) {
			return fmt.Errorf("invalid port")
		}
	}
	return nil
}

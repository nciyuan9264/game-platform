package cascadia

import "sort"

// Point uses axial hex coordinates. Opposite sides differ by three.
type Point struct {
	Q int `json:"q"`
	R int `json:"r"`
}

var directions = [...]Point{{1, -1}, {1, 0}, {0, 1}, {-1, 1}, {-1, 0}, {0, -1}}

func neighbor(p Point, side int) Point {
	d := directions[(side%6+6)%6]
	return Point{p.Q + d.Q, p.R + d.R}
}

func distance(a, b Point) int {
	dq, dr := a.Q-b.Q, a.R-b.R
	return max(abs(dq), abs(dr), abs(dq+dr))
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func sortedPoints(points map[Point]bool) []Point {
	out := make([]Point, 0, len(points))
	for p := range points {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].R != out[j].R {
			return out[i].R < out[j].R
		}
		return out[i].Q < out[j].Q
	})
	return out
}

// Empty adjacent hexes are legal even when the neighboring terrains differ.
func frontier(occupied map[Point]bool) []Point {
	empty := map[Point]bool{}
	for p := range occupied {
		for side := range directions {
			n := neighbor(p, side)
			if !occupied[n] {
				empty[n] = true
			}
		}
	}
	return sortedPoints(empty)
}

// Components is deterministic so equal-scoring choices replay consistently.
func components(points map[Point]bool) [][]Point {
	visited := map[Point]bool{}
	out := [][]Point{}
	for _, start := range sortedPoints(points) {
		if visited[start] {
			continue
		}
		visited[start] = true
		queue := []Point{start}
		for i := 0; i < len(queue); i++ {
			for side := range directions {
				n := neighbor(queue[i], side)
				if points[n] && !visited[n] {
					visited[n] = true
					queue = append(queue, n)
				}
			}
		}
		out = append(out, queue)
	}
	return out
}

// The first three unrotated sides belong to the first habitat on a split tile.
func habitatEdge(habitats []string, rotation, side int) string {
	if len(habitats) == 0 {
		return ""
	}
	if len(habitats) == 1 {
		return habitats[0]
	}
	localSide := ((side-rotation)%6 + 6) % 6
	return habitats[localSide/3]
}

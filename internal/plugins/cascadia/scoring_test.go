package cascadia

import "testing"

func wildlifeBoard(animal string, points ...Point) []Cell {
	out := []Cell{}
	for _, p := range points {
		out = append(out, Cell{Tile: Tile{ID: "test", Habitats: []string{"forest"}, Wildlife: animals}, Point: p, Animal: animal})
	}
	return out
}
func TestAnimalCards(t *testing.T) {
	cases := []struct {
		name  string
		board []Cell
		card  string
		score func([]Cell, string) int
		want  int
	}{
		{"bear pairs A", wildlifeBoard("bear", Point{}, Point{1, 0}, Point{4, 0}, Point{5, 0}), "A", scoreBears, 11},
		{"bear trio B", wildlifeBoard("bear", Point{}, Point{1, 0}, Point{0, 1}), "B", scoreBears, 10},
		{"bear group C", wildlifeBoard("bear", Point{}, Point{1, 0}, Point{0, 1}), "C", scoreBears, 8},
		{"bear group D", wildlifeBoard("bear", Point{}, Point{1, 0}, Point{0, 1}, Point{1, 1}), "D", scoreBears, 13},
		{"elk line A", wildlifeBoard("elk", Point{}, Point{1, 0}, Point{2, 0}, Point{3, 0}, Point{4, 0}), "A", scoreElk, 15},
		{"elk triangle B", wildlifeBoard("elk", Point{}, Point{1, 0}, Point{0, 1}), "B", scoreElk, 9},
		{"elk herd C", wildlifeBoard("elk", Point{}, Point{1, 0}, Point{0, 1}, Point{1, 1}), "C", scoreElk, 10},
		{"elk circle D", wildlifeBoard("elk", directions[:]...), "D", scoreElk, 21},
		{"salmon run A", wildlifeBoard("salmon", Point{}, Point{1, 0}, Point{2, 0}, Point{3, 0}), "A", scoreSalmon, 12},
		{"salmon run B", wildlifeBoard("salmon", Point{}, Point{1, 0}, Point{2, 0}), "B", scoreSalmon, 9},
		{"salmon run C", wildlifeBoard("salmon", Point{}, Point{1, 0}, Point{2, 0}), "C", scoreSalmon, 10},
		{"salmon branched excluded", wildlifeBoard("salmon", Point{}, Point{1, 0}, Point{-1, 0}, Point{0, 1}), "A", scoreSalmon, 0},
		{"salmon triangle is a run", wildlifeBoard("salmon", Point{}, Point{1, 0}, Point{0, 1}), "A", scoreSalmon, 8},
		{"hawks A", wildlifeBoard("hawk", Point{}, Point{2, 0}, Point{4, 0}), "A", scoreHawks, 8},
		{"hawks B", wildlifeBoard("hawk", Point{}, Point{2, 0}, Point{4, 0}), "B", scoreHawks, 9},
		{"hawks line blocked C", wildlifeBoard("hawk", Point{}, Point{2, 0}, Point{4, 0}), "C", scoreHawks, 6},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.score(c.board, c.card); got != c.want {
				t.Fatalf("got %d, want %d", got, c.want)
			}
		})
	}
	b := wildlifeBoard("bear", Point{}, Point{3, 0}, Point{4, 0}, Point{8, 0}, Point{9, 0}, Point{8, 1})
	if got := scoreBears(b, "C"); got != 18 {
		t.Fatalf("bear C all-size bonus: %d", got)
	}
}
func TestFoxCardsAndSalmonNeighbors(t *testing.T) {
	b := wildlifeBoard("fox", Point{})
	for i, a := range []string{"bear", "bear", "elk", "elk", "salmon", "hawk"} {
		b = append(b, wildlifeBoard(a, directions[i])...)
	}
	if got := scoreFoxes(b, "A"); got != 4 {
		t.Fatalf("fox A unique species: %d", got)
	}
	if got := scoreFoxes(b, "B"); got != 5 {
		t.Fatalf("fox B unique pairs: %d", got)
	}
	if got := scoreFoxes(b, "C"); got != 2 {
		t.Fatalf("fox C majority: %d", got)
	}
	b = append(wildlifeBoard("fox", Point{}, Point{1, 0}), wildlifeBoard("bear", Point{-1, 0}, Point{2, 0})...)
	if got := scoreFoxes(b, "D"); got != 5 {
		t.Fatalf("fox D pair: %d", got)
	}
	b = append(wildlifeBoard("salmon", Point{}, Point{1, 0}), wildlifeBoard("bear", Point{0, 1})...)
	if got := scoreSalmon(b, "D"); got != 3 {
		t.Fatalf("salmon D must count one shared neighbor once: %d", got)
	}
	b = append(wildlifeBoard("hawk", Point{}, Point{2, 0}, Point{4, 0}), wildlifeBoard("bear", Point{1, 0}, Point{3, 0})...)
	if got := scoreHawks(b, "D"); got != 4 {
		t.Fatalf("hawk D disjoint pairs: %d", got)
	}
}
func TestExactPackingAndRotatedCorridors(t *testing.T) {
	if got := maximumPacking(4, []scoringPattern{{3, 9}, {5, 8}, {10, 8}}); got != 16 {
		t.Fatalf("greedy pair would lose seven points: %d", got)
	}
	b := []Cell{{Tile: Tile{Habitats: []string{"forest", "river"}}, Point: Point{}}, {Tile: Tile{Habitats: []string{"forest", "river"}, Rotation: 3}, Point: Point{1, 0}}}
	if got := corridorScores(b)["forest"]; got != 2 {
		t.Fatalf("matching rotated edges must join: %d", got)
	}
	b[1].Rotation = 0
	if got := corridorScores(b)["forest"]; got != 1 {
		t.Fatalf("mismatching edges must stay separate: %d", got)
	}
}

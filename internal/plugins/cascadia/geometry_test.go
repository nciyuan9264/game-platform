package cascadia

import "testing"

func TestHexNeighborsAndRotation(t *testing.T) {
	origin := Point{}
	for side := range directions {
		n := neighbor(origin, side)
		if distance(origin, n) != 1 || neighbor(n, side+3) != origin {
			t.Fatalf("side %d does not return to the original hex", side)
		}
		if habitatEdge([]string{"forest", "river"}, 1, side+1) != habitatEdge([]string{"forest", "river"}, 0, side) {
			t.Fatalf("rotation does not preserve side %d", side)
		}
	}
	if distance(Point{-3, 2}, Point{2, -2}) != 5 {
		t.Fatal("hex distance is incorrect across negative coordinates")
	}
}

func TestFrontierAndSeparateWildlifeGroups(t *testing.T) {
	occupied := map[Point]bool{{0, 0}: true, {1, 0}: true}
	candidates := frontier(occupied)
	if len(candidates) != 8 {
		t.Fatalf("two neighboring hexes should have eight distinct candidates, got %d", len(candidates))
	}
	for _, p := range candidates {
		if occupied[p] || min(distance(p, Point{}), distance(p, Point{1, 0})) != 1 {
			t.Fatalf("illegal frontier candidate: %+v", p)
		}
	}
	groups := components(map[Point]bool{{0, 0}: true, {1, 0}: true, {4, -2}: true})
	if len(groups) != 2 || len(groups[0]) != 1 || len(groups[1]) != 2 {
		t.Fatalf("connected and isolated wildlife should remain distinct: %+v", groups)
	}
}

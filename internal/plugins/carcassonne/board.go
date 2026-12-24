package carcassonne

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

func featureID(kind string, i int) string { return fmt.Sprintf("%s:%d", kind, i) }
func coord(x, y int) string               { return fmt.Sprintf("%d,%d", x, y) }
func partKey(x, y int, id string) string  { return coord(x, y) + "|" + id }
func findTile(board []Tile, x, y int) *Tile {
	for i := range board {
		if board[i].X == x && board[i].Y == y {
			return &board[i]
		}
	}
	return nil
}
func includes(a []int, n int) bool {
	for _, v := range a {
		if v == n {
			return true
		}
	}
	return false
}
func match(board []Tile, t Tile) bool {
	if _, ok := Tiles[t.Type]; !ok || t.Rot < 0 || t.Rot > 3 || findTile(board, t.X, t.Y) != nil {
		return false
	}
	count := 0
	e := edges(t)
	for side, d := range directions {
		n := findTile(board, t.X+d[0], t.Y+d[1])
		if n != nil {
			count++
			if e[side] != edges(*n)[(side+2)%4] {
				return false
			}
		}
	}
	return count > 0
}
func legalMoves(s *State, id string) []Move {
	out := []Move{}
	if s.Status != StatusPlace || s.CurrentPlayer != id {
		return out
	}
	positions := map[string][2]int{}
	for _, t := range s.Board {
		for _, d := range directions {
			x, y := t.X+d[0], t.Y+d[1]
			if findTile(s.Board, x, y) == nil {
				positions[coord(x, y)] = [2]int{x, y}
			}
		}
	}
	for _, p := range positions {
		for rot := 0; rot < 4; rot++ {
			if match(s.Board, Tile{p[0], p[1], s.CurrentTile, rot}) {
				out = append(out, Move{p[0], p[1], rot, s.TurnNumber})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Y != b.Y {
			return a.Y < b.Y
		}
		if a.X != b.X {
			return a.X < b.X
		}
		return a.Rot < b.Rot
	})
	return out
}
func region(board []Tile, x, y int, id string) Region {
	r := Region{Parts: []Part{}, Tiles: []Tile{}}
	t := findTile(board, x, y)
	if t == nil {
		return r
	}
	var first *Feature
	fs := features(*t)
	for i := range fs {
		if fs[i].ID == id {
			first = &fs[i]
			break
		}
	}
	if first == nil {
		return r
	}
	if first.Kind == "monastery" {
		r.Parts = append(r.Parts, Part{*t, *first, partKey(x, y, id)})
		for _, n := range board {
			if abs(n.X-x) <= 1 && abs(n.Y-y) <= 1 {
				r.Tiles = append(r.Tiles, n)
			}
		}
		r.Open = 9 - len(r.Tiles)
		r.Complete = r.Open == 0
		return r
	}
	queue := []Part{{*t, *first, partKey(x, y, id)}}
	seen := map[string]bool{}
	unique := map[string]bool{}
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		if seen[p.Key] {
			continue
		}
		seen[p.Key] = true
		r.Parts = append(r.Parts, p)
		k := coord(p.Tile.X, p.Tile.Y)
		if !unique[k] {
			r.Tiles = append(r.Tiles, p.Tile)
			unique[k] = true
		}
		if p.Feature.Kind == "city" {
			i, _ := strconv.Atoi(strings.Split(p.Feature.ID, ":")[1])
			if includes(Tiles[p.Tile.Type].Shield, i) {
				r.Shields++
			}
		}
		for _, port := range p.Feature.Ports {
			side := port
			if p.Feature.Kind == "field" {
				side = port / 2
			}
			d := directions[side]
			n := findTile(board, p.Tile.X+d[0], p.Tile.Y+d[1])
			if n == nil {
				r.Open++
				continue
			}
			opposite := (side + 2) % 4
			if p.Feature.Kind == "field" {
				opposite = opposite*2 + 1 - port%2
			}
			found := false
			for _, f := range features(*n) {
				if f.Kind == p.Feature.Kind && includes(f.Ports, opposite) {
					queue = append(queue, Part{*n, f, partKey(n.X, n.Y, f.ID)})
					found = true
					break
				}
			}
			if !found {
				r.Open++
			}
		}
	}
	r.Complete = first.Kind != "field" && r.Open == 0
	return r
}
func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
func regionClaims(s *State, r Region) []Claim {
	keys := map[string]bool{}
	for _, p := range r.Parts {
		keys[p.Key] = true
	}
	out := []Claim{}
	for _, c := range s.Claims {
		if keys[partKey(c.X, c.Y, c.Feature)] {
			out = append(out, c)
		}
	}
	return out
}
func fieldCities(board []Tile, r Region) int {
	seen := map[string]bool{}
	for _, p := range r.Parts {
		for _, i := range p.Feature.Adjacent {
			c := region(board, p.Tile.X, p.Tile.Y, featureID("city", i))
			if c.Complete {
				keys := []string{}
				for _, a := range c.Parts {
					keys = append(keys, a.Key)
				}
				sort.Strings(keys)
				seen[strings.Join(keys, ";")] = true
			}
		}
	}
	return len(seen)
}
func claimOptions(s *State, id string) []Option {
	out := []Option{}
	if s.Status != StatusClaim || s.CurrentPlayer != id || s.LastTile == nil {
		return out
	}
	for _, f := range features(*s.LastTile) {
		r := region(s.Board, s.LastTile.X, s.LastTile.Y, f.ID)
		reason := ""
		if len(regionClaims(s, r)) > 0 {
			reason = "连通区域已有随从"
		} else if s.Roster[id].Supply == 0 {
			reason = "没有可用随从"
		}
		cities := 0
		if f.Kind == "field" {
			cities = fieldCities(s.Board, r)
		}
		out = append(out, Option{f, reason == "", reason, r, cities})
	}
	return out
}

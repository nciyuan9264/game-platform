package hunao

import (
	"fmt"
	"slices"
	"strconv"
)

func (f *referee) path(p, n int) Plan {
	from := f.s.Racers[p].Pos
	to := from
	route := []int{from}
	skips := []int{}
	dir := sign(n)
	leap := f.power(p) == "leaptoad"
	occupied := map[int]bool{}
	for q, r := range f.s.Racers {
		if q != p && f.live(q) {
			occupied[r.Pos] = true
		}
	}
	for i := 0; i < abs(n); i++ {
		to += dir
		if to < 0 {
			to = 0
			break
		}
		if to > 30 {
			to += dir * (abs(n) - i - 1)
			break
		}
		route = append(route, to)
		for leap && to > 0 && to < 30 && occupied[to] {
			skips = append(skips, to)
			to += dir
			route = append(route, to)
		}
		if to == 0 && dir < 0 {
			break
		}
	}
	raw := to
	to = max(0, min(30, to))
	limiter := (*int)(nil)
	if raw > 30 {
		for _, q := range f.holders("stickler") {
			if q != p {
				limiter = ptr(q)
				to = from
				break
			}
		}
	}
	return Plan{Spec: Spec{P: p, N: n}, From: from, To: to, Raw: raw, Route: route, Skips: skips, Limiter: limiter}
}
func (f *referee) canStep(p, n int) bool {
	if !f.live(p) || n == 0 {
		return false
	}
	plan := f.path(p, n)
	return plan.To != plan.From && plan.Limiter == nil
}
func (f *referee) rideMenu(t Task) {
	for _, p := range f.holders("suckerfish") {
		if slices.Contains(t.Asked, p) {
			continue
		}
		opts := []Option{}
		for _, x := range t.Specs {
			if x.P != p && x.Follow == nil && f.s.Racers[x.P].Pos == f.s.Racers[p].Pos && f.canStep(x.P, x.N) {
				opts = append(opts, f.option(x.P))
			}
		}
		if len(opts) == 0 {
			continue
		}
		opts = append(opts, Option{Value: "skip", Label: "不搭便车"})
		f.ask("ride", p, "顺路，搭一程？", "跟随完整移动，同时到格，被跟随者先结算。", opts, Task{Type: "ride-choice", P: p, Specs: t.Specs, Main: t.Main, Asked: t.Asked})
		return
	}
	f.add(Task{Type: "commit-move", Specs: t.Specs, Main: t.Main})
}
func (f *referee) commitMove(t Task) {
	before := clone(f.s.Racers)
	plans := map[int]Plan{}
	var solve func(Spec) Plan
	solve = func(x Spec) Plan {
		if plan, ok := plans[x.P]; ok {
			return plan
		}
		plan := f.path(x.P, x.N)
		if x.Follow != nil {
			for _, parent := range t.Specs {
				if parent.P == *x.Follow {
					base := solve(parent)
					plan = base
					plan.Spec = x
					plan.From = f.s.Racers[x.P].Pos
					plan.Skips = []int{}
					plan.Limiter = nil
					if plan.Raw > 30 {
						for _, q := range f.holders("stickler") {
							if q != x.P {
								plan.Limiter = ptr(q)
								plan.To = plan.From
								break
							}
						}
					}
					break
				}
			}
		}
		plans[x.P] = plan
		return plan
	}
	for _, x := range t.Specs {
		if f.live(x.P) {
			solve(x)
		}
	}
	ordered := []Plan{}
	for len(plans) > 0 {
		found := false
		for _, p := range f.order() {
			x, ok := plans[p]
			if !ok {
				continue
			}
			if x.Follow != nil {
				if _, wait := plans[*x.Follow]; wait {
					continue
				}
			}
			ordered = append(ordered, x)
			delete(plans, p)
			found = true
		}
		if !found {
			return
		}
	}
	movers := []Plan{}
	paths := map[string][]int{}
	for _, x := range ordered {
		if x.To != x.From {
			f.s.Racers[x.P].Pos = x.To
			movers = append(movers, x)
			paths[strconv.Itoa(x.P)] = x.Route
		}
	}
	if len(movers) > 0 {
		label := "移动"
		if t.Main {
			label = "主移动"
		}
		f.log(label, "所有位置已按本次移动同步更新。", "move", movers[0].P, "")
		last := &f.s.History[len(f.s.History)-1]
		last.Motion = "move"
		last.Paths = paths
	}
	arrivals := []Target{}
	jobs := []Task{}
	for _, x := range movers {
		arrivals = append(arrivals, Target{P: x.P, To: x.To})
		jobs = append(jobs, Task{Type: "finish-check", P: x.P})
	}
	jobs = append(jobs, Task{Type: "copies", InsideMove: true})
	for _, p := range f.order() {
		for _, x := range ordered {
			if x.P != p {
				continue
			}
			if x.Limiter != nil {
				jobs = append(jobs, action(*x.Limiter, "stickler", "超过所需步数，取消整次移动。"))
			}
			if x.To != x.From {
				for _, tile := range x.Skips {
					jobs = append(jobs, action(p, "leaptoad", fmt.Sprintf("跳过被占据的 %d 格。", tile)))
				}
				if x.Follow != nil {
					jobs = append(jobs, action(p, "suckerfish", "完成本次跟随移动。"))
				}
			}
		}
	}
	jobs = append(jobs, Task{Type: "passing", Before: before, Plans: movers}, Task{Type: "babies", Arrivals: arrivals}, Task{Type: "stops", Arrivals: arrivals}, Task{Type: "duels", InsideMove: true}, Task{Type: "tiles", Arrivals: arrivals})
	f.add(jobs...)
}
func (f *referee) warp(t Task) {
	targets := []Target{}
	for _, x := range t.Targets {
		if f.live(x.P) {
			f.s.Racers[x.P].Pos = x.To
			targets = append(targets, x)
		}
	}
	if len(targets) == 0 {
		return
	}
	f.log("传送", "不是移动，不触发越过；同时更新位置。", "move", targets[0].P, "")
	f.s.History[len(f.s.History)-1].Motion = "warp"
	f.add(Task{Type: "copies", InsideMove: true}, Task{Type: "babies", Arrivals: targets}, Task{Type: "stops", Arrivals: targets}, Task{Type: "duels", InsideMove: true}, Task{Type: "tiles", Arrivals: targets})
}
func (f *referee) passing(t Task) {
	jobs := []Task{}
	passed := func(x Plan, q int) bool {
		return x.P != q && f.live(q) && ((x.From < t.Before[q].Pos && x.To > f.s.Racers[q].Pos) || (x.From > t.Before[q].Pos && x.To < f.s.Racers[q].Pos))
	}
	for _, p := range f.order() {
		if !f.live(p) {
			continue
		}
		id := powerOf(t.Before[p])
		if id == "centaur" {
			for _, x := range t.Plans {
				if x.P == p {
					for _, q := range f.order() {
						if passed(x, q) {
							jobs = append(jobs, action(p, id, "越过对手，使其后退 2 格。", movement(q, -2, false)))
						}
					}
				}
			}
		}
		if id == "banana" {
			for _, x := range t.Plans {
				if passed(x, p) && f.live(x.P) {
					jobs = append(jobs, action(p, id, "越过香蕉，完成移动后绊倒。", Task{Type: "trip", P: x.P}))
				}
			}
		}
	}
	f.add(jobs...)
}
func (f *referee) babies(t Task) {
	for _, p := range f.holders("huge_baby") {
		pos := f.s.Racers[p].Pos
		if pos == 0 {
			continue
		}
		targets := []int{}
		for q, r := range f.s.Racers {
			if q != p && f.live(q) && r.Pos == pos && !(basePower(f.s.Racers[p]) == "copycat" && basePower(r) == "huge_baby") {
				targets = append(targets, q)
			}
		}
		if len(targets) > 0 {
			f.add(Task{Type: "push", P: p, TargetPlayers: targets, To: pos - 1, Arrivals: t.Arrivals}, action(p, "huge_baby", "其他选手被放到后一格，这不算移动。"), Task{Type: "babies", Arrivals: t.Arrivals})
			return
		}
	}
}
func (f *referee) push(t Task) {
	targets := []Target{}
	jobs := []Task{}
	for _, q := range t.TargetPlayers {
		if f.live(q) && f.s.Racers[q].Pos == t.To+1 {
			f.s.Racers[q].Pos = t.To
			targets = append(targets, Target{P: q, To: t.To})
		}
	}
	if len(targets) > 0 {
		f.log("给大宝宝让个位置", "放到后一格，不视为后退移动。", "move", t.P, "")
		f.s.History[len(f.s.History)-1].Motion = "push"
	}
	for _, a := range t.Arrivals {
		if a.P == t.P {
			for _, x := range targets {
				if f.power(x.P) == "banana" {
					jobs = append(jobs, action(x.P, "banana", "将香蕉挤到身后仍视为越过。", Task{Type: "trip", P: t.P}))
				}
			}
		}
	}
	f.add(append(jobs, Task{Type: "babies", Arrivals: targets}, Task{Type: "stops", Arrivals: targets}, Task{Type: "duels", InsideMove: true}, Task{Type: "tiles", Arrivals: targets})...)
}
func (f *referee) stops(t Task) {
	arrivals := []Target{}
	arrived := map[int]bool{}
	for _, a := range t.Arrivals {
		if f.live(a.P) && f.s.Racers[a.P].Pos == a.To {
			arrivals = append(arrivals, a)
			arrived[a.P] = true
		}
	}
	jobs := []Task{}
	for _, p := range f.order() {
		id := f.power(p)
		pos := f.s.Racers[p].Pos
		if id == "baba_yaga" {
			for q, r := range f.s.Racers {
				if q != p && f.live(q) && r.Pos == pos && (arrived[p] || arrived[q]) && !(arrived[p] && arrived[q]) {
					jobs = append(jobs, action(p, id, "共同停格，令对方绊倒。", Task{Type: "trip", P: q}))
				}
			}
		}
		if id == "mouth" && arrived[p] {
			others := []int{}
			for q, r := range f.s.Racers {
				if q != p && f.live(q) && r.Pos == pos {
					others = append(others, q)
				}
			}
			if len(others) == 1 && !arrived[others[0]] {
				jobs = append(jobs, action(p, id, "停到恰有一名其他选手的格子，将其淘汰。", Task{Type: "eliminate", P: others[0]}))
			}
		}
		if id == "romantic" {
			seen := map[int]bool{}
			for _, a := range arrivals {
				pair := []int{}
				for q, r := range f.s.Racers {
					if f.live(q) && r.Pos == a.To {
						pair = append(pair, q)
					}
				}
				if len(pair) == 2 && !(arrived[pair[0]] && arrived[pair[1]]) && !seen[a.To] {
					seen[a.To] = true
					jobs = append(jobs, action(p, id, "恰有两名选手共同停格，前进 2 格。", movement(p, 2, false)))
				}
			}
		}
	}
	f.add(jobs...)
}
func (f *referee) tiles(t Task) {
	if !f.s.Wild {
		return
	}
	valid := []Target{}
	for _, a := range t.Arrivals {
		if f.live(a.P) && f.s.Racers[a.P].Pos == a.To {
			valid = append(valid, a)
		}
	}
	if len(valid) == 0 {
		return
	}
	a := valid[0]
	if len(valid) > 1 {
		f.add(Task{Type: "tiles", Arrivals: valid[1:]})
	}
	tile := wildTiles[a.To]
	switch tile.Kind {
	case "star":
		f.s.Racers[a.P].Points++
		f.log("星格 +1 分", "停在星格，获得 1 分。", "track", a.P, "")
	case "trip":
		f.s.Racers[a.P].Tripped = true
		f.log("赛道绊倒", "下次跳过主移动。", "track", a.P, "")
	case "arrow":
		f.log("箭头格", fmt.Sprintf("独立移动 %+d 格。", tile.Value), "track", a.P, "")
		f.add(movement(a.P, tile.Value, false))
	}
}

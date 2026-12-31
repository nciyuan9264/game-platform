package hunao

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

func (f *referee) setup(t Task) {
	p, id := t.P, t.Ability
	if !f.live(p) {
		return
	}
	key := id + ":" + strconv.Itoa(len(f.s.Deck))
	if slices.Contains(t.Seen, key) {
		f.log("停止循环借用", "这段赛前能力已执行一轮。", "system", p, "")
		return
	}
	seen := append(slices.Clone(t.Seen), key)
	switch id {
	case "egg":
		n := min(3, len(f.s.Deck))
		if n == 0 {
			f.log("牌堆已空", "本场使用普通主移动。", "system", p, "")
			return
		}
		cards := slices.Clone(f.s.Deck[:n])
		f.s.Deck = f.s.Deck[n:]
		opts := []Option{}
		for _, id := range cards {
			opts = append(opts, Option{Value: id, Label: athleteName(id), AthleteID: id, Hint: athleteByID[id].Ability})
		}
		f.ask("setup", p, "破壳吧，挑一种本领", "选择借用能力，保留蛋的棋子。", opts, Task{Type: "setup-choice", P: p, Source: "egg", Seen: seen})
	case "twin":
		if len(f.s.Champions) == 0 {
			f.log("暂无冠军可借用", "本场使用普通主移动。", "system", p, "")
			return
		}
		opts := []Option{}
		for i, c := range f.s.Champions {
			opts = append(opts, Option{Value: strconv.Itoa(i), Label: athleteName(c.ID), AthleteID: c.ID, Hint: fmt.Sprintf("第 %d 场冠军", c.Lap+1)})
		}
		opts = append(opts, Option{Value: "skip", Label: "这次不借用"})
		f.ask("setup", p, "借来冠军的本领", "仍使用双胞胎棋子。", opts, Task{Type: "setup-choice", P: p, Source: "twin", Seen: seen})
	case "sisyphus":
		f.add(action(p, id, "赛前获得 4 分。", Task{Type: "sisyphus-bonus", P: p}))
	}
}
func (f *referee) leaders() []int {
	leaders := []int{}
	pos := -1
	for p, r := range f.s.Racers {
		if !f.live(p) {
			continue
		}
		if r.Pos > pos {
			leaders = []int{p}
			pos = r.Pos
		} else if r.Pos == pos {
			leaders = append(leaders, p)
		}
	}
	return leaders
}
func (f *referee) resolveCopy(q int, visited []int) string {
	if !f.live(q) {
		return ""
	}
	r := f.s.Racers[q]
	if basePower(r) != "copycat" {
		return basePower(r)
	}
	if r.CopyTarget != nil && *r.CopyTarget == q {
		return r.CopiedPower
	}
	if slices.Contains(visited, q) || r.CopyTarget == nil {
		return ""
	}
	return f.resolveCopy(*r.CopyTarget, append(visited, q))
}
func (f *referee) setCopy(p, q int, key string) {
	r := &f.s.Racers[p]
	old := r.CopiedPower
	r.CopyTarget = ptr(q)
	r.LeadKey = key
	if q != p {
		r.CopiedPower = f.resolveCopy(q, []int{p})
	}
	if old != r.CopiedPower {
		f.log(f.name(p)+" · 能力更新", "复制"+athleteName(r.CopiedPower)+"的能力，不补发赛前效果。", "power", p, "copycat")
	}
}
func (f *referee) syncCopies(t Task) {
	cats := []int{}
	for _, p := range f.order() {
		if f.live(p) && basePower(f.s.Racers[p]) == "copycat" {
			cats = append(cats, p)
		}
	}
	done := slices.Clone(t.Done)
	for _, p := range cats {
		if slices.Contains(done, p) {
			continue
		}
		leaders := f.leaders()
		if len(leaders) == 0 {
			return
		}
		parts := []string{}
		for _, q := range leaders {
			parts = append(parts, strconv.Itoa(q))
		}
		key := strings.Join(parts, ",")
		r := &f.s.Racers[p]
		if len(leaders) > 1 && (r.LeadKey != key || (t.Force != nil && *t.Force == p)) {
			if t.InsideMove {
				done = append(done, p)
				continue
			}
			if f.s.Context != nil && f.s.Context.AwaitingMain && (t.Force == nil || *t.Force != p) {
				done = append(done, p)
				continue
			}
			opts := []Option{}
			for _, q := range leaders {
				opts = append(opts, f.option(q))
			}
			f.ask("copy", p, "领跑者不止一个", "选择复制谁的能力，同一次动作中保持选择。", opts, Task{Type: "copy-choice", P: p, Key: key, Done: done})
			return
		}
		q := leaders[0]
		if r.CopyTarget != nil && slices.Contains(leaders, *r.CopyTarget) {
			q = *r.CopyTarget
		}
		next := r.CopiedPower
		if q != p {
			next = f.resolveCopy(q, []int{p})
		}
		if r.LeadKey != key || r.CopyTarget == nil || *r.CopyTarget != q || r.CopiedPower != next {
			f.setCopy(p, q, key)
		}
		done = append(done, p)
	}
	for _, p := range cats {
		r := &f.s.Racers[p]
		if r.CopyTarget != nil {
			r.CopiedPower = f.resolveCopy(*r.CopyTarget, []int{p})
		}
	}
}
func (f *referee) startPower(p int) {
	id := f.power(p)
	r := f.s.Racers[p]
	others := []int{}
	for _, q := range f.order() {
		if q != p && f.live(q) {
			others = append(others, q)
		}
	}
	switch id {
	case "lovable_loser":
		last := true
		for _, q := range others {
			if f.s.Racers[q].Pos <= r.Pos {
				last = false
			}
		}
		if last {
			f.add(action(p, id, "独自在最后一名，获得 1 分。", Task{Type: "point", P: p, N: 1}))
		}
	case "mastermind":
		if r.TurnsTaken == 0 && r.Prediction == nil {
			opts := []Option{}
			for _, q := range f.order() {
				if f.live(q) {
					opts = append(opts, f.option(q))
				}
			}
			f.ask("prediction", p, "先押一位冠军", "预测命中立即获得第二名，预测自己可以拿两份名次。", opts, Task{Type: "prophecy", P: p})
		}
	case "cheerleader":
		f.ask("start", p, "给落后选手一点鼓励？", "最后者同时移动 2 格，然后自己移动 1 格。", []Option{{Value: "cheer", Label: "为最后一名加油"}, {Value: "skip", Label: "这次不加油"}}, Task{Type: "start-choice", P: p, Ability: id})
	case "hypnotist":
		opts := []Option{}
		for _, q := range others {
			opts = append(opts, f.option(q))
		}
		opts = append(opts, Option{Value: "skip", Label: "暂不催眠"})
		f.ask("start", p, "谁来陪你跑一格？", "将对方传送到自己所在格，之后仍可主移动。", opts, Task{Type: "start-choice", P: p, Ability: id})
	case "third_wheel":
		positions := map[int]int{}
		for q, x := range f.s.Racers {
			if f.live(q) {
				positions[x.Pos]++
			}
		}
		opts := []Option{}
		for pos := 0; pos <= 30; pos++ {
			if positions[pos] == 2 {
				opts = append(opts, Option{Value: strconv.Itoa(pos), Label: fmt.Sprintf("传送到 %d 格", pos)})
			}
		}
		if len(opts) > 0 {
			opts = append(opts, Option{Value: "skip", Label: "这次不凑热闹"})
			f.ask("start", p, "两个人，正好缺你", "传送到恰有两名选手的格子，之后仍可主移动。", opts, Task{Type: "start-choice", P: p, Ability: id})
		}
	case "party_animal":
		specs := []Spec{}
		for _, q := range others {
			n := sign(r.Pos - f.s.Racers[q].Pos)
			if n != 0 {
				specs = append(specs, Spec{P: q, N: n})
			}
		}
		f.add(action(p, id, "其他选手同时朝我移动 1 格。", Task{Type: "move", Specs: specs}))
	}
}
func sign(n int) int {
	if n < 0 {
		return -1
	}
	if n > 0 {
		return 1
	}
	return 0
}
func (f *referee) startChoice(t Task) {
	if t.Answer == "skip" {
		return
	}
	p := t.P
	switch t.Ability {
	case "cheerleader":
		last := 31
		for q, r := range f.s.Racers {
			if f.live(q) {
				last = min(last, r.Pos)
			}
		}
		specs := []Spec{}
		for q, r := range f.s.Racers {
			if f.live(q) && r.Pos == last {
				specs = append(specs, Spec{P: q, N: 2})
			}
		}
		f.add(action(p, t.Ability, "落后选手前进，然后自己前进。", Task{Type: "move", Specs: specs}, movement(p, 1, false)))
	case "hypnotist":
		q, _ := strconv.Atoi(t.Answer)
		f.add(action(p, t.Ability, "催眠传送。", Task{Type: "warp", Targets: []Target{{P: q, To: f.s.Racers[p].Pos}}}))
	case "third_wheel":
		pos, _ := strconv.Atoi(t.Answer)
		f.add(action(p, t.Ability, "传送到两名选手所在格。", Task{Type: "warp", Targets: []Target{{P: p, To: pos}}}))
	}
}
func (f *referee) duelKey(p int) string { return signature([]any{p, f.s.TurnCount, f.geometry()}) }
func (f *referee) duels(t Task) {
	if t.InsideMove && f.s.Context != nil && f.s.Context.AwaitingMain {
		return
	}
	for _, p := range f.holders("duelist") {
		if slices.Contains(t.Offered, p) || f.s.DuelDeclines[p] == f.duelKey(p) {
			continue
		}
		opts := []Option{}
		for _, q := range f.order() {
			if q != p && f.live(q) && f.s.Racers[q].Pos == f.s.Racers[p].Pos {
				opts = append(opts, f.option(q))
			}
		}
		if len(opts) == 0 {
			continue
		}
		opts = append(opts, Option{Value: "skip", Label: "这次不决斗"})
		f.ask("duel", p, "同一格？来决斗！", "双方掷骰，胜者前进 2 格；决斗家赢平局。", opts, Task{Type: "duel-choice", P: p, Offered: t.Offered})
		return
	}
}
func (f *referee) duelChoice(t Task) {
	p := t.P
	if t.Answer == "skip" {
		f.s.DuelDeclines[p] = f.duelKey(p)
		f.add(Task{Type: "duels", Offered: append(t.Offered, p)})
		return
	}
	q, _ := strconv.Atoi(t.Answer)
	if !f.live(q) || f.s.Racers[p].Pos != f.s.Racers[q].Pos {
		return
	}
	delete(f.s.DuelDeclines, p)
	a, b := f.die(), f.die()
	winner := p
	if b > a || (a == b && basePower(f.s.Racers[p]) == "copycat" && basePower(f.s.Racers[q]) == "duelist") {
		winner = q
	}
	job := action(p, "duelist", fmt.Sprintf("%s %d 点，%s %d 点；胜者前进 2 格。", f.name(p), a, f.name(q), b), movement(winner, 2, false))
	job.Dice = []Dice{{Player: p, Value: a}, {Player: q, Value: b}}
	f.add(job, Task{Type: "copies"}, Task{Type: "duels"})
}
func (f *referee) mainAmount(p, die int) int {
	r := f.s.Racers[p]
	n := die
	switch f.power(p) {
	case "hare":
		n += 2
	case "blimp":
		if r.Pos < 15 {
			n += 3
		} else {
			n--
		}
	case "party_animal":
		for q, x := range f.s.Racers {
			if q != p && f.live(q) && x.Pos == r.Pos {
				n++
			}
		}
	}
	for _, q := range f.order() {
		if q != p && f.power(q) == "gunk" {
			n--
		}
		if f.power(q) == "coach" && f.s.Racers[q].Pos == r.Pos {
			n++
		}
	}
	return max(0, n)
}
func (f *referee) possibleMain(p int) bool {
	if f.power(p) == "hare" {
		alone := true
		for q, x := range f.s.Racers {
			if q != p && f.live(q) && x.Pos >= f.s.Racers[p].Pos {
				alone = false
			}
		}
		if alone {
			return false
		}
	}
	for die := 1; die <= 6; die++ {
		if f.canStep(p, f.mainAmount(p, die)) {
			return true
		}
		if f.power(p) == "rocket_scientist" && f.canStep(p, f.mainAmount(p, die*2)) {
			return true
		}
		if f.power(p) == "alchemist" && die <= 2 && f.canStep(p, f.mainAmount(p, 4)) {
			return true
		}
	}
	return false
}
func (f *referee) deadlock() {
	active := []int{}
	for p := range f.s.Racers {
		if f.live(p) {
			active = append(active, p)
			if f.possibleMain(p) {
				return
			}
		}
	}
	steps := map[string][]int{"scoocher": {1}, "dicemonger": {1}, "inchworm": {1}, "lackey": {2}, "romantic": {2}, "heckler": {2}, "duelist": {2}, "cheerleader": {1, 2}}
	for _, p := range active {
		id := f.power(p)
		for _, n := range steps[id] {
			if f.canStep(p, n) {
				return
			}
		}
		if id == "sisyphus" && f.s.Racers[p].Pos != 0 {
			return
		}
		if basePower(f.s.Racers[p]) == "copycat" {
			return
		}
		if slices.Contains([]string{"hypnotist", "third_wheel", "flip_flop", "party_animal", "centaur"}, id) {
			for _, q := range active {
				if f.s.Racers[q].Pos != f.s.Racers[p].Pos {
					return
				}
			}
		}
	}
	f.end("所有选手都无法继续移动", "本场立即结束，不补发剩余名次积分。")
}

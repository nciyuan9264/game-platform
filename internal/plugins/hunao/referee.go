package hunao

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

func ptr[T any](v T) *T { return &v }
func basePower(r Racer) string {
	if r.Borrowed != "" {
		return r.Borrowed
	}
	return r.ID
}
func powerOf(r Racer) string {
	if basePower(r) == "copycat" {
		return r.CopiedPower
	}
	return basePower(r)
}
func liveRacer(r Racer) bool { return r.Rank == 0 && !r.Eliminated }
func clone[T any](v T) T     { b, _ := json.Marshal(v); var out T; _ = json.Unmarshal(b, &out); return out }
func signature(v any) string { b, _ := json.Marshal(v); return string(b) }

type referee struct {
	s     *Race
	die   func() int
	trace []string
}

func (f *referee) live(p int) bool { return p >= 0 && p < len(f.s.Racers) && liveRacer(f.s.Racers[p]) }
func (f *referee) power(p int) string {
	if !f.live(p) {
		return ""
	}
	return powerOf(f.s.Racers[p])
}
func (f *referee) name(p int) string { return athleteName(f.s.Racers[p].ID) }
func (f *referee) order() []int {
	out := []int{}
	for i := range f.s.Racers {
		out = append(out, (f.s.Turn+i)%len(f.s.Racers))
	}
	return out
}
func (f *referee) holders(id string) []int {
	out := []int{}
	for _, p := range f.order() {
		if f.power(p) == id {
			out = append(out, p)
		}
	}
	return out
}
func (f *referee) add(tasks ...Task) {
	for i := range tasks {
		if tasks[i].Trace == nil {
			tasks[i].Trace = slices.Clone(f.trace)
		}
	}
	f.s.Queue = append(tasks, f.s.Queue...)
}
func (f *referee) log(title, text, kind string, p int, ability string) {
	f.s.Serial++
	e := Event{Serial: f.s.Serial, Title: title, Text: text, Kind: kind, Ability: ability, Dice: []Dice{}, Paths: map[string][]int{}, Snapshot: clone(f.s.Racers)}
	if p >= 0 {
		e.Source = f.s.Racers[p].ID
		e.Actor = ptr(p)
	}
	f.s.History = append(f.s.History, e)
}
func (f *referee) ask(kind string, p int, title, text string, options []Option, resume Task) {
	if len(options) == 0 {
		return
	}
	f.s.Serial++
	resume.Trace = slices.Clone(f.trace)
	f.s.Pending = &Decision{Key: f.s.Serial, Kind: kind, Actor: p, Title: title, Text: text, Options: options, Resume: resume}
}
func (f *referee) option(p int) Option {
	r := f.s.Racers[p]
	return Option{Value: strconv.Itoa(p), Label: f.name(p), Hint: fmt.Sprintf("位置 %d", r.Pos), AthleteID: r.ID, Player: ptr(p)}
}
func action(p int, id, text string, steps ...Task) Task {
	return Task{Type: "power", P: p, Ability: id, Text: text, Steps: steps}
}
func movement(p, n int, main bool) Task {
	return Task{Type: "move", Specs: []Spec{{P: p, N: n}}, Main: main}
}
func (f *referee) end(title, text string) {
	f.s.Done = true
	f.s.Phase = "done"
	f.s.EndReason = title
	f.s.Pending = nil
	f.s.Queue = []Task{}
	f.log(title, text, "system", -1, "")
}
func (f *referee) award(p, rank int, label string) {
	r := &f.s.Racers[p]
	points := 3 + f.s.Lap
	if rank == 2 {
		points = 1 + f.s.Lap
	}
	if r.Rank == 0 {
		r.Rank = rank
	}
	r.Awards = append(r.Awards, rank)
	r.Points += points
	r.Tripped = false
	f.s.Ranked = append(f.s.Ranked, p)
	f.log(f.name(p)+" · "+label, fmt.Sprintf("第 %d 名 · +%d 分", rank, points), "finish", p, "")
	if len(f.s.Ranked) >= 2 {
		f.end("本场结束", "第二名已产生，剩余名次不补发。")
	}
}
func (f *referee) finish(p int) {
	if f.s.Done || !f.live(p) {
		return
	}
	prophets := []int{}
	for _, q := range f.holders("mastermind") {
		if f.s.Racers[q].Prediction != nil && *f.s.Racers[q].Prediction == p {
			prophets = append(prophets, q)
		}
	}
	f.award(p, len(f.s.Ranked)+1, "冲线")
	if f.s.Done {
		return
	}
	if len(f.s.Ranked) == 1 && len(prophets) > 0 {
		slices.SortStableFunc(prophets, func(a, b int) int {
			return boolInt(basePower(f.s.Racers[a]) == "copycat") - boolInt(basePower(f.s.Racers[b]) == "copycat")
		})
		q := prophets[0]
		f.log(f.name(q)+" · 预言命中", "获得第二名，本场立即结束。", "power", q, "mastermind")
		f.award(q, 2, "预言成功")
		return
	}
	f.lastStanding()
}
func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
func (f *referee) lastStanding() {
	if f.s.Done {
		return
	}
	left := []int{}
	for p := range f.s.Racers {
		if f.live(p) {
			left = append(left, p)
		}
	}
	if len(left) == 1 {
		f.award(left[0], len(f.s.Ranked)+1, "最后一名在场选手")
		if !f.s.Done {
			f.end("本场结束", "只剩一名在场选手。")
		}
	} else if len(left) == 0 {
		f.end("本场结束", "已无在场选手。")
	}
}
func (f *referee) geometry() any {
	out := []any{}
	for _, r := range f.s.Racers {
		out = append(out, []any{r.Pos, r.Tripped, r.Rank, r.Eliminated, powerOf(r)})
	}
	return out
}
func (f *referee) run() error {
	for count := 0; len(f.s.Queue) > 0 && f.s.Pending == nil && !f.s.Done; count++ {
		if count > 20000 {
			return errors.New("能力链未收敛，请重试并保留对局记录")
		}
		t := f.s.Queue[0]
		f.s.Queue = f.s.Queue[1:]
		f.trace = t.Trace
		if t.Type == "move" || t.Type == "power" {
			key := signature([]any{t.Type, t.P, t.Ability, t.Text, t.Specs, f.geometry()})
			if slices.Contains(f.trace, key) {
				f.log("循环已执行一轮", "停止这段重复连锁，继续处理其他独立动作。", "system", -1, "")
				continue
			}
			f.trace = append(slices.Clone(f.trace), key)
		}
		if e := f.step(t); e != nil {
			return e
		}
	}
	return nil
}
func (f *referee) step(t Task) error {
	s := f.s
	p := t.P
	ctx := s.Context
	switch t.Type {
	case "power":
		if !f.live(p) {
			break
		}
		f.log(f.name(p)+" · 能力", t.Text, "power", p, t.Ability)
		if len(t.Dice) > 0 {
			s.History[len(s.History)-1].Dice = t.Dice
		}
		jobs := slices.Clone(t.Steps)
		for _, q := range f.holders("scoocher") {
			if q != p {
				jobs = append(jobs, action(q, "scoocher", "响应其他选手能力，前进 1 格。", movement(q, 1, false)))
			}
		}
		f.add(jobs...)
	case "ready":
		s.Phase = "ready"
		s.Context = nil
	case "setup":
		f.setup(t)
	case "setup-choice":
		if t.Answer == "skip" {
			break
		}
		id := t.Answer
		if t.Source == "twin" {
			i, e := strconv.Atoi(t.Answer)
			if e != nil || i < 0 || i >= len(s.Champions) {
				return errors.New("无效的冠军选择")
			}
			id = s.Champions[i].ID
		}
		r := &s.Racers[p]
		r.Borrowed = id
		r.CopiedPower = ""
		r.CopyTarget = nil
		r.LeadKey = ""
		f.add(action(p, t.Source, "本场借用"+athleteName(id)+"的能力。", Task{Type: "setup", P: p, Ability: id, Seen: t.Seen}), Task{Type: "copies"})
	case "sisyphus-bonus":
		s.Racers[p].Points += 4
		f.log(f.name(p)+" · 赛前 +4 分", "积分已经入账。", "power", p, "sisyphus")
	case "copies":
		f.syncCopies(t)
	case "copy-choice":
		q, _ := strconv.Atoi(t.Answer)
		f.setCopy(p, q, t.Key)
		f.add(Task{Type: "copies", Done: append(t.Done, p)})
	case "barrier":
		f.add(Task{Type: "copies"}, Task{Type: "babies"}, Task{Type: "duels"})
	case "turn-start":
		if !f.live(s.Turn) {
			f.nextTurn()
			break
		}
		r := s.Racers[s.Turn]
		lead := true
		for q, x := range s.Racers {
			if q != s.Turn && f.live(q) && x.Pos >= r.Pos {
				lead = false
			}
		}
		s.Phase = "turn"
		s.Context = &TurnContext{Player: s.Turn, StartPos: r.Pos, HareSkip: f.power(s.Turn) == "hare" && lead}
		f.add(Task{Type: "start-power", P: s.Turn}, Task{Type: "barrier"}, Task{Type: "main", P: s.Turn}, Task{Type: "barrier"}, Task{Type: "end-effects", P: s.Turn}, Task{Type: "barrier"}, Task{Type: "end-turn"})
	case "start-power":
		f.startPower(p)
	case "start-choice":
		f.startChoice(t)
	case "prophecy":
		q, _ := strconv.Atoi(t.Answer)
		s.Racers[p].Prediction = ptr(q)
		f.add(action(p, "mastermind", "预测"+f.name(q)+"夺冠。"))
	case "main":
		f.main(p)
	case "main-choice":
		f.mainChoice(t)
	case "prediction":
		if t.Answer != "skip" {
			q, _ := strconv.Atoi(t.Answer)
			ctx.Prediction = ptr(q)
		}
		f.add(Task{Type: "roll", P: p})
	case "roll":
		ctx.Die = f.die()
		ctx.UsedDice = true
		f.log(fmt.Sprintf("掷出 %d 点", ctx.Die), "确认最终点数后，再结算点数能力。", "roll", p, "")
		s.History[len(s.History)-1].Dice = []Dice{{Player: p, Value: ctx.Die}}
		if ctx.MagicianRerolls > 0 || ctx.MerchantRerolled {
			s.History[len(s.History)-1].Motion = "reroll"
		}
		f.add(Task{Type: "reroll-menu", P: p})
	case "reroll-menu":
		f.rerollMenu(p)
	case "reroll-choice":
		if t.Answer == "keep" {
			f.add(Task{Type: "final-roll", P: p})
			break
		}
		jobs := []Task{}
		if t.Answer == "magician" {
			ctx.MagicianRerolls++
			jobs = append(jobs, action(p, "magician", "重掷，旧点数视为未发生。"))
		} else {
			ctx.MerchantRerolled = true
		}
		for _, q := range f.holders("dicemonger") {
			if q != p || t.Answer == "merchant" {
				steps := []Task{}
				if q != p {
					steps = append(steps, movement(q, 1, false))
				}
				jobs = append(jobs, action(q, "dicemonger", "使用重掷机会；其他人重掷时商人前进 1 格。", steps...))
			}
		}
		f.add(append(jobs, Task{Type: "copies"}, Task{Type: "roll", P: p})...)
	case "final-roll":
		f.finalRoll(p)
	case "set-next":
		ctx.NextPlayer = ptr(p)
	case "cancel-main":
		ctx.Cancelled = true
	case "sisyphus-reset":
		ctx.Cancelled = true
		if s.Bank[p]+s.Racers[p].Points > 0 {
			s.Racers[p].Points--
		}
		f.add(Task{Type: "warp", Targets: []Target{{P: p, To: 0}}})
	case "modify-menu":
		f.modifyMenu(p)
	case "modify-choice":
		if t.Answer == "double" {
			f.add(action(p, "rocket_scientist", "主移动翻倍，完成后绊倒。", Task{Type: "amount", Op: "double"}, Task{Type: "rocket"}))
		}
		if t.Answer == "four" {
			f.add(action(p, "alchemist", "主移动替换为 4 格。", Task{Type: "amount", Op: "set", N: 4}))
		}
	case "rocket":
		ctx.Rocket = true
	case "amount":
		switch t.Op {
		case "double":
			ctx.Amount *= 2
		case "set":
			ctx.Amount = t.N
		default:
			ctx.Amount += t.N
		}
	case "modifiers":
		f.modifiers(p)
	case "main-move":
		ctx.AwaitingMain = false
		if f.live(p) && !ctx.Cancelled {
			if ctx.Amount > 0 {
				f.add(movement(p, ctx.Amount, true))
			} else {
				f.log("主移动为 0", "不触发移动、越过或停格能力。", "system", p, "")
			}
		}
	case "after-main":
		if ctx.Rocket && f.live(p) {
			s.Racers[p].Tripped = true
			f.log(f.name(p)+"绊倒", "下次跳过主移动，其他能力仍然有效。", "power", p, "rocket_scientist")
		}
	case "trip":
		if f.live(p) {
			s.Racers[p].Tripped = true
			f.log(f.name(p)+"绊倒", "下次跳过主移动，其他能力仍然有效。", "system", p, "")
		}
	case "point":
		if f.live(p) {
			s.Racers[p].Points += t.N
			f.log(f.name(p)+" · 能力得分", fmt.Sprintf("获得 %d 分。", t.N), "power", p, "")
		}
	case "move":
		specs := []Spec{}
		for _, x := range t.Specs {
			if f.live(x.P) && x.N != 0 {
				specs = append(specs, x)
			}
		}
		if len(specs) > 0 {
			f.add(Task{Type: "ride-menu", Specs: specs, Main: t.Main})
		}
	case "ride-menu":
		f.rideMenu(t)
	case "ride-choice":
		specs := slices.Clone(t.Specs)
		if t.Answer != "skip" {
			q, _ := strconv.Atoi(t.Answer)
			specs = slices.DeleteFunc(specs, func(x Spec) bool { return x.P == p })
			specs = append(specs, Spec{P: p, Follow: ptr(q)})
		}
		f.add(Task{Type: "ride-menu", Specs: specs, Main: t.Main, Asked: append(t.Asked, p)})
	case "commit-move":
		f.commitMove(t)
	case "warp":
		f.warp(t)
	case "finish-check":
		if f.live(p) && s.Racers[p].Pos >= 30 {
			f.finish(p)
		}
	case "passing":
		f.passing(t)
	case "babies":
		f.babies(t)
	case "push":
		f.push(t)
	case "stops":
		f.stops(t)
	case "eliminate":
		if f.live(p) {
			r := &s.Racers[p]
			r.Eliminated = true
			s.Eliminations++
			r.EliminationOrder = s.Eliminations
			r.Tripped = false
			f.log(f.name(p)+"被淘汰", "本场能力停止，已获得的积分保留。", "eliminate", p, "")
			f.lastStanding()
		}
	case "tiles":
		f.tiles(t)
	case "duels":
		f.duels(t)
	case "duel-choice":
		f.duelChoice(t)
	case "end-effects":
		if abs(s.Racers[p].Pos-ctx.StartPos) <= 1 {
			jobs := []Task{}
			for _, q := range f.holders("heckler") {
				jobs = append(jobs, action(q, "heckler", "对方回合移动不超过 1 格，前进 2 格。", movement(q, 2, false)))
			}
			f.add(jobs...)
		}
	case "end-turn":
		f.nextTurn()
	default:
		return fmt.Errorf("unknown Hunao task %q", t.Type)
	}
	return nil
}
func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
func (f *referee) skip(p int) string {
	if f.s.Racers[p].Tripped {
		return "从绊倒中恢复"
	}
	if f.s.Context != nil && f.s.Context.HareSkip {
		return "独自领先，跳过主移动"
	}
	return ""
}
func (f *referee) main(p int) {
	if !f.live(p) || f.s.Context == nil {
		return
	}
	opts := []Option{{Value: "roll", Label: "掷骰开跑"}}
	title := "轮到" + f.name(p) + "开跑"
	if reason := f.skip(p); reason != "" {
		title = reason
		opts = []Option{{Value: "recover", Label: "恢复 / 跳过主移动"}}
	} else {
		if f.power(p) == "legs" {
			opts = append(opts, Option{Value: "five", Label: "固定前进 5 格"})
		}
		if f.power(p) == "flip_flop" {
			for _, q := range f.order() {
				if q != p && f.live(q) {
					o := f.option(q)
					o.Value = "swap:" + o.Value
					o.Label = "与" + o.Label + "互换"
					opts = append(opts, o)
				}
			}
		}
		if basePower(f.s.Racers[p]) == "copycat" && len(f.leaders()) > 1 {
			opts = append(opts, Option{Value: "copy", Label: "更换并列领跑者"})
		}
	}
	f.ask("main", p, title, "主移动前可以查看全场位置与能力。", opts, Task{Type: "main-choice", P: p})
}
func (f *referee) mainChoice(t Task) {
	p := t.P
	ctx := f.s.Context
	if t.Answer == "recover" {
		f.s.Racers[p].Tripped = false
		ctx.Cancelled = true
		f.log("跳过主移动", "恢复站立，其他能力仍然结算。", "system", p, "")
		return
	}
	if t.Answer == "copy" {
		ctx.CopyChanged = true
		f.add(Task{Type: "copies", Force: ptr(p)}, Task{Type: "main", P: p})
		return
	}
	if strings.HasPrefix(t.Answer, "swap:") {
		q, _ := strconv.Atoi(strings.TrimPrefix(t.Answer, "swap:"))
		f.add(action(p, "flip_flop", "同时交换位置，不掷骰。", Task{Type: "warp", Targets: []Target{{P: p, To: f.s.Racers[q].Pos}, {P: q, To: f.s.Racers[p].Pos}}}))
		return
	}
	ctx.AwaitingMain = true
	if t.Answer == "five" {
		ctx.Amount = 5
		f.add(action(p, "legs", "固定使用 5 格主移动。"), Task{Type: "modifiers", P: p}, Task{Type: "main-move", P: p}, Task{Type: "after-main", P: p})
		return
	}
	if f.power(p) == "genius" {
		opts := []Option{}
		for n := 1; n <= 6; n++ {
			opts = append(opts, Option{Value: strconv.Itoa(n), Label: fmt.Sprintf("预测 %d 点", n)})
		}
		opts = append(opts, Option{Value: "skip", Label: "不预测"})
		f.ask("prediction", p, "先猜一个点数", "以最终保留的主移动点数判断。", opts, Task{Type: "prediction", P: p})
	} else {
		f.add(Task{Type: "roll", P: p})
	}
}
func (f *referee) rerollMenu(p int) {
	ctx := f.s.Context
	opts := []Option{{Value: "keep", Label: fmt.Sprintf("使用 %d 点", ctx.Die)}}
	if f.power(p) == "magician" && ctx.MagicianRerolls < 2 {
		opts = append(opts, Option{Value: "magician", Label: fmt.Sprintf("再变一次（余 %d 次）", 2-ctx.MagicianRerolls)})
	}
	if len(f.holders("dicemonger")) > 0 && !ctx.MerchantRerolled {
		opts = append(opts, Option{Value: "merchant", Label: "商人重掷（余 1 次）"})
	}
	if len(opts) == 1 {
		f.add(Task{Type: "final-roll", P: p})
		return
	}
	f.ask("reroll", p, fmt.Sprintf("%d 点，再来一次？", ctx.Die), "重掷后只能使用新结果。", opts, Task{Type: "reroll-choice", P: p})
}
func (f *referee) finalRoll(p int) {
	ctx := f.s.Context
	ctx.Amount = ctx.Die
	jobs := []Task{}
	for _, q := range f.order() {
		id := f.power(q)
		if q == p && id == "genius" && ctx.Prediction != nil && *ctx.Prediction == ctx.Die {
			jobs = append(jobs, action(q, id, "预测命中，获得额外回合。", Task{Type: "set-next", P: q}))
		}
		if q == p && id == "sisyphus" && ctx.Die == 6 {
			jobs = append(jobs, action(q, id, "掷出 6，传送回起点并失去 1 分。", Task{Type: "sisyphus-reset", P: q}))
		}
		if q != p && id == "lackey" && ctx.Die == 6 {
			jobs = append(jobs, action(q, id, "其他人掷出 6，先前进 2 格。", movement(q, 2, false)))
		}
		if q != p && id == "inchworm" && ctx.Die == 1 {
			jobs = append(jobs, action(q, id, "其他人掷出 1，取消其主移动并前进 1 格。", Task{Type: "cancel-main"}, movement(q, 1, false)))
		}
	}
	if ctx.Die == 1 {
		holders := f.holders("skipper")
		slices.SortStableFunc(holders, func(a, b int) int {
			return boolInt(basePower(f.s.Racers[b]) == "copycat") - boolInt(basePower(f.s.Racers[a]) == "copycat")
		})
		for _, q := range holders {
			jobs = append(jobs, action(q, "skipper", "掷出 1，下一回合由船长行动。", Task{Type: "set-next", P: q}))
		}
	}
	f.add(append(jobs, Task{Type: "modify-menu", P: p}, Task{Type: "modifiers", P: p}, Task{Type: "main-move", P: p}, Task{Type: "after-main", P: p})...)
}
func (f *referee) modifyMenu(p int) {
	ctx := f.s.Context
	if ctx.Cancelled || !f.live(p) {
		return
	}
	if f.power(p) == "rocket_scientist" {
		f.ask("modify", p, fmt.Sprintf("%d 点，稳跑还是起飞？", ctx.Die), "翻倍后会绊倒，下次跳过主移动。", []Option{{Value: "double", Label: "翻倍冲刺"}, {Value: "keep", Label: "正常前进"}}, Task{Type: "modify-choice", P: p})
	}
	if f.power(p) == "alchemist" && ctx.Die <= 2 {
		f.ask("modify", p, "把小点数炼成四格", "替换步数，不改变骰子点数。", []Option{{Value: "four", Label: "转化为 4 格"}, {Value: "keep", Label: "保留点数"}}, Task{Type: "modify-choice", P: p})
	}
}
func (f *referee) modifiers(p int) {
	ctx := f.s.Context
	if ctx.Cancelled || !f.live(p) {
		return
	}
	jobs := []Task{}
	for _, q := range f.order() {
		id := f.power(q)
		n := 0
		if q == p {
			switch id {
			case "hare":
				n = 2
			case "blimp":
				n = -1
				if ctx.StartPos < 15 {
					n = 3
				}
			case "party_animal":
				for j, r := range f.s.Racers {
					if j != p && f.live(j) && r.Pos == f.s.Racers[p].Pos {
						n++
					}
				}
			}
		}
		if q != p && id == "gunk" {
			n = -1
		}
		if id == "coach" && f.s.Racers[q].Pos == f.s.Racers[p].Pos {
			n = 1
		}
		if n != 0 {
			jobs = append(jobs, action(q, id, fmt.Sprintf("主移动 %+d，骰子点数不变。", n), Task{Type: "amount", N: n}))
		}
	}
	f.add(jobs...)
}
func (f *referee) nextTurn() {
	ctx := f.s.Context
	if ctx != nil {
		f.s.Racers[ctx.Player].TurnsTaken++
	}
	f.s.TurnCount++
	f.s.Context = nil
	f.s.Phase = "ready"
	f.s.DuelDeclines = map[int]string{}
	if ctx != nil && ctx.NextPlayer != nil && f.live(*ctx.NextPlayer) {
		f.s.Turn = *ctx.NextPlayer
	} else {
		for i := 1; i <= len(f.s.Racers); i++ {
			next := (f.s.Turn + i) % len(f.s.Racers)
			if f.live(next) {
				f.s.Turn = next
				break
			}
		}
	}
	f.lastStanding()
	if !f.s.Done {
		f.deadlock()
	}
}

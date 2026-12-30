package goldminer

import (
	"fmt"
	"math"
	"sort"
	"time"
)

func clone(s *State) *State {
	n := *s
	n.Order = append([]string{}, s.Order...)
	n.Minerals = append([]Mineral{}, s.Minerals...)
	n.Events = append([]Event{}, s.Events...)
	n.Rounds = append([]RoundResult{}, s.Rounds...)
	n.Players = map[string]*Player{}
	for id, p := range s.Players {
		v := *p
		v.Buffs = copyBuffs(p.Buffs)
		v.NextBuffs = copyBuffs(p.NextBuffs)
		n.Players[id] = &v
	}
	return &n
}
func copyBuffs(m map[string]bool) map[string]bool {
	n := map[string]bool{}
	for k, v := range m {
		n[k] = v
	}
	return n
}
func emit(s *State, id, kind string, value int) {
	s.Events = append(s.Events, Event{len(s.Events) + 1, s.Round, s.At, id, kind, value})
}
func mix(v uint64) uint64 {
	v += 0x9e3779b97f4a7c15
	v = (v ^ (v >> 30)) * 0xbf58476d1ce4e5b9
	v = (v ^ (v >> 27)) * 0x94d049bb133111eb
	return v ^ (v >> 31)
}

const idleHookLength = 48

func swing(s *State, p *Player, at int64) float64 {
	return math.Sin(float64(at-s.RoundStart)/1000*1.45+float64(p.Seat)*0.37) * 1.15
}
func origin(s *State, p *Player) (float64, float64) {
	i := 0
	for j, id := range s.Order {
		if id == p.PlayerID {
			i = j
			break
		}
	}
	return 960 * float64(i+1) / float64(len(s.Order)+1), 66
}
func hookPoint(s *State, p *Player) (float64, float64) {
	x, y := origin(s, p)
	return x + math.Sin(p.Hook.Angle)*p.Hook.Length, y + math.Cos(p.Hook.Angle)*p.Hook.Length
}
func target(s *State) int {
	i := max(0, s.Round-1)
	if s.Mode == "competitive" {
		return s.Rules.Targets[i]
	}
	factor := 1 + 0.8*float64(s.Participants-1)
	total := 0
	prev := 0
	for _, v := range s.Rules.CooperativeTargets[:i+1] {
		total += int(math.Floor(float64(v-prev)*factor/50+0.5)) * 50
		prev = v
	}
	return total
}
func mineral(kind string) Mineral {
	m := Mineral{Kind: kind, Radius: 16, Speed: 170}
	switch kind {
	case "small":
		m.Value = 50
		m.Speed = 230
		m.Radius = 13
	case "medium":
		m.Value = 100
		m.Speed = 165
		m.Radius = 20
	case "large":
		m.Value = 500
		m.Speed = 73
		m.Radius = 31
	case "diamond":
		m.Value = 600
		m.Speed = 290
		m.Radius = 11
	case "rock":
		m.Value = 10
		m.Speed = 88
		m.Radius = 20
	case "boulder":
		m.Value = 20
		m.Speed = 52
		m.Radius = 29
	case "mole":
		m.Value = 2
		m.Speed = 235
		m.Radius = 15
	case "diamond-mole":
		m.Value = 602
		m.Speed = 230
		m.Radius = 16
	case "bone":
		m.Value = 7
		m.Speed = 245
	case "skull":
		m.Value = 20
		m.Speed = 180
	case "tnt":
		m.Radius = 19
	}
	return m
}
func makeMap(s *State) {
	groups := [][]string{{"small", "small", "medium", "large", "rock"}, {"small", "medium", "medium", "large", "rock", "boulder", "boulder"}, {"medium", "large", "diamond", "rock", "rock"}, {"small", "medium", "medium", "large", "bag", "bag", "rock"}, {"medium", "large", "diamond", "mole", "mole", "rock"}, {"medium", "medium", "large", "diamond", "boulder", "boulder"}, {"medium", "large", "large", "diamond", "boulder", "bone"}, {"medium", "large", "large", "diamond", "bag", "diamond-mole", "boulder", "boulder", "tnt"}}
	extras := [][]string{{"medium", "large"}, {"large", "skull", "skull"}, {"diamond", "large"}, {"large", "large", "diamond", "bag"}, {"diamond-mole", "diamond-mole", "large"}, {"large", "large", "diamond", "tnt", "tnt"}, {"large", "large", "diamond"}, {"large", "large", "diamond"}}
	kinds := []string{}
	for _, id := range s.Order {
		if !s.Players[id].Eliminated {
			kinds = append(kinds, groups[s.Round-1]...)
		}
	}
	kinds = append(kinds, extras[s.Round-1]...)
	s.Minerals = []Mineral{}
	seed := mix(s.Seed + uint64(s.Round))
	for i, k := range kinds {
		m := mineral(k)
		m.ID = i + 1
		placed := false
		for attempt := 0; attempt < 1000; attempt++ {
			seed = mix(seed)
			m.X = 45 + float64(seed%870)
			seed = mix(seed)
			m.Y = 140 + float64(seed%410)
			good := true
			for _, o := range s.Minerals {
				if math.Hypot(m.X-o.X, m.Y-o.Y) < m.Radius+o.Radius+7 {
					good = false
					break
				}
			}
			if good {
				placed = true
				break
			}
		}
		if !placed { // Deterministic fallback grid; dense maps remain inside the world.
			m.X = 45 + float64(i%15)*62
			m.Y = 145 + float64(i/15)*64
		}
		m.BaseX = m.X
		s.Minerals = append(s.Minerals, m)
	}
}
func startRound(s *State) {
	s.Status = "play"
	s.Round++
	s.RoundStart = s.At
	s.Deadline = s.At + int64(s.Rules.RoundSeconds)*1000
	for _, id := range s.Order {
		p := s.Players[id]
		p.RoundEarned = 0
		p.ShopReady = false
		p.Buffs = p.NextBuffs
		delete(p.Buffs, "dynamite")
		p.NextBuffs = map[string]bool{}
		p.Hook = Hook{Phase: "swing", Length: idleHookLength, IdleAt: s.At}
		p.AITargetID, p.AIThinkAt = 0, 0
	}
	makeMap(s)
	emit(s, "", "round-start", target(s))
}
func finish(s *State, reason string) {
	s.Status = "end"
	s.Deadline = 0
	result := &Result{WinnerIDs: []string{}, Ranks: map[string]int{}, Money: map[string]int{}, Reason: reason}
	ids := append([]string{}, s.Order...)
	sort.SliceStable(ids, func(i, j int) bool {
		a, b := s.Players[ids[i]], s.Players[ids[j]]
		if a.Eliminated != b.Eliminated {
			return !a.Eliminated
		}
		if a.EliminatedRound != b.EliminatedRound {
			return a.EliminatedRound > b.EliminatedRound
		}
		return a.Money > b.Money
	})
	best := -1
	for _, id := range ids {
		p := s.Players[id]
		result.Money[id] = p.Money
		rank := 1
		for _, other := range ids {
			q := s.Players[other]
			if (!q.Eliminated && p.Eliminated) || (q.Eliminated == p.Eliminated && (q.EliminatedRound > p.EliminatedRound || q.EliminatedRound == p.EliminatedRound && q.Money > p.Money)) {
				rank++
			}
		}
		result.Ranks[id] = rank
		if !p.Eliminated && p.Money > best {
			best = p.Money
		}
	}
	for _, id := range s.Order {
		p := s.Players[id]
		if s.Mode == "cooperative" && reason == "completed" || s.Mode == "competitive" && !p.Eliminated && p.Money == best {
			result.WinnerIDs = append(result.WinnerIDs, id)
		}
	}
	s.Result = result
	emit(s, "", "match-end", 0)
}
func endRound(s *State) {
	r := RoundResult{Round: s.Round, Target: target(s), Passed: true, Money: map[string]int{}, Earned: map[string]int{}, Eliminated: []string{}}
	active := 0
	for _, id := range s.Order {
		p := s.Players[id]
		r.Money[id] = p.Money
		r.Earned[id] = p.RoundEarned
		r.TeamMoney += p.Money
		if s.Mode == "competitive" && !p.Eliminated && p.Money < r.Target {
			p.Eliminated = true
			p.EliminatedRound = s.Round
			r.Eliminated = append(r.Eliminated, id)
		}
		if !p.Eliminated {
			active++
		}
		p.Hook = Hook{Phase: "swing", Length: idleHookLength, IdleAt: s.At}
		p.AITargetID, p.AIThinkAt = 0, 0
	}
	if s.Mode == "cooperative" {
		r.Passed = r.TeamMoney >= r.Target
	}
	s.Rounds = append(s.Rounds, r)
	emit(s, "", "round-end", r.TeamMoney)
	if !r.Passed {
		finish(s, "target-missed")
		return
	}
	if s.Mode == "competitive" && active <= 1 {
		finish(s, "last-miner")
		return
	}
	if s.Round == len(s.Rules.Targets) {
		finish(s, "completed")
		return
	}
	s.Status = "shop"
	s.Deadline = s.At + int64(s.Rules.ShopSeconds)*1000
	for _, id := range s.Order {
		p := s.Players[id]
		p.ShopReady = p.Eliminated
		if p.AI && !p.Eliminated {
			for _, item := range []string{"strength", "diamond", "rock", "clover", "dynamite"} {
				for _, offer := range Shop {
					if offer.ID == item && offer.Price <= aiShopBudget(s, p) && availableCash(s, p)-offer.Price >= nextCashReserve(s) {
						_ = buy(s, p, item)
					}
				}
			}
			p.ShopReady = true
		}
	}
}
func destroy(s *State, index int) {
	m := &s.Minerals[index]
	if m.Removed {
		return
	}
	m.Removed = true
	if m.Owner != "" {
		p := s.Players[m.Owner]
		p.Hook.ItemID = 0
		p.Hook.Phase = "return"
		p.Hook.Speed = 530
	}
	if m.Kind == "tnt" {
		emit(s, "", "explosion", m.ID)
		x, y := m.X, m.Y
		for j, o := range s.Minerals {
			if !o.Removed && math.Hypot(o.X-x, o.Y-y) <= 82+o.Radius {
				destroy(s, j)
			}
		}
	}
}
func collect(s *State, p *Player, m *Mineral) {
	value := m.Value
	if m.Kind == "bag" {
		v := mix(s.Seed + uint64(s.Round*10000+m.ID))
		if p.Buffs["clover"] || v%5 >= 2 {
			value = 100 + int(v%401)
		} else if v%5 == 0 {
			p.Dynamite++
			value = 0
		} else {
			p.Buffs["strength"] = true
			value = 0
		}
	}
	if (m.Kind == "rock" || m.Kind == "boulder") && p.Buffs["rock"] {
		value *= 3
	}
	if (m.Kind == "diamond" || m.Kind == "diamond-mole") && p.Buffs["diamond"] {
		value = value * 3 / 2
	}
	p.Money += value
	p.Earned += value
	p.RoundEarned += value
	m.Removed = true
	emit(s, p.PlayerID, "income", value)
}
func drop(s *State, p *Player) {
	p.Hook = Hook{Phase: "extend", Angle: swing(s, p, s.At), Length: idleHookLength, Speed: 420, IdleAt: p.Hook.IdleAt}
	emit(s, p.PlayerID, "drop", 0)
}

// Integrate at fixed 20ms logical steps only while processing an intent/event.
// Scheduler predicts the next discrete event; no wall-clock per-frame writes.
func tick(s *State) {
	s.At += stepMS
	if s.At >= s.Deadline {
		if s.Status == "play" {
			endRound(s)
		} else if s.Status == "waiting" {
			startRound(s)
		} else if s.Status == "shop" {
			startRound(s)
		}
		return
	}
	if s.Status != "play" {
		return
	}
	for i := range s.Minerals {
		m := &s.Minerals[i]
		if !m.Removed && m.Owner == "" && (m.Kind == "mole" || m.Kind == "diamond-mole") {
			m.X = math.Max(25, math.Min(935, m.BaseX+math.Sin(float64(s.At-s.RoundStart)/1000*0.9+float64(m.ID))*65))
		}
	}
	for _, id := range s.Order {
		p := s.Players[id]
		if p.Eliminated {
			continue
		}
		h := &p.Hook
		if h.Phase == "swing" {
			h.Angle = swing(s, p, s.At)
			if p.AI && s.At-h.IdleAt >= 800 && aiShouldDrop(s, p) {
				drop(s, p)
			}
			continue
		}
		if p.AI && h.Phase == "return" && h.ItemID > 0 && p.Dynamite > 0 && s.Minerals[h.ItemID-1].Value < 50 && h.Length > 100 {
			p.Dynamite--
			destroy(s, h.ItemID-1)
			emit(s, id, "dynamite", 0)
		}
		speed := h.Speed
		if h.Phase == "return" && h.ItemID > 0 && p.Buffs["strength"] {
			speed *= 1.5
		}
		if h.Phase == "extend" {
			// All extending hooks are resolved together below by exact contact time.
			continue
		} else {
			h.Length = math.Max(idleHookLength, h.Length-speed*0.02)
			if h.ItemID > 0 {
				m := &s.Minerals[h.ItemID-1]
				m.X, m.Y = hookPoint(s, p)
			}
			if h.Length == idleHookLength {
				if h.ItemID > 0 {
					collect(s, p, &s.Minerals[h.ItemID-1])
				}
				*h = Hook{Phase: "swing", Length: idleHookLength, Angle: swing(s, p, s.At), IdleAt: s.At}
				p.AITargetID, p.AIThinkAt = 0, 0
				emit(s, id, "ready", 0)
			}
		}
	}
	resolveExtensions(s)
}
func aiShouldDrop(s *State, p *Player) bool {
	seed := mix(s.Seed ^ uint64(s.Round)*0x9e3779b9 ^ uint64(p.Seat+1)*0x85ebca6b ^ uint64(p.Hook.IdleAt))
	if p.AITargetID == 0 {
		x, y := origin(s, p)
		type candidate struct {
			id           int
			angle, value float64
		}
		choices := []candidate{}
		for _, m := range s.Minerals {
			if m.Removed || m.Owner != "" || m.Kind == "tnt" {
				continue
			}
			dx, dy := m.X-x, m.Y-y
			angle := math.Atan2(dx, dy)
			if math.Abs(angle) > 1.10 {
				continue
			}
			distance := math.Hypot(dx, dy)
			value := float64(m.Value)
			if m.Kind == "bag" {
				value = 200
			}
			choices = append(choices, candidate{m.ID, angle, value / (distance/420 + distance/math.Max(30, m.Speed) + 0.5)})
		}
		sort.SliceStable(choices, func(i, j int) bool { return choices[i].value > choices[j].value })
		if len(choices) > 0 {
			index := 0
			if seed%5 >= 3 {
				index = 1 + int((seed>>8)%2)
			}
			index = min(index, len(choices)-1)
			errorAngle := (float64((seed>>16)%2001)/1000 - 1) * 0.14
			if seed%5 == 0 {
				errorAngle += math.Copysign(0.25, errorAngle)
			}
			p.AITargetID = choices[index].id
			p.AIAimAngle = math.Max(-1.10, math.Min(1.10, choices[index].angle+errorAngle))
		}
		if p.AIThinkAt == 0 {
			p.AIThinkAt = s.At + 180 + int64((seed>>32)%321)
		}
	}
	if s.At < p.AIThinkAt {
		return false
	}
	p.AIThinkAt = s.At + 120 + int64(seed%91)
	if p.AITargetID > 0 {
		target := s.Minerals[p.AITargetID-1]
		if target.Removed || target.Owner != "" {
			p.AITargetID = 0
			return false
		}
		if math.Abs(swing(s, p, s.At)-p.AIAimAngle) < 0.11 {
			return true
		}
	}
	return s.At-p.Hook.IdleAt >= 5000
}

func advance(s *State, at int64) {
	for s.Status != "end" && s.Status != "match" && s.At+stepMS <= at {
		tick(s)
	}
}
func nextWake(s *State) int64 {
	if s.Status == "match" || s.Status == "end" {
		return 0
	}
	if s.Status != "play" {
		return s.Deadline
	}
	n := clone(s)
	events := len(n.Events)
	for n.Status == "play" && n.At < n.Deadline {
		tick(n)
		if len(n.Events) > events {
			return n.At
		}
	}
	return n.At
}
func iso(ms int64) string {
	if ms == 0 {
		return ""
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339Nano)
}
func rulesValid(r Rules) bool {
	if r.RoundSeconds < 10 || r.RoundSeconds > 180 || r.ShopSeconds < 5 || r.ShopSeconds > 60 || len(r.Targets) != 8 || len(r.CooperativeTargets) != 8 {
		return false
	}
	for _, ts := range [][]int{r.Targets, r.CooperativeTargets} {
		prev := 0
		for _, v := range ts {
			if v <= prev || v > 1000000 {
				return false
			}
			prev = v
		}
	}
	return true
}
func valid(s *State) error {
	if s.RoomID == "" || s.OwnerID == "" || s.Seed == 0 || s.MaxPlayers < 1 || s.MaxPlayers > 8 || !rulesValid(s.Rules) || s.Mode != "cooperative" && s.Mode != "competitive" || s.Visibility != "public" && s.Visibility != "private" {
		return fmt.Errorf("invalid Gold Miner configuration")
	}
	if s.Status != "match" && s.Status != "waiting" && s.Status != "play" && s.Status != "shop" && s.Status != "end" {
		return fmt.Errorf("invalid Gold Miner phase")
	}
	if len(s.Order) > s.MaxPlayers || s.Round < 0 || s.Round > 8 || s.At < 0 {
		return fmt.Errorf("invalid Gold Miner state")
	}
	if s.Players == nil || len(s.Players) != len(s.Order) || s.At%stepMS != 0 || s.Status != "match" && (s.Participants < 1 || s.Participants > 8 || len(s.Order) == 0) || (s.Status == "play" || s.Status == "shop" || s.Status == "end") && s.Round == 0 || s.Status == "end" && s.Result == nil {
		return fmt.Errorf("invalid Gold Miner lifecycle")
	}
	seenIDs := map[string]bool{}
	seen := map[int]bool{}
	for _, id := range s.Order {
		p := s.Players[id]
		if p == nil || p.PlayerID != id || p.Seat < 0 || p.Seat >= s.MaxPlayers || seen[p.Seat] || seenIDs[id] || p.Money < 0 || p.Dynamite < 0 || p.Buffs == nil || p.NextBuffs == nil || (p.Hook.Phase != "swing" && p.Hook.Phase != "extend" && p.Hook.Phase != "return") || math.IsNaN(p.Hook.Length) || math.IsInf(p.Hook.Length, 0) || p.Hook.Length < 0 || p.Hook.Length > 700 || math.IsNaN(p.Hook.Angle) || math.IsInf(p.Hook.Angle, 0) || p.Hook.ItemID < 0 || p.Hook.ItemID > len(s.Minerals) {
			return fmt.Errorf("invalid Gold Miner roster")
		}
		seen[p.Seat] = true
		seenIDs[id] = true
	}
	for i, m := range s.Minerals {
		if m.ID != i+1 || m.Radius <= 0 || m.Value < 0 || math.IsNaN(m.X) || math.IsNaN(m.Y) || math.IsInf(m.X, 0) || math.IsInf(m.Y, 0) || m.Owner != "" && s.Players[m.Owner] == nil {
			return fmt.Errorf("invalid Gold Miner mineral")
		}
	}
	return nil
}

func nextCashReserve(s *State) int {
	if s.Round >= 8 {
		return 0
	}
	if s.Mode == "competitive" {
		return s.Rules.Targets[s.Round]
	}
	if s.Rules.CooperativeSharedWallet {
		next := *s
		next.Round++
		return target(&next)
	}
	return int(float64(s.Rules.CooperativeTargets[s.Round]) * (1 + 0.8*float64(s.Participants-1)) / float64(s.Participants))
}

func availableCash(s *State, p *Player) int {
	if s.Mode != "cooperative" || !s.Rules.CooperativeSharedWallet {
		return p.Money
	}
	total := 0
	for _, id := range s.Order {
		total += s.Players[id].Money
	}
	return total
}

// Contributions retain nonnegative net balances; their sum is the shared purse.
func spendCash(s *State, p *Player, price int) {
	if s.Mode != "cooperative" || !s.Rules.CooperativeSharedWallet {
		p.Money -= price
		return
	}
	total := availableCash(s, p)
	remaining := price
	for _, id := range s.Order {
		player := s.Players[id]
		share := int(int64(price) * int64(player.Money) / int64(total))
		player.Money -= share
		remaining -= share
	}
	for _, id := range s.Order {
		if remaining == 0 {
			break
		}
		player := s.Players[id]
		if player.Money > 0 {
			player.Money--
			remaining--
		}
	}
}
func aiShopBudget(s *State, p *Player) int {
	if s.Mode == "cooperative" && s.Rules.CooperativeSharedWallet {
		return availableCash(s, p) / max(1, s.Participants) / 4
	}
	return p.Money / 4
}

// First intersection of a swept hook tip and a mineral circle, within one tick.
func contactFraction(x, y, dx, dy, cx, cy, r float64) (float64, bool) {
	ox, oy := x-cx, y-cy
	c := ox*ox + oy*oy - r*r
	if c <= 0 {
		return 0, true
	}
	a := dx*dx + dy*dy
	if a == 0 {
		return 0, false
	}
	b := 2 * (ox*dx + oy*dy)
	disc := b*b - 4*a*c
	if disc < 0 {
		return 0, false
	}
	t := (-b - math.Sqrt(disc)) / (2 * a)
	return t, t >= 0 && t <= 1
}
func resolveExtensions(s *State) {
	type hit struct {
		id       string
		index    int
		fraction float64
		seat     int
	}
	hits := []hit{}
	for _, id := range s.Order {
		p := s.Players[id]
		h := &p.Hook
		if p.Eliminated || h.Phase != "extend" {
			continue
		}
		x, y := hookPoint(s, p)
		travel := h.Speed * 0.02
		dx, dy := math.Sin(h.Angle)*travel, math.Cos(h.Angle)*travel
		for i, m := range s.Minerals {
			if m.Removed || m.Owner != "" {
				continue
			}
			if t, ok := contactFraction(x, y, dx, dy, m.X, m.Y, m.Radius+5); ok {
				hits = append(hits, hit{id, i, t, p.Seat})
			}
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		a, b := hits[i], hits[j]
		if a.fraction != b.fraction {
			return a.fraction < b.fraction
		}
		if a.seat != b.seat {
			return a.seat < b.seat
		}
		return a.index < b.index
	})
	for _, v := range hits {
		p := s.Players[v.id]
		h := &p.Hook
		m := &s.Minerals[v.index]
		if h.Phase != "extend" || m.Removed || m.Owner != "" {
			continue
		}
		h.Length += h.Speed * 0.02 * v.fraction
		if m.Kind == "tnt" {
			destroy(s, v.index)
			h.Phase = "return"
			h.Speed = 530
		} else {
			m.Owner = v.id
			h.ItemID = m.ID
			h.Phase = "return"
			h.Speed = m.Speed
			m.X, m.Y = hookPoint(s, p)
			emit(s, v.id, "grab", m.ID)
		}
	}
	for _, id := range s.Order {
		p := s.Players[id]
		h := &p.Hook
		if p.Eliminated || h.Phase != "extend" {
			continue
		}
		h.Length += h.Speed * 0.02
		x, y := hookPoint(s, p)
		if x < 5 || x > 955 || y > 590 || h.Length > 650 {
			h.Phase = "return"
			h.Speed = 530
			emit(s, id, "miss", 0)
		}
	}
}

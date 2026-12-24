package tickettoride

import (
	"errors"
	"fmt"
	"sort"
)

func drawDeck(s *State) (int, bool) {
	if len(s.Deck) == 0 && len(s.Discard) > 0 {
		s.Deck = append([]int{}, s.Discard...)
		s.Discard = []int{}
		shuffle(s, s.Deck)
	}
	if len(s.Deck) == 0 {
		return 0, false
	}
	c := s.Deck[0]
	s.Deck = s.Deck[1:]
	return c, true
}
func refill(s *State) {
	for len(s.Market) < 5 {
		c, ok := drawDeck(s)
		if !ok {
			break
		}
		s.Market = append(s.Market, c)
	}
	// If fewer than three ordinary cards remain outside hands, a legal five-card
	// market cannot exist. Leave it playable rather than looping forever.
	for {
		wild, ordinary := 0, 0
		for _, c := range s.Market {
			if c == 8 {
				wild++
			} else {
				ordinary++
			}
		}
		if wild < 3 {
			return
		}
		for _, a := range [][]int{s.Deck, s.Discard} {
			for _, c := range a {
				if c != 8 {
					ordinary++
				}
			}
		}
		if ordinary < 3 {
			return
		}
		s.Discard = append(s.Discard, s.Market...)
		s.Market = []int{}
		for len(s.Market) < 5 {
			c, ok := drawDeck(s)
			if !ok {
				break
			}
			s.Market = append(s.Market, c)
		}
	}
}
func startGame(s *State) {
	s.GameStartTime = s.GameStartTime.UTC()
	s.CurrentPlayer = s.PlayerOrder[0]
	s.TurnNumber = 1
	s.Status = StatusInitial
	s.InitialOffers = map[string][]string{}
	for _, id := range s.PlayerOrder {
		p := s.Roster[id]
		for n := 0; n < 4; n++ {
			c, _ := drawDeck(s)
			p.Hand[c]++
		}
		s.InitialOffers[id] = append([]string{}, s.TicketDeck[:3]...)
		s.TicketDeck = s.TicketDeck[3:]
	}
	s.PendingTickets = s.InitialOffers[s.CurrentPlayer]
	delete(s.InitialOffers, s.CurrentPlayer)
	refill(s)
}
func logAction(s *State, id, kind, route, message string) {
	s.Log = append(s.Log, Action{ID: len(s.Log) + 1, TurnNumber: s.TurnNumber, PlayerID: id, Kind: kind, RouteID: route, Message: message})
}
func routeAvailable(s *State, id string, r Route) bool {
	if s.Claims[r.ID] != "" || s.Roster[id].Trains < r.Len {
		return false
	}
	if r.Pair != "" {
		for _, other := range catalog.Routes {
			owner := s.Claims[other.ID]
			if other.ID != r.ID && other.Pair == r.Pair && owner != "" && (len(s.PlayerOrder) < 4 || owner == id) {
				return false
			}
		}
	}
	return true
}
func payment(p *Player, r Route) (int, int, bool) {
	best := -1
	if r.Color != "gray" {
		best = colorIndex(r.Color)
	} else {
		for i := 0; i < 8; i++ {
			if best < 0 || p.Hand[i] > p.Hand[best] {
				best = i
			}
		}
	}
	w := max(0, r.Len-p.Hand[best])
	return best, w, w <= p.Hand[8]
}
func legalRoutes(s *State, id string) []string {
	out := []string{}
	if s.Roster[id] == nil {
		return out
	}
	for _, r := range catalog.Routes {
		_, _, ok := payment(s.Roster[id], r)
		if ok && routeAvailable(s, id, r) {
			out = append(out, r.ID)
		}
	}
	return out
}
func canDraw(s *State, second bool) bool {
	if len(s.Deck)+len(s.Discard) > 0 {
		return true
	}
	for _, c := range s.Market {
		if !second || c != 8 {
			return true
		}
	}
	return false
}
func canPass(s *State, id string) bool {
	return s.Status == StatusTurn && s.CurrentPlayer == id && !canDraw(s, false) && len(s.TicketDeck) == 0 && len(legalRoutes(s, id)) == 0
}
func finishTurn(s *State) {
	actor := s.CurrentPlayer
	s.Draws = 0
	if s.FinalRemaining > 0 {
		s.FinalRemaining--
		if s.FinalRemaining == 0 {
			finish(s, "最后一轮结束")
			return
		}
	} else if s.Roster[actor].Trains <= 2 {
		s.FinalRemaining = len(s.PlayerOrder)
		s.FinalPlayer = actor
		logAction(s, actor, "final_round", "", "每位玩家（含触发者）再行动一次")
	}
	if s.Passes >= len(s.PlayerOrder) {
		finish(s, "所有玩家均无可用行动")
		return
	}
	index := 0
	for i, id := range s.PlayerOrder {
		if id == actor {
			index = i
			break
		}
	}
	s.CurrentPlayer = s.PlayerOrder[(index+1)%len(s.PlayerOrder)]
	s.TurnNumber++
	s.Status = StatusTurn
}
func applyAction(s *State, id, kind string, p actionPayload) error {
	if s.Roster[id] == nil || id != s.CurrentPlayer || p.TurnNumber == nil || *p.TurnNumber != s.TurnNumber || p.PhaseVersion == nil || *p.PhaseVersion != s.PhaseVersion {
		return errors.New("操作已过期或尚未轮到你")
	}
	switch kind {
	case "game_draw_train":
		if s.Status != StatusTurn && s.Status != StatusDraw || p.Index == nil {
			return errors.New("当前不能抽火车牌")
		}
		index := *p.Index
		c := 0
		ok := false
		if index == -1 {
			c, ok = drawDeck(s)
		} else if index >= 0 && index < len(s.Market) {
			c = s.Market[index]
			if p.Color != Colors[c] {
				return errors.New("市场已变化，请重新选牌")
			}
			if c == 8 && s.Draws > 0 {
				return errors.New("第二张不能拿明牌机车")
			}
			s.Market = append(s.Market[:index], s.Market[index+1:]...)
			ok = true
		}
		if !ok {
			return errors.New("牌堆已空或所选牌不可用")
		}
		s.Roster[id].Hand[c]++
		s.Draws++
		if index >= 0 && c == 8 {
			s.Draws = 2
		}
		refill(s)
		s.Passes = 0
		message := "暗抽一张火车牌"
		if index >= 0 {
			message = "拿取一张" + Colors[c] + "火车牌"
		}
		logAction(s, id, kind, "", message)
		if s.Draws >= 2 || !canDraw(s, true) {
			finishTurn(s)
		} else {
			s.Status = StatusDraw
		}
	case "game_claim_route":
		r, ok := routes[p.RouteID]
		if s.Status != StatusTurn || !ok || !routeAvailable(s, id, r) || p.Wild == nil {
			return errors.New("当前不能修建这段铁路")
		}
		c := colorIndex(p.Color)
		wild := *p.Wild
		v := s.Roster[id]
		if c < 0 || c >= 8 || r.Color != "gray" && r.Color != p.Color || wild < 0 || wild > r.Len || v.Hand[c] < r.Len-wild || v.Hand[8] < wild {
			return errors.New("需要同色套组与足够机车支付整段长度")
		}
		v.Hand[c] -= r.Len - wild
		v.Hand[8] -= wild
		for n := 0; n < r.Len-wild; n++ {
			s.Discard = append(s.Discard, c)
		}
		for n := 0; n < wild; n++ {
			s.Discard = append(s.Discard, 8)
		}
		s.Claims[r.ID] = id
		v.Trains -= r.Len
		v.Score += routePoints[r.Len]
		s.Passes = 0
		logAction(s, id, kind, r.ID, fmt.Sprintf("连接 %s — %s，+%d 线路分", cities[r.A].Name, cities[r.B].Name, routePoints[r.Len]))
		finishTurn(s)
	case "game_draw_tickets":
		if s.Status != StatusTurn || len(s.TicketDeck) == 0 {
			return errors.New("当前不能领取目的地票")
		}
		n := min(3, len(s.TicketDeck))
		s.PendingTickets = append([]string{}, s.TicketDeck[:n]...)
		s.TicketDeck = s.TicketDeck[n:]
		s.Status = StatusTickets
		logAction(s, id, kind, "", "领取目的地票，等待保留")
	case "game_keep_tickets":
		if s.Status != StatusInitial && s.Status != StatusTickets {
			return errors.New("当前没有待选目的地票")
		}
		minimum := 1
		if s.Status == StatusInitial {
			minimum = 2
		}
		selected := map[string]bool{}
		offer := map[string]bool{}
		for _, tid := range s.PendingTickets {
			offer[tid] = true
		}
		for _, tid := range p.TicketIDs {
			if selected[tid] || !offer[tid] {
				return errors.New("只能保留本次提供的票，且不可重复")
			}
			selected[tid] = true
		}
		if len(selected) < minimum {
			return fmt.Errorf("至少保留 %d 张目的地票", minimum)
		}
		for _, tid := range s.PendingTickets {
			if selected[tid] {
				s.Roster[id].Tickets = append(s.Roster[id].Tickets, tid)
			} else {
				s.TicketDeck = append(s.TicketDeck, tid)
			}
		}
		s.PendingTickets = []string{}
		s.Passes = 0
		logAction(s, id, kind, "", fmt.Sprintf("保留 %d 张目的地票（内容保密）", len(selected)))
		if s.Status == StatusInitial {
			s.SetupIndex++
			if s.SetupIndex < len(s.PlayerOrder) {
				s.CurrentPlayer = s.PlayerOrder[s.SetupIndex]
				s.PendingTickets = s.InitialOffers[s.CurrentPlayer]
				delete(s.InitialOffers, s.CurrentPlayer)
			} else {
				s.CurrentPlayer = s.PlayerOrder[0]
				s.Status = StatusTurn
			}
		} else {
			finishTurn(s)
		}
	case "game_pass":
		if !canPass(s, id) {
			return errors.New("还有可用行动，不能跳过")
		}
		s.Passes++
		logAction(s, id, kind, "", "无可用行动，跳过本回合")
		finishTurn(s)
	default:
		return errors.New("unsupported Ticket to Ride command")
	}
	return nil
}
func connected(s *State, id, a, b string) bool {
	seen := map[string]bool{a: true}
	queue := []string{a}
	for len(queue) > 0 {
		at := queue[0]
		queue = queue[1:]
		if at == b {
			return true
		}
		for rid, owner := range s.Claims {
			if owner != id {
				continue
			}
			r := routes[rid]
			next := ""
			if r.A == at {
				next = r.B
			} else if r.B == at {
				next = r.A
			}
			if next != "" && !seen[next] {
				seen[next] = true
				queue = append(queue, next)
			}
		}
	}
	return false
}
func longest(s *State, id string) int {
	own := []Route{}
	for _, r := range catalog.Routes {
		if s.Claims[r.ID] == id {
			own = append(own, r)
		}
	}
	graph := map[string][]int{}
	for i, r := range own {
		graph[r.A] = append(graph[r.A], i)
		graph[r.B] = append(graph[r.B], i)
	}
	best := 0
	type key struct {
		city string
		used uint64
	}
	memo := map[key]bool{}
	var visit func(string, uint64, int)
	visit = func(city string, used uint64, total int) {
		k := key{city, used}
		if memo[k] {
			return
		}
		memo[k] = true
		best = max(best, total)
		for _, i := range graph[city] {
			bit := uint64(1) << i
			if used&bit != 0 {
				continue
			}
			r := own[i]
			next := r.A
			if next == city {
				next = r.B
			}
			visit(next, used|bit, total+r.Len)
		}
	}
	for city := range graph {
		visit(city, 0, 0)
	}
	return best
}
func finish(s *State, reason string) {
	out := &Result{WinnerIDs: []string{}, Scores: map[string]int{}, Ranks: map[string]int{}, Breakdown: map[string]Score{}, Tickets: map[string][]TicketResult{}, Reason: reason}
	maxLength := 0
	for _, id := range s.PlayerOrder {
		v := s.Roster[id]
		b := Score{Routes: v.Score, Longest: longest(s, id)}
		maxLength = max(maxLength, b.Longest)
		out.Tickets[id] = []TicketResult{}
		for _, tid := range v.Tickets {
			t := tickets[tid]
			done := connected(s, id, t.A, t.B)
			out.Tickets[id] = append(out.Tickets[id], TicketResult{Ticket: t, Complete: done})
			if done {
				b.Completed += t.Points
				b.CompletedCount++
			} else {
				b.Failed += t.Points
			}
		}
		out.Breakdown[id] = b
	}
	for _, id := range s.PlayerOrder {
		b := out.Breakdown[id]
		if maxLength > 0 && b.Longest == maxLength {
			b.Bonus = 10
		}
		b.Total = b.Routes + b.Completed - b.Failed + b.Bonus
		out.Breakdown[id] = b
		out.Scores[id] = b.Total
	}
	ids := append([]string{}, s.PlayerOrder...)
	compare := func(a, b string) int {
		x, y := out.Breakdown[a], out.Breakdown[b]
		if x.Total != y.Total {
			return x.Total - y.Total
		}
		if x.CompletedCount != y.CompletedCount {
			return x.CompletedCount - y.CompletedCount
		}
		return x.Bonus - y.Bonus
	}
	sort.SliceStable(ids, func(i, j int) bool { return compare(ids[i], ids[j]) > 0 })
	rank := 1
	for i, id := range ids {
		if i > 0 && compare(ids[i-1], id) != 0 {
			rank = i + 1
		}
		out.Ranks[id] = rank
		if rank == 1 {
			out.WinnerIDs = append(out.WinnerIDs, id)
		}
	}
	s.Result = out
	s.Status = StatusEnd
	s.Draws = 0
}

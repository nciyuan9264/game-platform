package sevenwonders

import (
	"context"
	"errors"
	"slices"
)

func random(s *State) uint64 {
	s.RandomCounter++
	z := s.RandomSeed + s.RandomCounter*0x9e3779b97f4a7c15
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}
func shuffle(s *State, a []string) {
	for i := len(a) - 1; i > 0; i-- {
		bound := uint64(i + 1)
		limit := ^uint64(0) - (^uint64(0) % bound)
		r := random(s)
		for r >= limit {
			r = random(s)
		}
		j := int(r % bound)
		a[i], a[j] = a[j], a[i]
	}
}
func other(s *State, id string) string {
	for _, p := range s.PlayerOrder {
		if p != id {
			return p
		}
	}
	return ""
}
func setup(s *State) {
	s.FirstPlayer = s.PlayerOrder[int(random(s)%2)]
	s.CurrentPlayer = s.FirstPlayer
	for age := 1; age <= 3; age++ {
		deck := []string{}
		guild := []string{}
		for _, id := range cardOrder {
			c := cards[id]
			if c.Age != age {
				continue
			}
			if c.Kind == "purple" {
				guild = append(guild, id)
			} else {
				deck = append(deck, id)
			}
		}
		shuffle(s, deck)
		deck = deck[:len(deck)-3]
		if age == 3 {
			shuffle(s, guild)
			deck = append(deck, guild[:3]...)
			shuffle(s, deck)
		}
		s.AgeDecks[age-1] = deck
	}
	s.DraftDeck = slices.Clone(wonderOrder)
	shuffle(s, s.DraftDeck)
	s.DraftPool = slices.Clone(s.DraftDeck[:4])
	s.DraftDeck = s.DraftDeck[4:8]
	t := slices.Clone(tokenOrder)
	shuffle(s, t)
	s.ProgressTokens = slices.Clone(t[:5])
	s.HiddenTokens = slices.Clone(t[5:])
	s.Penalties = []int{}
	s.Discard = []string{}
}
func dealAge(s *State, age int) {
	s.Age = age
	s.Board = []Slot{}
	rows := []int{2, 3, 4, 5, 6}
	if age == 2 {
		rows = []int{6, 5, 4, 3, 2}
	}
	if age == 3 {
		rows = []int{2, 3, 4, 2, 4, 3, 2}
	}
	for row, n := range rows {
		for col := 0; col < n; col++ {
			i := len(s.Board)
			s.Board = append(s.Board, Slot{Index: i, Row: row, X: 6 - n + 2*col, CardID: s.AgeDecks[age-1][i], FaceUp: row%2 == 0, Covers: []int{}})
		}
	}
	if age == 3 {
		for i := range s.Board {
			if s.Board[i].Row == 3 {
				s.Board[i].X = 3 + 4*(i-9)
			}
		}
	}
	// Adjacent rows overlap whenever their card intervals intersect. Row 3 in
	// Age III is the two central cards, retaining the official hourglass gap.
	for i := range s.Board {
		for j := range s.Board {
			if s.Board[j].Row == s.Board[i].Row+1 && abs(s.Board[j].X-s.Board[i].X) < 2 {
				s.Board[i].Covers = append(s.Board[i].Covers, j)
			}
		}
	}
	reveal(s)
	s.Status = StatusPlaying
}
func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
func accessible(s *State, slot Slot) bool {
	if slot.Removed {
		return false
	}
	for _, j := range slot.Covers {
		if !s.Board[j].Removed {
			return false
		}
	}
	return true
}
func reveal(s *State) {
	for i := range s.Board {
		if accessible(s, s.Board[i]) {
			s.Board[i].FaceUp = true
		}
	}
}
func removedCount(s *State) int {
	n := 0
	for _, slot := range s.Board {
		if slot.Removed {
			n++
		}
	}
	return n
}
func builtCount(s *State) int {
	n := 0
	for _, p := range s.Roster {
		n += len(p.Board.Built)
	}
	return n
}
func countKind(b Board, kind string) int {
	if kind == "wonder" {
		return len(b.Built)
	}
	n := 0
	for _, id := range b.Cards {
		c := cards[id]
		if c.Kind == kind || kind == "raw" && (c.Kind == "brown" || c.Kind == "grey") {
			n++
		}
	}
	return n
}
func production(b Board, trade bool) (Resources, [][]int, []int) {
	r := Resources{}
	flex := [][]int{}
	discount := []int{}
	for _, id := range b.Cards {
		c := cards[id]
		if !trade || c.Kind == "brown" || c.Kind == "grey" {
			for i, n := range c.Production {
				r[i] += n
			}
		}
		if !trade && len(c.Flex) > 0 {
			flex = append(flex, c.Flex)
		}
		discount = append(discount, c.Discount...)
	}
	if !trade {
		for _, id := range b.Built {
			w := wonders[id]
			if len(w.Flex) > 0 {
				flex = append(flex, w.Flex)
			}
		}
	}
	return r, flex, discount
}
func quote(s *State, id string, cost Resources, fixed int, link, kind string) Quote {
	b := s.Roster[id].Board
	o := s.Roster[other(s, id)].Board
	if link != "" {
		for _, c := range b.Cards {
			if cards[c].Chain == link {
				return Quote{Chain: true}
			}
		}
	}
	own, flex, discount := production(b, false)
	enemy, _, _ := production(o, true)
	missing := Resources{}
	price := Resources{}
	for i, n := range cost {
		missing[i] = max(0, n-own[i])
		price[i] = 2 + enemy[i]
		if slices.Contains(discount, i) {
			price[i] = 1
		}
	}
	rebate := 0
	if kind == "wonder" && slices.Contains(b.Tokens, "architecture") || kind == "blue" && slices.Contains(b.Tokens, "masonry") {
		rebate = 2
	}
	best := Quote{Total: 1 << 30}
	var search func(int, Resources)
	search = func(k int, left Resources) {
		if k < len(flex) {
			search(k+1, left)
			for _, r := range flex[k] {
				if left[r] > 0 {
					next := left
					next[r]--
					search(k+1, next)
				}
			}
			return
		}
		for i := 0; i < rebate; i++ {
			r := -1
			for j, n := range left {
				if n > 0 && (r < 0 || price[j] > price[r]) {
					r = j
				}
			}
			if r >= 0 {
				left[r]--
			}
		}
		trade := 0
		for j, n := range left {
			trade += n * price[j]
		}
		q := Quote{Total: fixed + trade, Fixed: fixed, Trade: trade, Missing: left, Prices: price}
		if q.Total < best.Total {
			best = q
		}
	}
	search(0, missing)
	return best
}
func legalMoves(s *State, id string) []MoveOption {
	out := []MoveOption{}
	if s.Status != StatusPlaying || s.CurrentPlayer != id || s.Roster[id] == nil {
		return out
	}
	b := s.Roster[id].Board
	for _, slot := range s.Board {
		if !accessible(s, slot) {
			continue
		}
		c := cards[slot.CardID]
		q := quote(s, id, c.Cost, c.Coins, c.Link, c.Kind)
		out = append(out, MoveOption{Decision: Decision{TurnNumber: s.TurnNumber, CardID: c.ID, Mode: "build"}, Quote: q, Affordable: q.Total <= b.Coins})
		out = append(out, MoveOption{Decision: Decision{TurnNumber: s.TurnNumber, CardID: c.ID, Mode: "discard"}, Affordable: true, Gain: 2 + countKind(b, "yellow")})
		if builtCount(s) < 7 {
			for _, w := range b.Wonders {
				if slices.Contains(b.Built, w) {
					continue
				}
				q := quote(s, id, wonders[w].Cost, 0, "", "wonder")
				out = append(out, MoveOption{Decision: Decision{TurnNumber: s.TurnNumber, CardID: c.ID, WonderID: w, Mode: "wonder"}, Quote: q, Affordable: q.Total <= b.Coins})
			}
		}
	}
	return out
}
func pay(s *State, id string, q Quote) {
	b := &s.Roster[id].Board
	b.Coins -= q.Total
	opponent := &s.Roster[other(s, id)].Board
	if slices.Contains(opponent.Tokens, "economy") {
		opponent.Coins += q.Trade
	}
}
func guildValue(s *State, id, kind string) int {
	a := s.Roster[id].Board
	b := s.Roster[other(s, id)].Board
	if kind == "coins" {
		return max(a.Coins, b.Coins) / 3
	}
	if kind == "wonder" {
		return 2 * max(len(a.Built), len(b.Built))
	}
	return max(countKind(a, kind), countKind(b, kind))
}
func build(s *State, id, cardID string, q Quote) {
	b := &s.Roster[id].Board
	c := cards[cardID]
	pay(s, id, q)
	b.Cards = append(b.Cards, cardID)
	b.Coins += c.Gain + c.GainRate*countKind(*b, c.GainKind)
	if c.Guild != "" && c.Guild != "coins" && c.Guild != "wonder" {
		b.Coins += guildValue(s, id, c.Guild)
	}
	if q.Chain && slices.Contains(b.Tokens, "urbanism") {
		b.Coins += 4
	}
	shields := c.Shields
	if c.Kind == "red" && slices.Contains(b.Tokens, "strategy") {
		shields++
	}
	advanceMilitary(s, id, shields)
	if s.Status == StatusEnd {
		return
	}
	if c.Science != "" {
		symbols := science(*b)
		if len(unique(symbols)) >= 6 {
			finish(s, "science", id)
			return
		}
		n := 0
		for _, sym := range symbols {
			if sym == c.Science {
				n++
			}
		}
		if n == 2 && len(s.ProgressTokens) > 0 {
			s.Status = StatusProgress
			s.PendingKind = "board"
			s.Pending = slices.Clone(s.ProgressTokens)
		}
	}
}
func science(b Board) []string {
	out := []string{}
	for _, id := range b.Cards {
		if c := cards[id]; c.Science != "" {
			out = append(out, c.Science)
		}
	}
	if slices.Contains(b.Tokens, "law") {
		out = append(out, "law")
	}
	return out
}
func unique(a []string) []string {
	out := []string{}
	for _, s := range a {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}
func advanceMilitary(s *State, id string, n int) {
	if n <= 0 {
		return
	}
	sign := 1
	if id != s.PlayerOrder[0] {
		sign = -1
	}
	s.Military = max(-9, min(9, s.Military+sign*n))
	towards := s.Military * sign
	for _, zone := range []int{3, 6} {
		key := zone * sign
		if towards >= zone && !slices.Contains(s.Penalties, key) {
			s.Penalties = append(s.Penalties, key)
			loss := 2
			if zone == 6 {
				loss = 5
			}
			b := &s.Roster[other(s, id)].Board
			b.Coins = max(0, b.Coins-loss)
		}
	}
	if towards >= 9 {
		finish(s, "military", id)
	}
}
func finishTurn(s *State, again bool) {
	if s.Status == StatusEnd {
		return
	}
	id := s.CurrentPlayer
	s.LastPlayer = id
	s.PendingAgain = false
	s.Pending = []string{}
	s.PendingKind = ""
	if removedCount(s) == 20 {
		if s.Age == 3 {
			finish(s, "civil", "")
			return
		}
		s.StarterChooser = id
		if s.Military > 0 {
			s.StarterChooser = s.PlayerOrder[1]
		} else if s.Military < 0 {
			s.StarterChooser = s.PlayerOrder[0]
		}
		s.CurrentPlayer = s.StarterChooser
		s.Status = StatusStarter
		return
	}
	s.Status = StatusPlaying
	if !again {
		s.CurrentPlayer = other(s, id)
	}
	reveal(s)
}
func act(s *State, id, kind string, v Decision) error {
	if s.Roster[id] == nil || s.CurrentPlayer != id || v.TurnNumber != s.TurnNumber {
		return errors.New("decision is stale or not your turn")
	}
	a := Action{ID: len(s.Log) + 1, Age: s.Age, PlayerID: id, Kind: kind, CardID: v.CardID, WonderID: v.WonderID, TokenID: v.TokenID}
	switch kind {
	case CommandDraft:
		if s.Status != StatusDraft || !slices.Contains(s.DraftPool, v.WonderID) {
			return errors.New("choose a wonder from the current draft")
		}
		b := &s.Roster[id].Board
		b.Wonders = append(b.Wonders, v.WonderID)
		s.DraftPool = remove(s.DraftPool, v.WonderID)
		s.DraftStep++
		if s.DraftStep == 4 {
			s.DraftPool = slices.Clone(s.DraftDeck)
			s.DraftDeck = []string{}
		}
		if s.DraftStep == 8 {
			s.CurrentPlayer = s.FirstPlayer
			dealAge(s, 1)
		} else {
			order := []string{s.FirstPlayer, other(s, s.FirstPlayer), other(s, s.FirstPlayer), s.FirstPlayer, other(s, s.FirstPlayer), s.FirstPlayer, s.FirstPlayer, other(s, s.FirstPlayer)}
			s.CurrentPlayer = order[s.DraftStep]
		}
	case CommandPlay:
		if s.Status != StatusPlaying {
			return errors.New("complete the current decision first")
		}
		var chosen *MoveOption
		for _, m := range legalMoves(s, id) {
			if m.CardID == v.CardID && m.Mode == v.Mode && (m.Mode != "wonder" || m.WonderID == v.WonderID) {
				m := m
				chosen = &m
				break
			}
		}
		if chosen == nil || !chosen.Affordable {
			return errors.New("building is covered, unaffordable, or wonder is unavailable")
		}
		for i := range s.Board {
			if s.Board[i].CardID == v.CardID {
				s.Board[i].Removed = true
			}
		}
		a.Kind = v.Mode
		a.Paid = chosen.Quote.Total
		a.Gain = chosen.Gain
		if v.Mode == "discard" {
			s.Roster[id].Board.Coins += chosen.Gain
			s.Discard = append(s.Discard, v.CardID)
			finishTurn(s, false)
		}
		if v.Mode == "build" {
			build(s, id, v.CardID, chosen.Quote)
			if s.Status != StatusEnd && s.Status != StatusProgress {
				finishTurn(s, false)
			}
		}
		if v.Mode == "wonder" {
			w := wonders[v.WonderID]
			pay(s, id, chosen.Quote)
			b := &s.Roster[id].Board
			b.Built = append(b.Built, w.ID)
			b.Coins += w.Gain
			o := &s.Roster[other(s, id)].Board
			o.Coins = max(0, o.Coins-w.Loss)
			s.PendingAgain = w.Again || slices.Contains(b.Tokens, "theology")
			advanceMilitary(s, id, w.Shields)
			if s.Status != StatusEnd {
				switch w.Special {
				case "library":
					t := slices.Clone(s.HiddenTokens)
					shuffle(s, t)
					s.Pending = slices.Clone(t[:min(3, len(t))])
					s.PendingKind = "library"
					if len(s.Pending) > 0 {
						s.Status = StatusProgress
					}
				case "discard":
					s.Pending = slices.Clone(s.Discard)
					s.PendingKind = "discard"
					if len(s.Pending) > 0 {
						s.Status = StatusResolve
					}
				case "destroy_brown", "destroy_grey":
					s.Pending = []string{}
					target := "brown"
					if w.Special == "destroy_grey" {
						target = "grey"
					}
					for _, c := range o.Cards {
						if cards[c].Kind == target {
							s.Pending = append(s.Pending, c)
						}
					}
					s.PendingKind = w.Special
					if len(s.Pending) > 0 {
						s.Status = StatusResolve
					}
				}
				if s.Status != StatusProgress && s.Status != StatusResolve {
					finishTurn(s, s.PendingAgain)
				}
			}
		}
	case CommandProgress:
		if s.Status != StatusProgress || !slices.Contains(s.Pending, v.TokenID) {
			return errors.New("choose an available progress token")
		}
		b := &s.Roster[id].Board
		b.Tokens = append(b.Tokens, v.TokenID)
		b.Coins += tokens[v.TokenID].Gain
		if s.PendingKind == "library" {
			s.HiddenTokens = remove(s.HiddenTokens, v.TokenID)
		} else {
			s.ProgressTokens = remove(s.ProgressTokens, v.TokenID)
		}
		if len(unique(science(*b))) >= 6 {
			finish(s, "science", id)
		} else {
			finishTurn(s, s.PendingAgain)
		}
	case CommandResolve:
		if s.Status != StatusResolve || !slices.Contains(s.Pending, v.CardID) {
			return errors.New("choose a valid wonder effect target")
		}
		again := s.PendingAgain
		if s.PendingKind == "discard" {
			s.Discard = remove(s.Discard, v.CardID)
			s.Pending = []string{}
			s.PendingKind = ""
			s.Status = StatusPlaying
			build(s, id, v.CardID, Quote{})
			s.PendingAgain = again
			if s.Status != StatusEnd && s.Status != StatusProgress {
				finishTurn(s, again)
			}
		} else {
			o := &s.Roster[other(s, id)].Board
			o.Cards = remove(o.Cards, v.CardID)
			s.Discard = append(s.Discard, v.CardID)
			finishTurn(s, again)
		}
	case CommandChooseStarter:
		if s.Status != StatusStarter || !slices.Contains(s.PlayerOrder, v.PlayerID) {
			return errors.New("choose the next age's first player")
		}
		s.CurrentPlayer = v.PlayerID
		s.StarterChooser = ""
		dealAge(s, s.Age+1)
	default:
		return errors.New("unsupported decision")
	}
	s.TurnNumber++
	s.Log = append(s.Log, a)
	refreshBoards(s)
	reveal(s)
	return nil
}
func remove(a []string, s string) []string {
	out := []string{}
	for _, v := range a {
		if v != s {
			out = append(out, v)
		}
	}
	return out
}
func breakdown(s *State, id string) Breakdown {
	b := s.Roster[id].Board
	out := Breakdown{}
	for _, c := range b.Cards {
		card := cards[c]
		out.Buildings += card.Points
		if card.Kind == "blue" {
			out.Blue += card.Points
		}
		if card.Guild != "" {
			out.Guilds += guildValue(s, id, card.Guild)
		}
	}
	for _, w := range b.Built {
		out.Wonders += wonders[w].Points
	}
	for _, t := range b.Tokens {
		out.Progress += tokens[t].Points
	}
	if slices.Contains(b.Tokens, "mathematics") {
		out.Progress += 3 * len(b.Tokens)
	}
	military := s.Military
	if id != s.PlayerOrder[0] {
		military = -military
	}
	if military >= 6 {
		out.Military = 10
	} else if military >= 3 {
		out.Military = 5
	} else if military > 0 {
		out.Military = 2
	}
	out.Coins = b.Coins / 3
	out.Total = out.Buildings + out.Wonders + out.Guilds + out.Progress + out.Military + out.Coins
	return out
}
func refreshBoards(s *State) {
	if len(s.PlayerOrder) != 2 {
		return
	}
	for _, id := range s.PlayerOrder {
		b := &s.Roster[id].Board
		b.Production, _, _ = production(*b, false)
		b.Science = science(*b)
		b.Breakdown = breakdown(s, id)
		b.Score = b.Breakdown.Total
	}
}
func finish(s *State, reason, winner string) {
	refreshBoards(s)
	r := &Result{Reason: reason, Age: s.Age, WinnerIDs: []string{}, Scores: map[string]int{}, Ranks: map[string]int{}}
	for _, id := range s.PlayerOrder {
		r.Scores[id] = s.Roster[id].Board.Score
		r.Ranks[id] = 2
	}
	if winner != "" {
		r.WinnerIDs = []string{winner}
	} else {
		a, b := s.PlayerOrder[0], s.PlayerOrder[1]
		sa, sb := r.Scores[a], r.Scores[b]
		if sa == sb {
			sa = s.Roster[a].Board.Breakdown.Blue
			sb = s.Roster[b].Board.Breakdown.Blue
		}
		if sa >= sb {
			r.WinnerIDs = append(r.WinnerIDs, a)
		}
		if sb >= sa {
			r.WinnerIDs = append(r.WinnerIDs, b)
		}
	}
	for _, id := range r.WinnerIDs {
		r.Ranks[id] = 1
	}
	s.Result = r
	s.Status = StatusEnd
	s.TurnDeadline = s.TurnDeadline.Add(0)
	s.CurrentPlayer = ""
}
func boardView(s *State) []Slot {
	out := append([]Slot{}, s.Board...)
	for i := range out {
		if !out[i].FaceUp {
			out[i].CardID = ""
		}
	}
	return out
}
func pendingOptions(s *State, id string) []string {
	if id != s.CurrentPlayer {
		return []string{}
	}
	return slices.Clone(s.Pending)
}
func chooseMove(ctx context.Context, s *State, id string) (Decision, string, error) {
	if ctx.Err() != nil {
		return Decision{}, "", ctx.Err()
	}
	base := Decision{TurnNumber: s.TurnNumber}
	if id != s.CurrentPlayer {
		return base, "", errors.New("not current player")
	}
	switch s.Status {
	case StatusDraft:
		if len(s.DraftPool) > 0 {
			base.WonderID = s.DraftPool[0]
			return base, CommandDraft, nil
		}
	case StatusStarter:
		base.PlayerID = id
		return base, CommandChooseStarter, nil
	case StatusProgress:
		if len(s.Pending) > 0 {
			best := s.Pending[0]
			for _, t := range s.Pending {
				if tokens[t].Points+tokens[t].Gain > tokens[best].Points+tokens[best].Gain {
					best = t
				}
			}
			base.TokenID = best
			return base, CommandProgress, nil
		}
	case StatusResolve:
		if len(s.Pending) > 0 {
			base.CardID = s.Pending[0]
			return base, CommandResolve, nil
		}
	case StatusPlaying:
		options := legalMoves(s, id)
		best := -1
		bestScore := -1e9
		for i, m := range options {
			if !m.Affordable {
				continue
			}
			c := cards[m.CardID]
			score := float64(m.Gain)*.8 - float64(m.Quote.Total)*.6
			if m.Mode == "build" {
				score += float64(c.Points)*1.5 + float64(c.Shields)*2 + float64(c.Gain)*.8
				for _, n := range c.Production {
					score += float64(n) * 3
				}
				if c.Science != "" {
					symbols := science(s.Roster[id].Board)
					score += 4
					if !slices.Contains(symbols, c.Science) {
						score += float64(len(unique(symbols)))
					}
					if len(unique(symbols)) == 5 && !slices.Contains(symbols, c.Science) {
						score += 1000
					}
				}
				sign := 1
				if id != s.PlayerOrder[0] {
					sign = -1
				}
				if s.Military*sign+c.Shields >= 9 {
					score += 1000
				}
				if c.Guild != "" {
					score += float64(guildValue(s, id, c.Guild)) * 1.5
				}
			}
			if m.Mode == "wonder" {
				w := wonders[m.WonderID]
				score += float64(w.Points)*1.4 + float64(w.Gain)*.8 + float64(w.Shields)*2
				if w.Again {
					score += 4
				}
			}
			if best < 0 || score > bestScore {
				best = i
				bestScore = score
			}
		}
		if best >= 0 {
			return options[best].Decision, CommandPlay, nil
		}
	}
	return base, "", errors.New("no legal decision")
}

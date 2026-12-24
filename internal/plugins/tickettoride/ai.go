package tickettoride

import (
	"context"
	"errors"
	"sort"

	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
)

// The planner has no opponent hand, tickets, deck order or private randomness.
func decisionState(s *State, id string) *State {
	v := cloneState(s)
	v.RandomSeed, v.RandomCounter = 0, 0
	for _, p := range v.Roster {
		if p.PlayerID != id {
			p.Hand = Hand{}
			p.Tickets = nil
		}
	}
	v.InitialOffers = nil
	v.Deck = make([]int, len(s.Deck))
	v.Discard = make([]int, len(s.Discard))
	v.TicketDeck = make([]string, len(s.TicketDeck))
	if id != s.CurrentPlayer {
		v.PendingTickets = nil
	}
	return v
}

func ticketPath(s *State, id string, t Ticket) ([]string, int) {
	dist, prev, seen := map[string]int{}, map[string]Route{}, map[string]bool{}
	for _, c := range catalog.Cities {
		dist[c.ID] = 10000
	}
	dist[t.A] = 0
	for range catalog.Cities {
		at := ""
		for _, c := range catalog.Cities {
			if !seen[c.ID] && (at == "" || dist[c.ID] < dist[at]) {
				at = c.ID
			}
		}
		if at == "" || dist[at] >= 10000 || at == t.B {
			break
		}
		seen[at] = true
		for _, r := range catalog.Routes {
			next := ""
			if r.A == at {
				next = r.B
			} else if r.B == at {
				next = r.A
			}
			if next == "" || seen[next] {
				continue
			}
			owner := s.Claims[r.ID]
			if owner != "" && owner != id {
				continue
			}
			cost := 0
			if owner == "" {
				if !routeAvailable(s, id, r) {
					continue
				}
				cost = r.Len
			}
			if dist[at]+cost < dist[next] {
				dist[next] = dist[at] + cost
				prev[next] = r
			}
		}
	}
	ids, at := []string{}, t.B
	for at != t.A {
		r, ok := prev[at]
		if !ok {
			return nil, 10000
		}
		ids = append(ids, r.ID)
		if r.A == at {
			at = r.B
		} else {
			at = r.A
		}
	}
	return ids, dist[t.B]
}

func chooseAction(ctx context.Context, s *State, id string) (contracts.RoomCommand, error) {
	if s.Roster[id] == nil || id != s.CurrentPlayer {
		return contracts.RoomCommand{}, errors.New("AI has no current task")
	}
	select {
	case <-ctx.Done():
		return contracts.RoomCommand{}, ctx.Err()
	default:
	}
	p := turnPayload(s)
	choice := func(kind string, p actionPayload) (contracts.RoomCommand, error) {
		return contracts.RoomCommand{Type: kind, PlayerID: id, Payload: p}, nil
	}
	if s.Status == StatusInitial || s.Status == StatusTickets {
		ids := append([]string{}, s.PendingTickets...)
		sort.SliceStable(ids, func(i, j int) bool {
			_, a := ticketPath(s, id, tickets[ids[i]])
			_, b := ticketPath(s, id, tickets[ids[j]])
			return a < b
		})
		n := 1
		if s.Status == StatusInitial {
			n = 2
		}
		p.TicketIDs = ids[:min(n, len(ids))]
		return choice("game_keep_tickets", p)
	}
	if s.Status != StatusTurn && s.Status != StatusDraw {
		return contracts.RoomCommand{}, errors.New("AI has no legal phase")
	}
	needed := map[string]bool{}
	for _, tid := range s.Roster[id].Tickets {
		t := tickets[tid]
		if !connected(s, id, t.A, t.B) {
			ids, _ := ticketPath(s, id, t)
			for _, rid := range ids {
				needed[rid] = true
			}
		}
	}
	if s.Status == StatusTurn {
		best, value := "", -1
		for _, rid := range legalRoutes(s, id) {
			r := routes[rid]
			v := routePoints[r.Len]
			if needed[rid] {
				v += 30
			}
			if v > value {
				value = v
				best = rid
			}
		}
		if best != "" {
			r := routes[best]
			c, w, _ := payment(s.Roster[id], r)
			p.RouteID = best
			p.Color = Colors[c]
			p.Wild = &w
			return choice("game_claim_route", p)
		}
	}
	if canDraw(s, s.Status == StatusDraw) {
		index, value := -1, -1
		for i, c := range s.Market {
			if c == 8 && s.Status == StatusDraw {
				continue
			}
			v := 1
			if c == 8 {
				v = 6
			}
			for _, r := range catalog.Routes {
				if needed[r.ID] && (r.Color == "gray" || r.Color == Colors[c]) {
					v += 4
				}
			}
			if v > value {
				value = v
				index = i
			}
		}
		p.Index = &index
		if index >= 0 {
			p.Color = Colors[s.Market[index]]
		}
		return choice("game_draw_train", p)
	}
	if s.Status == StatusTurn && len(s.TicketDeck) > 0 {
		return choice("game_draw_tickets", p)
	}
	if canPass(s, id) {
		return choice("game_pass", p)
	}
	return contracts.RoomCommand{}, errors.New("AI has no legal action")
}

func (*Plugin) Decide(ctx context.Context, req game.AIRequest) (contracts.RoomCommand, error) {
	s, err := asState(req.State)
	if err != nil {
		return contracts.RoomCommand{}, err
	}
	return chooseAction(ctx, s, req.PlayerID)
}

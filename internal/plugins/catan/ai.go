package catan

import (
	"context"
	"errors"
	"sort"

	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
)

// The planner receives its own hand, public counts and board, never opponents'
// resources/cards, the random seed or the order of the development deck.
func decisionState(s *State, id string) *State {
	out := cloneState(s)
	out.PublicCounts = map[string]int{}
	out.DeckRemaining = len(s.Deck)
	out.Deck = nil
	out.RandomSeed = 0
	out.RandomCounter = 0
	for _, other := range out.PlayerOrder {
		out.PublicCounts[other] = s.Roster[other].Resources.Total()
		if other != id {
			out.Roster[other].Resources = Resources{}
			out.Roster[other].Development = Resources{}
			out.Roster[other].NewDevelopment = Resources{}
		}
	}
	return out
}
func vertexValue(s *State, id string, target int) float64 {
	value := 0.0
	seen := map[int]bool{}
	have := map[int]int{}
	for _, node := range s.Board.Vertices {
		if node.Owner == id {
			for _, hex := range node.Hexes {
				resource := s.Board.Tiles[hex].Resource
				if resource >= 0 {
					have[resource]++
				}
			}
		}
	}
	for _, hex := range s.Board.Vertices[target].Hexes {
		tile := s.Board.Tiles[hex]
		if tile.Resource < 0 {
			continue
		}
		weight := []float64{1.0, 1.05, 0.8, 1.25, 1.2}[tile.Resource]
		value += float64(6-abs(7-tile.Number)) * weight
		seen[tile.Resource] = true
		if have[tile.Resource] == 0 {
			value += 2.5
		}
	}
	value += float64(len(seen))
	for _, p := range s.Board.Ports {
		if p.A == target || p.B == target {
			value += 1.5
		}
	}
	return value
}
func buildValue(s *State, id string, option BuildOption) float64 {
	if option.Kind == "city" {
		return 16 + vertexValue(s, id, option.Target)*1.4
	}
	if option.Kind == "settlement" {
		return 12 + vertexValue(s, id, option.Target)
	}
	e := s.Board.Edges[option.Target]
	best := 0.0
	for _, target := range []int{e.A, e.B} {
		if canSettlement(s, id, target, true) {
			best = max(best, vertexValue(s, id, target))
		}
		for _, edge := range s.Board.Vertices[target].Edges {
			other := otherEnd(s.Board.Edges[edge], target)
			if canSettlement(s, id, other, true) {
				best = max(best, vertexValue(s, id, other)*0.65)
			}
		}
	}
	return 2 + best
}
func chooseAction(ctx context.Context, s *State, id string) (contracts.RoomCommand, error) {
	payload := turnPayload(s)
	choice := func(kind string, p actionPayload) (contracts.RoomCommand, error) {
		return contracts.RoomCommand{Type: kind, PlayerID: id, Payload: p}, nil
	}
	if s.Roster[id] == nil {
		return contracts.RoomCommand{}, errors.New("AI player is missing")
	}
	select {
	case <-ctx.Done():
		return contracts.RoomCommand{}, ctx.Err()
	default:
	}
	if s.Status == StatusDiscard && s.Discards[id] > 0 {
		resources := Resources{}
		remaining := s.Roster[id].Resources
		for n := 0; n < s.Discards[id]; n++ {
			best := 0
			for i, count := range remaining {
				if count > remaining[best] {
					best = i
				}
			}
			resources[best]++
			remaining[best]--
		}
		payload.Resources = &resources
		return choice("game_discard", payload)
	}
	if s.Offer != nil && s.Offer.PlayerID != id && !hasResponse(s.Offer, id) {
		accept := s.Roster[id].Resources.Has(s.Offer.Want) && s.Offer.Give.Total() >= s.Offer.Want.Total()
		number := s.Offer.ID
		payload.OfferID = &number
		payload.Accept = &accept
		return choice("game_respond_trade", payload)
	}
	if s.CurrentPlayer != id {
		return contracts.RoomCommand{}, errors.New("AI has no current task")
	}
	switch s.Status {
	case StatusSettlement, StatusRoad, StatusFreeRoads:
		options := legalBuilds(s, id)
		if len(options) == 0 {
			return contracts.RoomCommand{}, errors.New("no legal construction")
		}
		best := options[0]
		value := -1.0
		for _, option := range options {
			v := buildValue(s, id, option)
			if v > value {
				value = v
				best = option
			}
		}
		payload.Building = best.Kind
		target := best.Target
		payload.Target = &target
		return choice("game_build", payload)
	case StatusRoll:
		return choice("game_roll_dice", payload)
	case StatusRobber:
		target := -1
		value := -1.0
		for _, tile := range s.Board.Tiles {
			if tile.ID == s.Robber {
				continue
			}
			v := 0.0
			for _, node := range tile.Vertices {
				owner := s.Board.Vertices[node].Owner
				if owner == id {
					v -= 10
				} else if owner != "" {
					v += float64(s.Board.Vertices[node].Level * (6 - abs(7-tile.Number)))
				}
			}
			if v > value {
				value = v
				target = tile.ID
			}
		}
		if target < 0 {
			for _, tile := range s.Board.Tiles {
				if tile.ID != s.Robber {
					target = tile.ID
					break
				}
			}
		}
		payload.Target = &target
		return choice("game_move_robber", payload)
	case StatusSteal:
		ids := victims(s, id)
		if len(ids) == 0 {
			return contracts.RoomCommand{}, errors.New("no eligible victim")
		}
		sort.SliceStable(ids, func(i, j int) bool { return resourceCount(s, ids[i]) > resourceCount(s, ids[j]) })
		payload.PlayerID = ids[0]
		return choice("game_steal", payload)
	case StatusAction:
		if s.Offer != nil && s.Offer.PlayerID == id {
			for _, other := range s.PlayerOrder {
				if s.Offer.Responses[other] && s.Roster[id].Resources.Has(s.Offer.Give) {
					number := s.Offer.ID
					payload.OfferID = &number
					payload.PlayerID = other
					return choice("game_confirm_trade", payload)
				}
			}
		}
		options := legalBuilds(s, id)
		if len(options) > 0 {
			best := options[0]
			value := -1.0
			for _, option := range options {
				v := buildValue(s, id, option)
				if v > value {
					value = v
					best = option
				}
			}
			payload.Building = best.Kind
			target := best.Target
			payload.Target = &target
			return choice("game_build", payload)
		}
		p := s.Roster[id]
		if !p.UsedDevelopment {
			if p.Development[RoadBuilding] > 0 {
				test := cloneState(s)
				test.Status = StatusFreeRoads
				if len(legalBuilds(test, id)) > 0 {
					card := RoadBuilding
					payload.Card = &card
					return choice("game_play_development", payload)
				}
			}
			if p.Development[Knight] > 0 {
				card := Knight
				payload.Card = &card
				return choice("game_play_development", payload)
			}
			if p.Development[Monopoly] > 0 {
				card, target := Monopoly, Grain
				for resource, n := range p.Resources {
					if n < p.Resources[target] {
						target = resource
					}
				}
				payload.Card = &card
				payload.Target = &target
				return choice("game_play_development", payload)
			}
			if p.Development[Plenty] > 0 && s.Bank.Total() >= 2 {
				resources := Resources{}
				bank := s.Bank
				for n := 0; n < 2; n++ {
					target := -1
					for resource, count := range bank {
						if count > 0 && (target < 0 || p.Resources[resource]+resources[resource] < p.Resources[target]+resources[target]) {
							target = resource
						}
					}
					resources[target]++
					bank[target]--
				}
				card := Plenty
				payload.Card = &card
				payload.Resources = &resources
				return choice("game_play_development", payload)
			}
		}
		count := len(s.Deck)
		if s.PublicCounts != nil {
			count = s.DeckRemaining
		}
		if count > 0 && p.Resources.Has(costs["development"]) {
			return choice("game_buy_development", payload)
		}
		// Trade only toward a construction/card cost; no pointless exchange cycles.
		for _, kind := range []string{"city", "settlement", "development", "road"} {
			cost := costs[kind]
			for resource, need := range cost {
				if p.Resources[resource] >= need || s.Bank[resource] == 0 {
					continue
				}
				for give, n := range p.Resources {
					ratio := portRatio(s, id, give)
					if give == resource || n-cost[give] < ratio {
						continue
					}
					g, w := Resources{}, Resources{}
					g[give] = ratio
					w[resource] = 1
					payload.Give = &g
					payload.Want = &w
					return choice("game_bank_trade", payload)
				}
			}
		}
		return choice("game_end_turn", payload)
	}
	return contracts.RoomCommand{}, errors.New("AI has no legal task")
}
func (*Plugin) Decide(ctx context.Context, req game.AIRequest) (contracts.RoomCommand, error) {
	s, err := asState(req.State)
	if err != nil {
		return contracts.RoomCommand{}, err
	}
	return chooseAction(ctx, s, req.PlayerID)
}

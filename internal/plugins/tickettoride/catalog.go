package tickettoride

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

//go:embed catalog.json
var catalogJSON []byte
var catalog struct {
	Cities  []City   `json:"cities"`
	Routes  []Route  `json:"routes"`
	Tickets []Ticket `json:"tickets"`
}
var routes = map[string]Route{}
var tickets = map[string]Ticket{}
var cities = map[string]City{}

func init() {
	if err := json.Unmarshal(catalogJSON, &catalog); err != nil {
		panic(err)
	}
	for _, c := range catalog.Cities {
		cities[c.ID] = c
	}
	for _, r := range catalog.Routes {
		routes[r.ID] = r
	}
	for _, t := range catalog.Tickets {
		tickets[t.ID] = t
	}
	if len(cities) != 36 || len(routes) != 100 || len(tickets) != 30 {
		panic("invalid classic USA catalog")
	}
}
func colorIndex(c string) int {
	for i, v := range Colors {
		if v == c {
			return i
		}
	}
	return -1
}
func cloneState(s *State) *State {
	b, err := json.Marshal(s)
	if err != nil {
		panic(err)
	}
	var out State
	if err = json.Unmarshal(b, &out); err != nil {
		panic(err)
	}
	return &out
}
func random(s *State, n int) int {
	s.RandomCounter++
	x := s.RandomSeed + s.RandomCounter*0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return int((x ^ (x >> 31)) % uint64(n))
}
func shuffle[T any](s *State, a []T) {
	for i := len(a) - 1; i > 0; i-- {
		j := random(s, i+1)
		a[i], a[j] = a[j], a[i]
	}
}
func validateState(s *State) error {
	if s.RandomSeed == 0 || s.MaxPlayers < 2 || s.MaxPlayers > 5 || s.Roster == nil || s.Claims == nil || s.InitialOffers == nil || len(s.Roster) > s.MaxPlayers || len(s.Roster) != len(s.PlayerOrder) || s.Visibility != "public" && s.Visibility != "private" {
		return fmt.Errorf("invalid Ticket to Ride state")
	}
	switch s.Status {
	case StatusMatch, StatusWaiting, StatusInitial, StatusTurn, StatusDraw, StatusTickets, StatusEnd:
	default:
		return fmt.Errorf("invalid game phase")
	}
	seen := map[string]bool{}
	seats := map[int]bool{}
	cards := Hand{}
	ticketSeen := map[string]bool{}
	addTickets := func(ids []string) error {
		for _, id := range ids {
			if _, ok := tickets[id]; !ok || ticketSeen[id] {
				return fmt.Errorf("invalid or duplicate ticket")
			}
			ticketSeen[id] = true
		}
		return nil
	}
	for _, id := range s.PlayerOrder {
		v := s.Roster[id]
		if v == nil || id != v.PlayerID || seen[id] || v.SeatIndex < 0 || v.SeatIndex >= s.MaxPlayers || seats[v.SeatIndex] || v.Trains < 0 || v.Trains > 45 {
			return fmt.Errorf("invalid roster")
		}
		seen[id] = true
		seats[v.SeatIndex] = true
		for i, n := range v.Hand {
			if n < 0 {
				return fmt.Errorf("negative hand")
			}
			cards[i] += n
		}
		if err := addTickets(v.Tickets); err != nil {
			return err
		}
	}
	for _, a := range [][]int{s.Deck, s.Discard, s.Market} {
		for _, c := range a {
			if c < 0 || c >= 9 {
				return fmt.Errorf("invalid train card")
			}
			cards[c]++
		}
	}
	for i, n := range cards {
		want := 12
		if i == 8 {
			want = 14
		}
		if n != want {
			return fmt.Errorf("train card conservation: color %d: %d", i, n)
		}
	}
	if len(s.Market) > 5 || s.Draws < 0 || s.Draws > 1 || s.FinalRemaining < 0 || s.FinalRemaining > len(s.Roster) {
		return fmt.Errorf("invalid market/turn")
	}
	if err := addTickets(s.TicketDeck); err != nil {
		return err
	}
	if err := addTickets(s.PendingTickets); err != nil {
		return err
	}
	for id, offer := range s.InitialOffers {
		if !seen[id] {
			return fmt.Errorf("invalid initial offer owner")
		}
		if err := addTickets(offer); err != nil {
			return err
		}
	}
	if len(ticketSeen) != 30 {
		return fmt.Errorf("ticket conservation")
	}
	used := map[string]int{}
	points := map[string]int{}
	for id, owner := range s.Claims {
		r, ok := routes[id]
		if !ok || !seen[owner] {
			return fmt.Errorf("invalid claim")
		}
		used[owner] += r.Len
		points[owner] += routePoints[r.Len]
		if r.Pair != "" {
			for _, other := range catalog.Routes {
				if other.ID != id && other.Pair == r.Pair && s.Claims[other.ID] != "" && (len(s.Roster) < 4 || s.Claims[other.ID] == owner) {
					return fmt.Errorf("illegal double route")
				}
			}
		}
	}
	for id, v := range s.Roster {
		if v.Trains+used[id] != 45 || v.Score != points[id] {
			return fmt.Errorf("train/score conservation")
		}
	}
	if s.Status != StatusMatch && s.Status != StatusWaiting && (!seen[s.CurrentPlayer] || len(s.Roster) < 2) {
		return fmt.Errorf("invalid current player")
	}
	if s.Status == StatusInitial && (len(s.PendingTickets) != 3 || s.SetupIndex < 0 || s.SetupIndex >= len(s.PlayerOrder)) {
		return fmt.Errorf("invalid initial tickets")
	}
	if s.Status == StatusTickets && (len(s.PendingTickets) < 1 || len(s.PendingTickets) > 3) {
		return fmt.Errorf("invalid pending tickets")
	}
	if s.Status != StatusTickets && s.Status != StatusInitial && len(s.PendingTickets) > 0 {
		return fmt.Errorf("unexpected tickets")
	}
	if s.Status == StatusEnd && s.Result == nil || s.Status != StatusEnd && s.Result != nil {
		return fmt.Errorf("invalid result")
	}
	return nil
}

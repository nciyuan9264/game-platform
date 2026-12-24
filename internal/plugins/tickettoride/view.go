package tickettoride

import (
	"context"
	"errors"
	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
	"time"
)

type PublicPlayer struct {
	Score       int `json:"score"`
	HandCount   int `json:"handCount"`
	TicketCount int `json:"ticketCount"`
	Trains      int `json:"trains"`
}
type PrivatePlayer struct {
	Hand           Hand           `json:"hand"`
	Tickets        []TicketResult `json:"tickets"`
	PendingTickets []Ticket       `json:"pendingTickets"`
	MinKeep        int            `json:"minKeep"`
	LegalRoutes    []string       `json:"legalRoutes"`
	CanPass        bool           `json:"canPass"`
}

func playerViews(s *State, profiles map[string]game.PlayerProfile) map[string]any {
	out := map[string]any{}
	for _, id := range s.PlayerOrder {
		p := s.Roster[id]
		profile := profiles[id]
		name := profile.DisplayName
		if p.AI {
			name = p.DisplayName
		}
		if name == "" {
			name = "玩家 " + id
		}
		out[id] = map[string]any{"userID": p.UserID, "playerID": id, "displayName": name, "avatar": profile.Avatar, "online": p.Online, "ready": p.Ready, "ai": p.AI, "seatIndex": p.SeatIndex}
	}
	return out
}
func publicPlayerData(s *State) map[string]PublicPlayer {
	out := map[string]PublicPlayer{}
	for _, id := range s.PlayerOrder {
		p := s.Roster[id]
		n := 0
		for _, c := range p.Hand {
			n += c
		}
		out[id] = PublicPlayer{Score: p.Score, HandCount: n, TicketCount: len(p.Tickets), Trains: p.Trains}
	}
	return out
}
func deadline(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t.UTC().Format(time.RFC3339Nano)
}
func roomData(s *State, players map[string]any, _ string) map[string]any {
	return map[string]any{"gameStatus": s.Status, "currentPlayer": s.CurrentPlayer, "turnNumber": s.TurnNumber, "phaseVersion": s.PhaseVersion, "claims": s.Claims, "market": s.Market, "deckCount": len(s.Deck), "discardCount": len(s.Discard), "ticketDeckCount": len(s.TicketDeck), "draws": s.Draws, "finalRemaining": s.FinalRemaining, "finalPlayer": s.FinalPlayer, "activityLog": s.Log[max(0, len(s.Log)-60):], "players": players, "playerOrder": s.PlayerOrder, "turnDeadline": deadline(s.TurnDeadline), "turnTimeoutMs": turnTimeout.Milliseconds()}
}
func roomView(s *State, id, matchID string, seq int64, players map[string]any) map[string]any {
	out := map[string]any{"type": contracts.MessageTypeRoomSync, "roomID": s.RoomID, "matchID": matchID, "seq": seq, "playerId": id, "ownerID": s.OwnerID, "visibility": s.Visibility, "roomData": roomData(s, players, id), "playerData": publicPlayerData(s), "result": s.Result}
	if p := s.Roster[id]; p != nil {
		self := PrivatePlayer{Hand: p.Hand, Tickets: []TicketResult{}, PendingTickets: []Ticket{}, LegalRoutes: []string{}}
		for _, tid := range p.Tickets {
			t := tickets[tid]
			self.Tickets = append(self.Tickets, TicketResult{Ticket: t, Complete: connected(s, id, t.A, t.B)})
		}
		if id == s.CurrentPlayer {
			for _, tid := range s.PendingTickets {
				self.PendingTickets = append(self.PendingTickets, tickets[tid])
			}
			if s.Status == StatusInitial {
				self.MinKeep = 2
			} else if s.Status == StatusTickets {
				self.MinKeep = 1
			}
			if s.Status == StatusTurn {
				self.LegalRoutes = legalRoutes(s, id)
				self.CanPass = canPass(s, id)
			}
		}
		out["self"] = self
	}
	return out
}
func (*Plugin) BuildPlayerView(_ context.Context, state game.State, req game.ViewRequest) (any, error) {
	s, err := asState(state)
	if err != nil {
		return nil, err
	}
	if s.Roster[req.PlayerID] == nil {
		return nil, errors.New("player is not seated")
	}
	players := playerViews(s, req.PlayerProfiles)
	if s.Status == StatusMatch {
		return map[string]any{"type": contracts.MessageTypeMatchSync, "roomID": s.RoomID, "matchID": req.MatchID, "ownerID": s.OwnerID, "status": s.Status, "playerID": req.PlayerID, "visibility": s.Visibility, "maxPlayers": s.MaxPlayers, "players": players, "playerOrder": s.PlayerOrder}, nil
	}
	return roomView(s, req.PlayerID, req.MatchID, req.Seq, players), nil
}
func (*Plugin) BuildSpectatorView(_ context.Context, state game.State, seq int64) (any, error) {
	s, err := asState(state)
	if err != nil {
		return nil, err
	}
	return roomView(s, "", "", seq, playerViews(s, nil)), nil
}

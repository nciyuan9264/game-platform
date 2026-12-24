package carcassonne

import (
	"context"
	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
	"time"
)

// DevelopmentFixtures feeds real views to the development-only frontend preview.
func DevelopmentFixtures() (map[string]any, error) {
	p := &Plugin{}
	ctx := context.Background()
	raw, err := p.InitRoom(ctx, game.RoomConfig{RoomID: "726104", OwnerPlayerID: "preview-player", OwnerUserID: "preview-player", MaxPlayers: 5, RandomSeed: 72411})
	if err != nil {
		return nil, err
	}
	s := raw.(*State)
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	apply := func(id, kind string, payload any) error {
		_, e := p.ApplyCommand(ctx, s, contracts.RoomCommand{PlayerID: id, UserID: id, Type: kind, Payload: payload, SentAt: now})
		return e
	}
	if err = apply("preview-player", "connect", nil); err != nil {
		return nil, err
	}
	view := func() map[string]any {
		v, _ := p.BuildPlayerView(ctx, s, game.ViewRequest{RoomID: s.RoomID, MatchID: "carcassonne-preview", PlayerID: "preview-player", Seq: int64(len(s.Log) + 10)})
		out := v.(map[string]any)
		out["schemaVersion"] = 1
		return out
	}
	out := map[string]any{"room-empty": view(), "catalog": Tiles}
	for _, id := range []string{"preview-peer-1", "preview-peer-2", "preview-peer-3", "preview-peer-4"} {
		if err = apply(id, "connect", nil); err != nil {
			return nil, err
		}
		if err = apply(id, "match_ready", map[string]any{"ready": true}); err != nil {
			return nil, err
		}
	}
	out["room-ready"] = view()
	s.Roster["preview-peer-1"].AI = true
	s.Roster["preview-peer-1"].DisplayName = "苔苔"
	out["room-ai"] = view()
	if err = apply("preview-player", "match_begin", nil); err != nil {
		return nil, err
	}
	for _, id := range s.PlayerOrder {
		if err = apply(id, "game_ready", nil); err != nil {
			return nil, err
		}
	}
	// Build a genuine midgame by passing every action through the authority.
	for s.TurnNumber < 26 && s.Status != StatusEnd {
		id := s.CurrentPlayer
		switch s.Status {
		case StatusPlace:
			m, e := choosePlacement(ctx, s, id)
			if e != nil {
				return nil, e
			}
			err = apply(id, CommandPlace, m)
		case StatusClaim:
			err = apply(id, CommandClaim, chooseClaim(s, id))
		case StatusScore:
			err = apply(id, CommandNextTurn, map[string]any{"turnNumber": s.TurnNumber})
		}
		if err != nil {
			return nil, err
		}
	}
	// Preview the active player's real legal options; no invented map or scores.
	activeView := func() map[string]any {
		v, _ := p.BuildPlayerView(ctx, s, game.ViewRequest{RoomID: s.RoomID, MatchID: "carcassonne-preview", PlayerID: s.CurrentPlayer, Seq: int64(len(s.Log) + 10)})
		out := v.(map[string]any)
		out["schemaVersion"] = 1
		return out
	}
	out["play"] = activeView()
	m, err := choosePlacement(ctx, s, s.CurrentPlayer)
	if err != nil {
		return nil, err
	}
	if err = apply(s.CurrentPlayer, CommandPlace, m); err != nil {
		return nil, err
	}
	out["meeple"] = activeView()
	if err = apply(s.CurrentPlayer, CommandClaim, chooseClaim(s, s.CurrentPlayer)); err != nil {
		return nil, err
	}
	out["round"] = activeView()
	for s.Status != StatusEnd {
		id := s.CurrentPlayer
		switch s.Status {
		case StatusPlace:
			m, e := choosePlacement(ctx, s, id)
			if e != nil {
				return nil, e
			}
			err = apply(id, CommandPlace, m)
		case StatusClaim:
			err = apply(id, CommandClaim, chooseClaim(s, id))
		case StatusScore:
			err = apply(id, CommandNextTurn, map[string]any{"turnNumber": s.TurnNumber})
		}
		if err != nil {
			return nil, err
		}
	}
	out["result"] = view()
	out["replay"] = replayFrame(s)
	return out, nil
}

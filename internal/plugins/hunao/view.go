package hunao

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
)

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
func playerData(s *State) map[string]any {
	out := map[string]any{}
	for i, id := range s.PlayerOrder {
		p := s.Roster[id]
		score := p.Score
		if s.Phase == "race" && s.Race != nil {
			score = max(0, score+s.Race.Racers[i].Points)
		}
		out[id] = map[string]any{"score": score, "roundScores": p.RoundScores, "used": p.Used, "teamCount": len(p.Team), "locked": p.Lineup != "", "nextReady": p.NextReady}
	}
	return out
}
func raceView(s *State, viewer string) any {
	r := s.Race
	if r == nil {
		return nil
	}
	out := map[string]any{"racers": r.Racers, "turn": r.Turn, "lap": r.Lap, "turnCount": r.TurnCount, "ranked": r.Ranked, "done": r.Done, "wild": r.Wild, "phase": r.Phase, "endReason": r.EndReason}
	if r.Context != nil && r.Context.UsedDice {
		out["die"] = r.Context.Die
	}
	if d := r.Pending; d != nil {
		options := []Option{}
		title, text := "等待选手选择能力", "能力结算暂停，等待对应玩家。"
		if viewer != "" && s.PlayerOrder[d.Actor] == viewer {
			options = d.Options
			title = d.Title
			text = d.Text
		}
		out["pending"] = map[string]any{"key": d.Key, "kind": d.Kind, "actor": d.Actor, "title": title, "text": text, "options": options}
	}
	return out
}
func roomData(s *State, viewer string, players map[string]any) map[string]any {
	events := []Event{}
	if s.Race != nil {
		events = s.Race.History[max(0, len(s.Race.History)-60):]
	}
	var deadline any
	if !s.TurnDeadline.IsZero() {
		deadline = s.TurnDeadline.UTC().Format(time.RFC3339Nano)
	}
	out := map[string]any{"gameStatus": s.Phase, "currentPlayer": currentActor(s), "turnNumber": s.TurnNumber, "phaseVersion": s.PhaseVersion, "players": players, "playerOrder": s.PlayerOrder, "lap": s.Lap, "starter": s.Starter, "mode": s.Mode, "schedule": s.Schedule, "pool": s.Pool, "draftOrder": s.DraftOrder, "draftIndex": s.DraftIndex, "draftRound": s.DraftRound, "activityLog": events, "turnDeadline": deadline, "turnTimeoutMs": turnTimeout.Milliseconds()}
	if s.Race != nil {
		out["race"] = raceView(s, viewer)
	}
	return out
}
func roomView(s *State, viewer, matchID string, seq int64, players map[string]any) map[string]any {
	ownTeam := []string{}
	lineup := ""
	if p := s.Roster[viewer]; p != nil {
		ownTeam = slices.Clone(p.Team)
		lineup = p.Lineup
	}
	return map[string]any{"type": contracts.MessageTypeRoomSync, "roomID": s.RoomID, "matchID": matchID, "seq": seq, "playerId": viewer, "ownerID": s.OwnerID, "visibility": s.Visibility, "playerData": playerData(s), "roomData": roomData(s, viewer, players), "ownTeam": ownTeam, "ownLineup": lineup, "result": s.Result}
}
func (*Plugin) BuildPlayerView(_ context.Context, state game.State, req game.ViewRequest) (any, error) {
	s, e := asState(state)
	if e != nil {
		return nil, e
	}
	if s.Roster[req.PlayerID] == nil {
		return nil, errors.New("player is not seated")
	}
	players := playerViews(s, req.PlayerProfiles)
	if s.Status == "match" {
		return map[string]any{"type": contracts.MessageTypeMatchSync, "roomID": s.RoomID, "matchID": req.MatchID, "ownerID": s.OwnerID, "status": s.Status, "playerID": req.PlayerID, "visibility": s.Visibility, "maxPlayers": s.MaxPlayers, "players": players, "playerOrder": s.PlayerOrder, "setup": map[string]any{"hunao": map[string]any{"mode": s.Mode, "schedule": s.Schedule, "turnNumber": s.TurnNumber, "phaseVersion": s.PhaseVersion}}}, nil
	}
	return roomView(s, req.PlayerID, req.MatchID, req.Seq, players), nil
}
func (*Plugin) BuildSpectatorView(_ context.Context, state game.State, seq int64) (any, error) {
	s, e := asState(state)
	if e != nil {
		return nil, e
	}
	return roomView(s, "", "", seq, playerViews(s, nil)), nil
}
func (*Plugin) RandomSeed(_ context.Context, state game.State) (uint64, error) {
	s, e := asState(state)
	if e != nil {
		return 0, e
	}
	return s.RandomSeed, nil
}
func (*Plugin) RoomMetadata(_ context.Context, state game.State) (game.RoomMetadata, error) {
	s, e := asState(state)
	if e != nil {
		return game.RoomMetadata{}, e
	}
	return game.RoomMetadata{Visibility: s.Visibility, TurnTimeoutSeconds: 120}, nil
}
func (*Plugin) Roster(_ context.Context, state game.State) ([]game.RosterPlayer, error) {
	s, e := asState(state)
	if e != nil {
		return nil, e
	}
	out := []game.RosterPlayer{}
	for _, id := range s.PlayerOrder {
		p := s.Roster[id]
		out = append(out, game.RosterPlayer{UserID: p.UserID, PlayerID: id, DisplayName: p.DisplayName, Online: p.Online, IsAI: p.AI, SeatIndex: p.SeatIndex, Ready: p.Ready})
	}
	return out, nil
}
func (*Plugin) Progress(_ context.Context, state game.State) (game.RoomProgress, error) {
	s, e := asState(state)
	if e != nil {
		return game.RoomProgress{}, e
	}
	if s.Status == "match" || s.Status == "waiting" {
		return game.RoomProgress{}, nil
	}
	current := s.Lap
	if s.Phase == "race-result" || s.Phase == "end" {
		current++
	}
	return game.RoomProgress{Current: current, Total: 4}, nil
}
func (*Plugin) ObserveHumanPresence(_ context.Context, state game.State, hasHuman bool) (game.HumanPresenceCheck, error) {
	s, e := asState(state)
	if e != nil {
		return game.HumanPresenceCheck{}, e
	}
	if hasHuman {
		s.NoHumanChecks = 0
	} else {
		s.NoHumanChecks++
	}
	return game.HumanPresenceCheck{ConsecutiveEmpty: s.NoHumanChecks, Limit: 3, ShouldClose: s.NoHumanChecks >= 3}, nil
}

func (*Plugin) PrepareNextMatch(_ context.Context, previous, next game.State) error {
	old, err := asState(previous)
	if err != nil {
		return err
	}
	fresh, err := asState(next)
	if err != nil {
		return err
	}
	fresh.Mode, fresh.Schedule = old.Mode, old.Schedule
	return nil
}

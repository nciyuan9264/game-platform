package hunao

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"sort"
	"time"

	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
	"github.com/nciyuan9264/game-platform/internal/gamelog"
)

type Plugin struct{}

func Definition() game.Definition {
	p := &Plugin{}
	return game.Definition{GameType: GameType, Version: EngineVersion, DefaultMaxPlayers: 6, Engine: p, AI: p, Scheduler: p, History: p, LegacyReplay: p}
}
func (*Plugin) GameType() string { return GameType }
func (*Plugin) Version() string  { return EngineVersion }
func (*Plugin) InitRoom(_ context.Context, cfg game.RoomConfig) (game.State, error) {
	n := cfg.MaxPlayers
	if n == 0 {
		n = 6
	}
	visibility := cfg.Visibility
	if visibility == "" {
		visibility = "public"
	}
	s := &State{RoomID: cfg.RoomID, OwnerID: cfg.OwnerPlayerID, Status: "match", Phase: "match", Visibility: visibility, MaxPlayers: n, MatchRoundNo: max(1, cfg.RoundNo), RandomSeed: cfg.RandomSeed, Roster: map[string]*Player{}, PlayerOrder: []string{}, Mode: "draft", Schedule: "alternating", Pool: []string{}, DraftOrder: []string{}, Champions: []Champion{}}
	return s, validateState(s)
}
func asState(state game.State) (*State, error) {
	s, ok := state.(*State)
	if !ok || s == nil {
		return nil, errors.New("invalid Hunao state")
	}
	return s, nil
}
func validateState(s *State) error {
	if s.PhaseVersion < 0 || s.TurnNumber < 0 || s.RoomID == "" || s.OwnerID == "" || s.RandomSeed == 0 || s.MaxPlayers < 3 || s.MaxPlayers > 6 || !slices.Contains([]string{"public", "private"}, s.Visibility) || s.Roster == nil || len(s.Roster) != len(s.PlayerOrder) || len(s.Roster) > s.MaxPlayers {
		return errors.New("invalid Hunao room")
	}
	if !slices.Contains([]string{"match", "waiting", "play", "end"}, s.Status) || !slices.Contains([]string{"match", "waiting", "draft", "lineup", "race", "race-result", "end"}, s.Phase) || !slices.Contains([]string{"draft", "random"}, s.Mode) || !slices.Contains([]string{"alternating", "mild"}, s.Schedule) {
		return errors.New("invalid Hunao phase")
	}
	seats, users, ids := map[int]bool{}, map[string]bool{}, map[string]bool{}
	for _, id := range s.PlayerOrder {
		p := s.Roster[id]
		if p == nil || p.PlayerID != id || ids[id] || p.SeatIndex < 0 || p.SeatIndex >= s.MaxPlayers || seats[p.SeatIndex] || p.Score < 0 || len(p.Team) > 4 || len(p.Used) > 4 || len(p.RoundScores) > 4 {
			return errors.New("invalid Hunao roster")
		}
		seats[p.SeatIndex] = true
		ids[id] = true
		if !p.AI {
			if p.UserID == "" || users[p.UserID] {
				return errors.New("invalid Hunao identity")
			}
			users[p.UserID] = true
		}
		seen := map[string]bool{}
		for _, a := range p.Team {
			if _, ok := athleteByID[a]; !ok || seen[a] {
				return errors.New("invalid team")
			}
			seen[a] = true
		}
		for _, a := range p.Used {
			if !seen[a] {
				return errors.New("invalid used athlete")
			}
		}
		if p.Lineup != "" && (!seen[p.Lineup] || slices.Contains(p.Used, p.Lineup)) {
			return errors.New("invalid hidden lineup")
		}
	}
	if s.Status == "play" || s.Status == "end" {
		if len(s.PlayerOrder) < 3 || s.GameStartTime.IsZero() || s.Lap < 0 || s.Lap > 3 {
			return errors.New("invalid tournament")
		}
	}
	if s.Race != nil {
		r := s.Race
		if len(r.Bank) != len(r.Racers) || len(r.Racers) != len(s.PlayerOrder) || r.Turn < 0 || r.Turn >= len(r.Racers) || len(r.Ranked) > 2 || r.Lap != s.Lap {
			return errors.New("invalid race")
		}
		for p, x := range r.Racers {
			if x.Player != p || x.Pos < 0 || x.Pos > 30 || x.Rank < 0 || x.Rank > 2 || x.ID == "" {
				return errors.New("invalid racer")
			}
		}
		if r.Pending != nil {
			if r.Pending.Actor < 0 || r.Pending.Actor >= len(r.Racers) || len(r.Pending.Options) == 0 {
				return errors.New("invalid pending decision")
			}
		}
	}
	if s.Status == "end" && s.Result == nil {
		return errors.New("missing tournament result")
	}
	return nil
}
func (*Plugin) EncodeState(_ context.Context, state game.State) ([]byte, error) {
	s, e := asState(state)
	if e != nil {
		return nil, e
	}
	if e = validateState(s); e != nil {
		return nil, e
	}
	return json.Marshal(s)
}
func (*Plugin) DecodeState(_ context.Context, data []byte) (game.State, error) {
	var s State
	if e := json.Unmarshal(data, &s); e != nil {
		return nil, e
	}
	return &s, validateState(&s)
}
func strictDecode(data []byte, out any) error {
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if e := d.Decode(out); e != nil {
		return e
	}
	var rest any
	if e := d.Decode(&rest); e != io.EOF {
		return errors.New("invalid payload")
	}
	return nil
}
func requireLobby(s *State, id string, owner bool) error {
	if s.Status != "match" || s.Roster[id] == nil || owner && id != s.OwnerID {
		return errors.New("当前不能执行这项房间操作")
	}
	return nil
}
func freeSeat(s *State) int {
	for i := 0; i < s.MaxPlayers; i++ {
		found := false
		for _, p := range s.Roster {
			found = found || p.SeatIndex == i
		}
		if !found {
			return i
		}
	}
	return -1
}
func orderPlayers(s *State) {
	sort.Slice(s.PlayerOrder, func(i, j int) bool {
		return s.Roster[s.PlayerOrder[i]].SeatIndex < s.Roster[s.PlayerOrder[j]].SeatIndex
	})
}
func removePlayer(s *State, id string) {
	delete(s.Roster, id)
	s.PlayerOrder = slices.DeleteFunc(s.PlayerOrder, func(x string) bool { return x == id })
}
func connect(s *State, user, id string) error {
	if id == "" || user == "" {
		return errors.New("缺少玩家身份")
	}
	if p := s.Roster[id]; p != nil {
		if p.AI || p.UserID != user {
			return errors.New("身份不匹配")
		}
		p.Online = true
		return nil
	}
	if s.Status != "match" || len(s.Roster) >= s.MaxPlayers {
		return errors.New("房间当前不能加入")
	}
	for _, p := range s.Roster {
		if p.UserID == user {
			return errors.New("该身份已经入席")
		}
	}
	s.Roster[id] = &Player{UserID: user, PlayerID: id, Online: true, Ready: id == s.OwnerID, SeatIndex: freeSeat(s), Team: []string{}, Used: []string{}, RoundScores: []int{}}
	s.PlayerOrder = append(s.PlayerOrder, id)
	orderPlayers(s)
	return nil
}

func (*Plugin) ApplyCommand(ctx context.Context, state game.State, cmd contracts.RoomCommand) (game.ApplyResult, error) {
	current, e := asState(state)
	if e != nil {
		return game.ApplyResult{}, e
	}
	s := clone(*current)
	data, e := json.Marshal(cmd.Payload)
	if e != nil {
		return game.ApplyResult{}, e
	}
	removed := ""
	oldEvents := 0
	if s.Race != nil {
		oldEvents = len(s.Race.History)
	}
	switch cmd.Type {
	case "connect":
		e = connect(&s, cmd.UserID, cmd.PlayerID)
	case "disconnect":
		if p := s.Roster[cmd.PlayerID]; p != nil {
			p.Online = false
			if s.Status == "match" && cmd.PlayerID != s.OwnerID {
				removePlayer(&s, cmd.PlayerID)
			}
		}
	case "match_ready":
		e = requireLobby(&s, cmd.PlayerID, false)
		var p struct {
			Ready *bool `json:"ready"`
		}
		if e == nil {
			e = strictDecode(data, &p)
		}
		if e == nil {
			if p.Ready == nil || cmd.PlayerID == s.OwnerID && !*p.Ready {
				e = errors.New("invalid readiness")
			} else {
				s.Roster[cmd.PlayerID].Ready = *p.Ready
			}
		}
	case "match_add_ai":
		e = requireLobby(&s, cmd.PlayerID, true)
		if e != nil {
			break
		}
		var req game.AddAIRequest
		req, e = game.DecodeAddAIRequest(data)
		if e != nil {
			break
		}
		seat := freeSeat(&s)
		if req.SeatIndex != nil {
			seat = *req.SeatIndex
		}
		if seat < 0 || seat >= s.MaxPlayers {
			e = errors.New("invalid seat")
			break
		}
		for _, p := range s.Roster {
			if p.SeatIndex == seat {
				e = errors.New("seat occupied")
			}
		}
		if e != nil {
			break
		}
		identity, err := game.ResolveAIIdentity(req.RestorePlayerID, func(id string) bool { return s.Roster[id] != nil }, []string{"阿栗", "波波", "小满", "团团", "米拉"})
		if err != nil {
			e = err
			break
		}
		id := identity.PlayerID
		s.Roster[id] = &Player{PlayerID: id, DisplayName: identity.DisplayName, Online: true, Ready: true, GameReady: true, AI: true, SeatIndex: seat, Team: []string{}, Used: []string{}, RoundScores: []int{}}
		s.PlayerOrder = append(s.PlayerOrder, id)
		orderPlayers(&s)
	case "match_remove_player":
		e = requireLobby(&s, cmd.PlayerID, true)
		var p struct {
			PlayerID string `json:"playerID"`
		}
		if e == nil {
			e = strictDecode(data, &p)
		}
		if e == nil {
			if p.PlayerID == s.OwnerID || s.Roster[p.PlayerID] == nil {
				e = errors.New("invalid remove target")
			} else {
				removed = p.PlayerID
				removePlayer(&s, p.PlayerID)
			}
		}
	case "room_update_settings":
		e = requireLobby(&s, cmd.PlayerID, true)
		var p struct {
			Visibility         string `json:"visibility"`
			DisplayName        string `json:"displayName,omitempty"`
			TurnTimeoutSeconds *int   `json:"turnTimeoutSeconds,omitempty"`
		}
		if e == nil {
			e = strictDecode(data, &p)
		}
		if e == nil {
			if !slices.Contains([]string{"public", "private"}, p.Visibility) || p.TurnTimeoutSeconds != nil && *p.TurnTimeoutSeconds != 120 {
				e = errors.New("invalid settings")
			} else {
				s.Visibility = p.Visibility
			}
		}
	case "match_begin":
		e = requireLobby(&s, cmd.PlayerID, true)
		if e != nil {
			break
		}
		if len(s.Roster) < 3 {
			e = errors.New("至少需要三名参赛玩家")
			break
		}
		for _, p := range s.Roster {
			if !p.Ready || !p.Online {
				e = errors.New("请等待所有玩家准备")
			}
		}
		if e == nil {
			s.Status = "waiting"
			s.Phase = "waiting"
			s.PhaseVersion++
			s.TurnDeadline = cmd.SentAt.Add(30 * time.Second)
			for _, p := range s.Roster {
				p.Ready = p.AI
				p.GameReady = p.AI
			}
		}
	case "game_ready":
		p := s.Roster[cmd.PlayerID]
		if p == nil {
			e = errors.New("玩家未入席")
			break
		}
		if s.Status == "waiting" {
			p.GameReady = true
			p.Ready = true
			all := true
			for _, p := range s.Roster {
				all = all && p.GameReady
			}
			if all {
				startGame(&s, cmd.SentAt)
			}
		}
	case "turn_timeout":
		var p actionPayload
		e = strictDecode(data, &p)
		if e != nil {
			break
		}
		if cmd.ConnectionRef.Valid() || s.TurnDeadline.IsZero() || cmd.SentAt.Before(s.TurnDeadline) || checkAction(&s, p) != nil {
			e = errors.New("timeout stale or reserved")
			break
		}
		if s.Status == "waiting" {
			if cmd.PlayerID != s.OwnerID {
				e = errors.New("invalid timeout actor")
			} else {
				startGame(&s, cmd.SentAt)
			}
		} else {
			e = automaticStep(&s, cmd.PlayerID)
		}
	default:
		var p actionPayload
		e = strictDecode(data, &p)
		if e == nil {
			e = applyAction(&s, cmd.PlayerID, cmd.Type, p)
		}
	}
	if e != nil {
		return game.ApplyResult{}, e
	}
	if (s.Status != current.Status || s.TurnNumber != current.TurnNumber || s.Status == "play" && s.PhaseVersion != current.PhaseVersion) && cmd.SentAt.IsZero() {
		return game.ApplyResult{}, errors.New("command time required")
	}
	if s.Status == "play" && (s.PhaseVersion != current.PhaseVersion || s.Phase != current.Phase) {
		s.TurnDeadline = cmd.SentAt.Add(turnTimeout)
	}
	if e = validateState(&s); e != nil {
		return game.ApplyResult{}, e
	}
	if s.Race != nil {
		start := oldEvents
		if current.Race == nil || current.Race.Lap != s.Race.Lap {
			start = 0
		}
		for _, event := range s.Race.History[start:] {
			id := ""
			if event.Actor != nil {
				id = s.PlayerOrder[*event.Actor]
			}
			if e = gamelog.FromContext(ctx).AppendOperation(ctx, game.OperationEvent{Type: event.Kind, PlayerID: id, Visibility: game.LogPublic, Payload: event}); e != nil {
				return game.ApplyResult{}, e
			}
		}
	}

	out := game.ApplyResult{Status: s.Status, Finished: s.Status == "end"}
	if removed != "" {
		out.Effects = []game.DeliveryEffect{{Audience: game.AudiencePlayer, TargetPlayerID: removed, Reliable: true, CloseAfter: true, Payload: contracts.ErrorMessage{Type: contracts.MessageTypeError, Code: "REMOVED", Message: "你已被移出房间"}}}
	}
	for _, id := range eligibleActors(&s) {
		if s.Roster[id].AI {
			safe := aiState(&s, id)
			fallback, err := chooseAction(safe, id)
			if err == nil {
				pacing := game.AIPacingDecision
				if s.Phase == "race" && s.Race.Pending != nil && (s.Race.Pending.Kind == "modify" || s.Race.Pending.Kind == "reroll") {
					pacing = game.AIPacingFollowup
				}
				out.AIRequests = append(out.AIRequests, game.AIRequest{
					RoomID: s.RoomID, GameType: GameType, PlayerID: id, State: safe,
					Pacing: pacing, Deadline: s.TurnDeadline,
					DecisionKey: fmt.Sprintf("hunao:%s:%d:%d:%s", s.Phase, s.TurnNumber, s.PhaseVersion, id),
					Timeout:     750 * time.Millisecond, FallbackCommand: &fallback,
				})
			}
		}
	}
	*current = s
	return out, nil
}
func eligibleActors(s *State) []string {
	if s.Status != "play" {
		return nil
	}
	if id := currentActor(s); id != "" {
		return []string{id}
	}
	out := []string{}
	for _, id := range s.PlayerOrder {
		p := s.Roster[id]
		if s.Phase == "lineup" && p.Lineup == "" || s.Phase == "race-result" && !p.NextReady {
			out = append(out, id)
		}
	}
	return out
}
func turnPayload(s *State) actionPayload {
	return actionPayload{TurnNumber: ptr(s.TurnNumber), PhaseVersion: ptr(s.PhaseVersion)}
}
func (*Plugin) PendingCommands(_ context.Context, state game.State) ([]game.ScheduledCommand, error) {
	s, e := asState(state)
	if e != nil {
		return nil, e
	}
	out := []game.ScheduledCommand{}
	if s.TurnDeadline.IsZero() || s.Status == "match" || s.Status == "end" {
		return out, nil
	}
	ids := eligibleActors(s)
	if s.Status == "waiting" {
		ids = []string{s.OwnerID}
	}
	for _, id := range ids {
		out = append(out, game.ScheduledCommand{Key: fmt.Sprintf("hunao:%d:%d:%s", s.TurnNumber, s.PhaseVersion, id), ExecuteAt: s.TurnDeadline, PlayerID: id, Type: "turn_timeout", Payload: turnPayload(s)})
	}
	return out, nil
}

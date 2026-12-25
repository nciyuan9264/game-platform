package tickettoride

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
	"github.com/nciyuan9264/game-platform/internal/gamelog"
)

const turnTimeout = 120 * time.Second

var aiNames = []string{"阿麦", "栗子", "小野", "阿岚"}

type Plugin struct{}

func Definition() game.Definition {
	p := &Plugin{}
	return game.Definition{GameType: GameType, Version: EngineVersion, DefaultMaxPlayers: 5, Engine: p, AI: p, Scheduler: p, History: p, LegacyReplay: p}
}
func (*Plugin) GameType() string { return GameType }
func (*Plugin) Version() string  { return EngineVersion }
func (*Plugin) InitRoom(_ context.Context, cfg game.RoomConfig) (game.State, error) {
	n := cfg.MaxPlayers
	if n == 0 {
		n = 5
	}
	visibility := cfg.Visibility
	if visibility == "" {
		visibility = "public"
	}
	s := &State{RoomID: cfg.RoomID, OwnerID: cfg.OwnerPlayerID, Status: StatusMatch, MaxPlayers: n, Visibility: visibility, MatchRoundNo: max(1, cfg.RoundNo), RandomSeed: cfg.RandomSeed, Roster: map[string]*Player{}, PlayerOrder: []string{}, Claims: map[string]string{}, Deck: []int{}, Discard: []int{}, Market: []int{}, TicketDeck: []string{}, InitialOffers: map[string][]string{}, PendingTickets: []string{}, Log: []Action{}}
	if s.RandomSeed == 0 || n < 2 || n > 5 {
		return nil, errors.New("Ticket to Ride requires a private seed and two to five seats")
	}
	for c := 0; c < 9; c++ {
		count := 12
		if c == 8 {
			count = 14
		}
		for i := 0; i < count; i++ {
			s.Deck = append(s.Deck, c)
		}
	}
	for _, t := range catalog.Tickets {
		s.TicketDeck = append(s.TicketDeck, t.ID)
	}
	shuffle(s, s.Deck)
	shuffle(s, s.TicketDeck)
	return s, validateState(s)
}
func asState(state game.State) (*State, error) {
	s, ok := state.(*State)
	if !ok || s == nil {
		return nil, errors.New("invalid Ticket to Ride state type")
	}
	return s, nil
}
func (*Plugin) EncodeState(_ context.Context, state game.State) ([]byte, error) {
	s, err := asState(state)
	if err != nil {
		return nil, err
	}
	if err = validateState(s); err != nil {
		return nil, err
	}
	return json.Marshal(s)
}
func (*Plugin) DecodeState(_ context.Context, data []byte) (game.State, error) {
	var s State
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, err
	}
	if err := validateState(&s); err != nil {
		return nil, err
	}
	return &s, nil
}
func (*Plugin) RandomSeed(_ context.Context, state game.State) (uint64, error) {
	s, err := asState(state)
	if err != nil {
		return 0, err
	}
	return s.RandomSeed, nil
}
func (*Plugin) RoomMetadata(_ context.Context, state game.State) (game.RoomMetadata, error) {
	s, err := asState(state)
	if err != nil {
		return game.RoomMetadata{}, err
	}
	return game.RoomMetadata{Visibility: s.Visibility, TurnTimeoutSeconds: 120}, nil
}
func (*Plugin) Progress(_ context.Context, state game.State) (game.RoomProgress, error) {
	_, err := asState(state)
	return game.RoomProgress{}, err
}
func (*Plugin) Roster(_ context.Context, state game.State) ([]game.RosterPlayer, error) {
	s, err := asState(state)
	if err != nil {
		return nil, err
	}
	out := []game.RosterPlayer{}
	for _, id := range s.PlayerOrder {
		p := s.Roster[id]
		name := ""
		if p.AI {
			name = p.DisplayName
		}
		out = append(out, game.RosterPlayer{UserID: p.UserID, PlayerID: id, DisplayName: name, Online: p.Online, IsAI: p.AI, SeatIndex: p.SeatIndex, Ready: p.Ready})
	}
	return out, nil
}
func (*Plugin) ObserveHumanPresence(_ context.Context, state game.State, hasHuman bool) (game.HumanPresenceCheck, error) {
	s, err := asState(state)
	if err != nil {
		return game.HumanPresenceCheck{}, err
	}
	if hasHuman {
		s.NoHumanChecks = 0
	} else {
		s.NoHumanChecks++
	}
	return game.HumanPresenceCheck{ConsecutiveEmpty: s.NoHumanChecks, Limit: 3, ShouldClose: s.NoHumanChecks >= 3}, nil
}
func (*Plugin) PrepareNextMatch(_ context.Context, previous, next game.State) error {
	if _, err := asState(previous); err != nil {
		return err
	}
	_, err := asState(next)
	return err
}
func (*Plugin) ResetAutomationState(_ context.Context, state game.State) error {
	_, err := asState(state)
	return err
}
func decode(data []byte, out any) error {
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return errors.New("payload is required")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(out); err != nil {
		return errors.New("invalid Ticket to Ride payload")
	}
	return nil
}
func requireLobby(s *State, id string, owner bool) error {
	if s.Status != StatusMatch || s.Roster[id] == nil || owner && s.OwnerID != id {
		return errors.New("当前不能操作准备房间")
	}
	return nil
}
func freeSeat(s *State) int {
	for i := 0; i < s.MaxPlayers; i++ {
		free := true
		for _, p := range s.Roster {
			if p.SeatIndex == i {
				free = false
			}
		}
		if free {
			return i
		}
	}
	return s.MaxPlayers
}
func orderPlayers(s *State) {
	sort.SliceStable(s.PlayerOrder, func(i, j int) bool {
		return s.Roster[s.PlayerOrder[i]].SeatIndex < s.Roster[s.PlayerOrder[j]].SeatIndex
	})
}
func removePlayer(s *State, id string) {
	delete(s.Roster, id)
	ids := []string{}
	for _, other := range s.PlayerOrder {
		if other != id {
			ids = append(ids, other)
		}
	}
	s.PlayerOrder = ids
}
func connect(s *State, user, id string) error {
	if p := s.Roster[id]; p != nil {
		if p.AI || p.UserID != user {
			return errors.New("player identity mismatch")
		}
		p.Online = true
		return nil
	}
	if s.Status != StatusMatch || user == "" || id == "" || freeSeat(s) == s.MaxPlayers {
		return errors.New("当前房间无法接纳玩家")
	}
	for _, p := range s.Roster {
		if p.UserID == user {
			return errors.New("玩家已入席")
		}
	}
	s.Roster[id] = &Player{UserID: user, PlayerID: id, Online: true, Ready: id == s.OwnerID, SeatIndex: freeSeat(s), Trains: 45, Tickets: []string{}}
	s.PlayerOrder = append(s.PlayerOrder, id)
	orderPlayers(s)
	return nil
}
func begin(s *State, id string) error {
	if err := requireLobby(s, id, true); err != nil {
		return err
	}
	if len(s.Roster) < 2 {
		return errors.New("至少需要两位玩家")
	}
	for _, p := range s.Roster {
		if !p.Ready || !p.Online {
			return errors.New("请等待所有玩家准备就绪")
		}
	}
	for _, p := range s.Roster {
		p.GameReady = p.AI
		p.Ready = p.AI
	}
	s.Status = StatusWaiting
	return nil
}
func readyGame(s *State, id string, at time.Time) error {
	p := s.Roster[id]
	if p == nil {
		return errors.New("玩家未入席")
	}
	if s.Status != StatusWaiting {
		return nil
	}
	p.GameReady = true
	p.Ready = true
	for _, other := range s.Roster {
		if !other.GameReady {
			return nil
		}
	}
	s.GameStartTime = at.UTC()
	startGame(s)
	return nil
}
func arm(s *State, at time.Time) {
	s.TurnDeadline = time.Time{}
	if s.Status == StatusMatch || s.Status == StatusEnd {
		return
	}
	duration := turnTimeout
	if s.Status == StatusWaiting {
		duration = 30 * time.Second
	}
	s.TurnDeadline = at.Add(duration)
}
func checkAction(s *State, id string, p actionPayload) error {
	if s.Roster[id] == nil || p.TurnNumber == nil || p.PhaseVersion == nil || *p.TurnNumber != s.TurnNumber || *p.PhaseVersion != s.PhaseVersion {
		return errors.New("操作已过期，请同步最新牌局")
	}
	return nil
}
func (p *Plugin) ApplyCommand(ctx context.Context, state game.State, cmd contracts.RoomCommand) (game.ApplyResult, error) {
	current, err := asState(state)
	if err != nil {
		return game.ApplyResult{}, err
	}
	s := cloneState(current)
	data, err := json.Marshal(cmd.Payload)
	if err != nil {
		return game.ApplyResult{}, err
	}
	removed := ""
	switch cmd.Type {
	case "connect":
		err = connect(s, cmd.UserID, cmd.PlayerID)
	case "disconnect":
		if player := s.Roster[cmd.PlayerID]; player != nil {
			player.Online = false
			if s.Status == StatusMatch && cmd.PlayerID != s.OwnerID {
				removePlayer(s, cmd.PlayerID)
			}
		}
	case "match_ready":
		err = requireLobby(s, cmd.PlayerID, false)
		var v struct {
			Ready *bool `json:"ready"`
		}
		if err == nil {
			err = decode(data, &v)
		}
		if err == nil {
			if v.Ready == nil || cmd.PlayerID == s.OwnerID && !*v.Ready {
				err = errors.New("invalid readiness")
			} else {
				s.Roster[cmd.PlayerID].Ready = *v.Ready
			}
		}
	case "match_add_ai":
		err = requireLobby(s, cmd.PlayerID, true)
		if err != nil {
			break
		}
		v, e := game.DecodeAddAIRequest(data)
		if e != nil {
			err = e
			break
		}
		seat := freeSeat(s)
		if v.SeatIndex != nil {
			seat = *v.SeatIndex
		}
		if seat < 0 || seat >= s.MaxPlayers {
			err = errors.New("invalid seat")
			break
		}
		for _, player := range s.Roster {
			if player.SeatIndex == seat {
				err = errors.New("seat is occupied")
			}
		}
		if err != nil {
			break
		}
		identity, e := game.ResolveAIIdentity(v.RestorePlayerID, func(id string) bool { return s.Roster[id] != nil }, aiNames)
		if e != nil {
			err = e
			break
		}
		s.Roster[identity.PlayerID] = &Player{PlayerID: identity.PlayerID, DisplayName: identity.DisplayName, Online: true, Ready: true, GameReady: true, AI: true, SeatIndex: seat, Trains: 45, Tickets: []string{}}
		s.PlayerOrder = append(s.PlayerOrder, identity.PlayerID)
		orderPlayers(s)
	case "match_remove_player":
		err = requireLobby(s, cmd.PlayerID, true)
		var v struct {
			PlayerID string `json:"playerID"`
		}
		if err == nil {
			err = decode(data, &v)
		}
		if err == nil {
			if v.PlayerID == s.OwnerID || s.Roster[v.PlayerID] == nil {
				err = errors.New("invalid remove target")
			} else {
				removed = v.PlayerID
				removePlayer(s, v.PlayerID)
			}
		}
	case "room_update_settings":
		err = requireLobby(s, cmd.PlayerID, true)
		var v struct {
			Visibility         string `json:"visibility"`
			DisplayName        string `json:"displayName,omitempty"`
			TurnTimeoutSeconds *int   `json:"turnTimeoutSeconds,omitempty"`
		}
		if err == nil {
			err = decode(data, &v)
		}
		if err == nil {
			if v.Visibility != "public" && v.Visibility != "private" || v.TurnTimeoutSeconds != nil && *v.TurnTimeoutSeconds != 120 {
				err = errors.New("invalid Ticket to Ride settings")
			} else {
				s.Visibility = v.Visibility
			}
		}
	case "match_begin":
		err = begin(s, cmd.PlayerID)
	case "game_ready":
		err = readyGame(s, cmd.PlayerID, cmd.SentAt)
	case "turn_timeout":
		var v actionPayload
		err = decode(data, &v)
		if err != nil || cmd.ConnectionRef.Valid() || s.TurnDeadline.IsZero() || cmd.SentAt.Before(s.TurnDeadline) {
			err = errors.New("timeout is stale or reserved")
			break
		}
		if err = checkAction(s, cmd.PlayerID, v); err != nil {
			break
		}
		if s.Status == StatusWaiting {
			if cmd.PlayerID != s.OwnerID {
				err = errors.New("invalid waiting timeout")
				break
			}
			for _, v := range s.Roster {
				v.GameReady = true
				v.Ready = true
			}
			s.GameStartTime = cmd.SentAt.UTC()
			startGame(s)
		} else {
			choice, e := chooseAction(ctx, decisionState(s, cmd.PlayerID), cmd.PlayerID)
			if e != nil {
				err = e
				break
			}
			err = applyAction(s, cmd.PlayerID, choice.Type, choice.Payload.(actionPayload))
		}

	default:
		var v actionPayload
		err = decode(data, &v)
		if err == nil {
			err = applyAction(s, cmd.PlayerID, cmd.Type, v)
		}
	}
	if err != nil {
		return game.ApplyResult{}, err
	}
	s.PhaseVersion++
	if s.Status == StatusEnd || current.Status == StatusMatch && s.Status == StatusWaiting || current.Status == StatusWaiting && s.Status != StatusWaiting || s.CurrentPlayer != current.CurrentPlayer || s.TurnNumber != current.TurnNumber {
		if cmd.SentAt.IsZero() {
			return game.ApplyResult{}, errors.New("command time is required")
		}
		arm(s, cmd.SentAt.UTC())
	}
	if err = validateState(s); err != nil {
		return game.ApplyResult{}, err
	}
	for _, event := range s.Log[len(current.Log):] {
		if err = gamelog.FromContext(ctx).AppendOperation(ctx, game.OperationEvent{Type: event.Kind, PlayerID: event.PlayerID, Visibility: game.LogPublic, Payload: event}); err != nil {
			return game.ApplyResult{}, err
		}
	}
	out := game.ApplyResult{Status: s.Status, Finished: s.Status == StatusEnd}
	if removed != "" {
		out.Effects = []game.DeliveryEffect{{Audience: game.AudiencePlayer, TargetPlayerID: removed, Reliable: true, CloseAfter: true, Payload: contracts.ErrorMessage{Type: contracts.MessageTypeError, Code: "REMOVED", Message: "你已被移出房间"}}}
	}
	if player := s.Roster[s.CurrentPlayer]; player != nil && player.AI && s.Status != StatusEnd && s.Status != StatusMatch && s.Status != StatusWaiting {
		view := decisionState(s, s.CurrentPlayer)
		fallback, e := chooseAction(context.Background(), view, s.CurrentPlayer)
		if e == nil {
			pacing := game.AIPacingDecision
			if s.Status == StatusDraw || s.Status == StatusTickets {
				pacing = game.AIPacingFollowup
			}
			out.AIRequests = append(out.AIRequests, game.AIRequest{RoomID: s.RoomID, GameType: GameType, PlayerID: s.CurrentPlayer, State: view, Pacing: pacing, DecisionKey: fmt.Sprintf("tickettoride:%d:%d:%s", s.TurnNumber, s.PhaseVersion, s.CurrentPlayer), Deadline: s.TurnDeadline, Timeout: 750 * time.Millisecond, FallbackCommand: &fallback})
		}
	}

	*current = *s
	return out, nil
}
func (*Plugin) PendingCommands(_ context.Context, state game.State) ([]game.ScheduledCommand, error) {
	s, err := asState(state)
	if err != nil {
		return nil, err
	}
	out := []game.ScheduledCommand{}
	if s.TurnDeadline.IsZero() {
		return out, nil
	}
	ids := []string{s.CurrentPlayer}
	if s.Status == StatusWaiting {
		ids = []string{s.OwnerID}
	}

	for _, id := range ids {
		out = append(out, game.ScheduledCommand{Key: fmt.Sprintf("tickettoride:%d:%d:%s", s.TurnNumber, s.PhaseVersion, id), ExecuteAt: s.TurnDeadline, PlayerID: id, Type: "turn_timeout", Payload: turnPayload(s)})
	}
	return out, nil
}
func turnPayload(s *State) actionPayload {
	turn, version := s.TurnNumber, s.PhaseVersion
	return actionPayload{TurnNumber: &turn, PhaseVersion: &version}
}

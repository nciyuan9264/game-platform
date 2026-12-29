package carcassonne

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
)

const (
	GameType            = "carcassonne"
	EngineVersion       = "carcassonne-v1"
	ReplaySchemaVersion = 1
	CommandPlace        = "game_place_tile"
	CommandClaim        = "game_place_meeple"
	CommandNextTurn     = "game_next_turn"
	CommandTimeout      = "turn_timeout"
	CommandTransition   = "phase_timeout"
	turnTimeout         = 60 * time.Second
	transitionTimeout   = 6 * time.Second
)

var aiNames = []string{"苔苔", "阿麦", "小蓝", "山丘"}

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
	s := &State{RoomID: cfg.RoomID, OwnerID: cfg.OwnerPlayerID, Status: StatusMatch, MaxPlayers: n, Visibility: visibility, MatchRoundNo: max(1, cfg.RoundNo), RandomSeed: cfg.RandomSeed, Roster: map[string]*Player{}, PlayerOrder: []string{}, Board: []Tile{}, Claims: []Claim{}, Deck: []string{}, Discard: []string{}, Awards: []Award{}, Log: []Action{}}
	if err := validateState(s); err != nil {
		return nil, err
	}
	return s, nil
}
func asState(state game.State) (*State, error) {
	s, ok := state.(*State)
	if !ok || s == nil {
		return nil, errors.New("invalid Carcassonne state type")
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
	return game.RoomMetadata{Visibility: s.Visibility, TurnTimeoutSeconds: 60}, nil
}
func (*Plugin) Progress(_ context.Context, state game.State) (game.RoomProgress, error) {
	_, err := asState(state)
	if err != nil {
		return game.RoomProgress{}, err
	}
	s, _ := asState(state)
	if s.GameStartTime.IsZero() {
		return game.RoomProgress{}, nil
	}
	return game.RoomProgress{Current: s.DrawIndex, Total: 71}, nil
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
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(out); err != nil {
		return errors.New("invalid Carcassonne payload")
	}
	return nil
}
func requireLobby(s *State, actor string, owner bool) error {
	if s.Status != StatusMatch || s.Roster[actor] == nil || (owner && actor != s.OwnerID) {
		return errors.New("preparation command is not allowed")
	}
	return nil
}
func freeSeat(s *State) int {
	for i := 0; i < s.MaxPlayers; i++ {
		free := true
		for _, p := range s.Roster {
			free = free && p.SeatIndex != i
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
		return errors.New("room cannot accept this player")
	}
	for _, p := range s.Roster {
		if p.UserID == user {
			return errors.New("user already seated")
		}
	}
	s.Roster[id] = &Player{UserID: user, PlayerID: id, Online: true, Ready: id == s.OwnerID, SeatIndex: freeSeat(s), Supply: 7, Breakdown: map[string]int{"city": 0, "road": 0, "monastery": 0, "field": 0}}
	s.PlayerOrder = append(s.PlayerOrder, id)
	orderPlayers(s)
	return nil
}
func begin(s *State, id string) error {
	if err := requireLobby(s, id, true); err != nil {
		return err
	}
	if len(s.Roster) < 2 {
		return errors.New("Carcassonne requires two to five players")
	}
	for _, p := range s.Roster {
		if !p.Ready || !p.Online {
			return errors.New("all players must be ready and online")
		}
	}
	for _, p := range s.Roster {
		p.Ready = p.AI
		p.GameReady = p.AI
	}
	s.Status = StatusWaiting
	return nil
}
func readyGame(s *State, id string, at time.Time) error {
	p := s.Roster[id]
	if p == nil {
		return errors.New("player is not seated")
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
	if at.IsZero() {
		return errors.New("command time is required")
	}
	s.GameStartTime = at.UTC()
	start(s)
	return nil
}
func arm(s *State, at time.Time) {
	s.TurnDeadline = time.Time{}
	s.TransitionDeadline = time.Time{}
	if (s.Status == StatusPlace || s.Status == StatusClaim) && !s.Roster[s.CurrentPlayer].AI {
		s.TurnDeadline = at.Add(turnTimeout)
	}
	if s.Status == StatusScore {
		s.TransitionDeadline = at.Add(transitionTimeout)
	}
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
	refresh := false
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
			if v.Ready == nil || (cmd.PlayerID == s.OwnerID && !*v.Ready) {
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
		s.Roster[identity.PlayerID] = &Player{PlayerID: identity.PlayerID, DisplayName: identity.DisplayName, Online: true, Ready: true, GameReady: true, AI: true, SeatIndex: seat, Supply: 7, Breakdown: map[string]int{"city": 0, "road": 0, "monastery": 0, "field": 0}}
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
			if v.Visibility != "public" && v.Visibility != "private" || v.TurnTimeoutSeconds != nil && *v.TurnTimeoutSeconds != 60 {
				err = errors.New("invalid Carcassonne room settings")
			} else {
				s.Visibility = v.Visibility
			}
		}
	case "match_begin":
		err = begin(s, cmd.PlayerID)
	case "game_ready":
		err = readyGame(s, cmd.PlayerID, cmd.SentAt)
		refresh = s.Status != current.Status
	case CommandPlace:
		var v struct {
			X          *int `json:"x"`
			Y          *int `json:"y"`
			Rot        *int `json:"rot"`
			TurnNumber *int `json:"turnNumber"`
		}
		err = decode(data, &v)
		if err == nil {
			if v.X == nil || v.Y == nil || v.Rot == nil || v.TurnNumber == nil {
				err = errors.New("placement fields required")
			} else {
				err = place(s, cmd.PlayerID, Move{*v.X, *v.Y, *v.Rot, *v.TurnNumber}, s.Roster[cmd.PlayerID] != nil && s.Roster[cmd.PlayerID].AI)
			}
		}
	case CommandClaim:
		var v struct {
			Feature    *string `json:"feature"`
			TurnNumber *int    `json:"turnNumber"`
		}
		err = decode(data, &v)
		if err == nil {
			if v.Feature == nil || v.TurnNumber == nil {
				err = errors.New("claim fields required")
			} else {
				err = claim(s, cmd.PlayerID, ClaimMove{*v.Feature, *v.TurnNumber}, s.Roster[cmd.PlayerID] != nil && s.Roster[cmd.PlayerID].AI)
				refresh = true
			}
		}
	case CommandNextTurn:
		var v struct {
			TurnNumber *int `json:"turnNumber"`
		}
		err = decode(data, &v)
		if err == nil {
			if cmd.PlayerID != s.CurrentPlayer || v.TurnNumber == nil || *v.TurnNumber != s.TurnNumber {
				err = errors.New("next turn is stale or unavailable")
			} else {
				err = nextTurn(s)
				refresh = true
			}
		}
	case CommandTimeout, CommandTransition:
		var v struct {
			TurnNumber int `json:"turnNumber"`
		}
		err = decode(data, &v)
		deadline := s.TurnDeadline
		if cmd.Type == CommandTransition {
			deadline = s.TransitionDeadline
		}
		if cmd.ConnectionRef.Valid() || err != nil || cmd.PlayerID != s.CurrentPlayer || v.TurnNumber != s.TurnNumber || deadline.IsZero() || cmd.SentAt.Before(deadline) {
			err = errors.New("timeout is stale or reserved")
			break
		}
		if cmd.Type == CommandTransition {
			err = nextTurn(s)
		} else if s.Status == StatusPlace {
			var move Move
			move, err = choosePlacement(ctx, s, cmd.PlayerID)
			if err == nil {
				err = place(s, cmd.PlayerID, move, true)
			}
			if err == nil {
				err = claim(s, cmd.PlayerID, chooseClaim(s, cmd.PlayerID), true)
			}
		} else if s.Status == StatusClaim {
			err = claim(s, cmd.PlayerID, chooseClaim(s, cmd.PlayerID), true)
		} else {
			err = errors.New("no timed task")
		}
		refresh = true
	default:
		err = fmt.Errorf("unsupported Carcassonne command %q", cmd.Type)
	}
	if err != nil {
		return game.ApplyResult{}, err
	}
	if refresh {
		if cmd.SentAt.IsZero() {
			return game.ApplyResult{}, errors.New("command time is required")
		}
		arm(s, cmd.SentAt.UTC())
	}
	if err = validateState(s); err != nil {
		return game.ApplyResult{}, err
	}
	*current = *s
	out := game.ApplyResult{Status: s.Status, Finished: s.Status == StatusEnd}
	if removed != "" {
		out.Effects = []game.DeliveryEffect{{Audience: game.AudiencePlayer, TargetPlayerID: removed, Reliable: true, CloseAfter: true, Payload: contracts.ErrorMessage{Type: contracts.MessageTypeError, Code: "REMOVED", Message: "你已被移出房间"}}}
	}
	if s.Status == StatusPlace || s.Status == StatusClaim {
		if s.Roster[s.CurrentPlayer].AI {
			fallback, e := chooseCommand(context.Background(), s, s.CurrentPlayer)
			if e != nil {
				return game.ApplyResult{}, e
			}
			pacing := game.AIPacingDecision
			if s.Status == StatusClaim {
				pacing = game.AIPacingFollowup
			}
			out.AIRequests = []game.AIRequest{{RoomID: s.RoomID, GameType: GameType, PlayerID: s.CurrentPlayer, State: cloneState(s), Pacing: pacing, DecisionKey: fmt.Sprintf("carcassonne:%d:%s:%s", s.TurnNumber, s.Status, s.CurrentPlayer), Deadline: s.TurnDeadline, Timeout: 750 * time.Millisecond, FallbackCommand: &fallback}}
		}
	}
	return out, nil
}
func (*Plugin) PendingCommands(_ context.Context, state game.State) ([]game.ScheduledCommand, error) {
	s, err := asState(state)
	if err != nil {
		return nil, err
	}
	out := []game.ScheduledCommand{}
	if !s.TurnDeadline.IsZero() {
		out = append(out, game.ScheduledCommand{Key: fmt.Sprintf("turn:%d:%s", s.TurnNumber, s.CurrentPlayer), ExecuteAt: s.TurnDeadline, PlayerID: s.CurrentPlayer, Type: CommandTimeout, Payload: map[string]any{"turnNumber": s.TurnNumber}})
	}
	if !s.TransitionDeadline.IsZero() {
		out = append(out, game.ScheduledCommand{Key: fmt.Sprintf("score:%d", s.TurnNumber), ExecuteAt: s.TransitionDeadline, PlayerID: s.CurrentPlayer, Type: CommandTransition, Payload: map[string]any{"turnNumber": s.TurnNumber}})
	}
	return out, nil
}

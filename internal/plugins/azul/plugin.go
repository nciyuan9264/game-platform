package azul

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
	GameType            = "azul"
	EngineVersion       = "azul-v2"
	ReplaySchemaVersion = 1
	CommandTake         = "game_take_tiles"
	CommandNextRound    = "game_next_round"
	CommandTimeout      = "turn_timeout"
	CommandTransition   = "phase_timeout"
	turnTimeout         = 60 * time.Second
	transitionTimeout   = 12 * time.Second
)

var aiNames = []string{"诺拉", "南风", "阿禾"}

type Plugin struct{}

func Definition() game.Definition {
	p := &Plugin{}
	return game.Definition{GameType: GameType, Version: EngineVersion, DefaultMaxPlayers: 4, Engine: p, AI: p, Scheduler: p, History: p, LegacyReplay: p}
}
func (*Plugin) GameType() string { return GameType }
func (*Plugin) Version() string  { return EngineVersion }
func (*Plugin) InitRoom(_ context.Context, cfg game.RoomConfig) (game.State, error) {
	n := cfg.MaxPlayers
	if n == 0 {
		n = 4
	}
	visibility := cfg.Visibility
	if visibility == "" {
		visibility = "public"
	}
	s := &State{RoomID: cfg.RoomID, OwnerID: cfg.OwnerPlayerID, Status: StatusMatch, MaxPlayers: n, Visibility: visibility, MatchRoundNo: max(1, cfg.RoundNo), RandomSeed: cfg.RandomSeed, Roster: map[string]*Player{}, PlayerOrder: []string{}, Factories: [][]int{}, Center: []int{}, Bag: []int{}, Discard: []int{}, RoundResults: map[string]RoundResult{}, Log: []Action{}}
	if err := validateState(s); err != nil {
		return nil, err
	}
	return s, nil
}
func asState(state game.State) (*State, error) {
	s, ok := state.(*State)
	if !ok || s == nil {
		return nil, errors.New("invalid Azul state type")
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
	// Existing rooms may have saved the old automatic transition deadline.
	if s.Status == StatusRoundResult && len(roundHumans(&s)) > 0 {
		s.TransitionDeadline = time.Time{}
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
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(out); err != nil {
		return errors.New("invalid Azul payload")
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
	s.Roster[id] = &Player{UserID: user, PlayerID: id, Online: true, Ready: id == s.OwnerID, SeatIndex: freeSeat(s), Board: emptyBoard()}
	s.PlayerOrder = append(s.PlayerOrder, id)
	orderPlayers(s)
	return nil
}
func begin(s *State, id string) error {
	if err := requireLobby(s, id, true); err != nil {
		return err
	}
	if len(s.Roster) < 2 {
		return errors.New("Azul requires two to four players")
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
	s.Round = 1
	s.TurnNumber = 1
	s.CurrentPlayer = s.PlayerOrder[(s.MatchRoundNo-1)%len(s.PlayerOrder)]
	s.NextStarter = s.CurrentPlayer
	for color := 0; color < 5; color++ {
		for i := 0; i < 20; i++ {
			s.Bag = append(s.Bag, color)
		}
	}
	shuffle(s, s.Bag)
	deal(s)
	s.Status = StatusDraft
	return nil
}
func arm(s *State, at time.Time) {
	s.TurnDeadline = time.Time{}
	s.TransitionDeadline = time.Time{}
	if s.Status == StatusDraft && !s.Roster[s.CurrentPlayer].AI {
		s.TurnDeadline = at.Add(turnTimeout)
	}
	if s.Status == StatusRoundResult && len(roundHumans(s)) == 0 {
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
		s.Roster[identity.PlayerID] = &Player{PlayerID: identity.PlayerID, DisplayName: identity.DisplayName, Online: true, Ready: true, GameReady: true, AI: true, SeatIndex: seat, Board: emptyBoard()}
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
				err = errors.New("invalid Azul room settings")
			} else {
				s.Visibility = v.Visibility
			}
		}
	case "match_begin":
		err = begin(s, cmd.PlayerID)
	case "game_ready":
		err = readyGame(s, cmd.PlayerID, cmd.SentAt)
		refresh = s.Status != current.Status
	case CommandTake:
		var v struct {
			Source *int `json:"source"`
			Color  *int `json:"color"`
			Row    *int `json:"row"`
		}
		err = decode(data, &v)
		if err == nil {
			if v.Source == nil || v.Color == nil || v.Row == nil {
				err = errors.New("source, color and row are required")
			} else {
				err = takeTiles(s, cmd.PlayerID, TakeTiles{*v.Source, *v.Color, *v.Row}, s.Roster[cmd.PlayerID] != nil && s.Roster[cmd.PlayerID].AI)
				refresh = true
			}
		}
	case CommandNextRound:
		err = confirmNextRound(s, cmd.PlayerID)
		refresh = s.Status != current.Status
	case CommandTimeout:
		var v struct {
			TurnNumber int `json:"turnNumber"`
		}
		err = decode(data, &v)
		if cmd.ConnectionRef.Valid() || err != nil || s.Status != StatusDraft || cmd.PlayerID != s.CurrentPlayer || v.TurnNumber != s.TurnNumber || s.TurnDeadline.IsZero() || cmd.SentAt.Before(s.TurnDeadline) {
			err = errors.New("timeout command is stale or reserved")
			break
		}
		move, e := chooseMove(ctx, s, cmd.PlayerID)
		if e != nil {
			err = e
			break
		}
		err = takeTiles(s, cmd.PlayerID, move, true)
		refresh = true
	case CommandTransition:
		var v struct {
			Round int `json:"round"`
		}
		err = decode(data, &v)
		if cmd.ConnectionRef.Valid() || err != nil || s.Status != StatusRoundResult || len(roundHumans(s)) > 0 || v.Round != s.Round || s.TransitionDeadline.IsZero() || cmd.SentAt.Before(s.TransitionDeadline) {
			err = errors.New("transition command is stale or reserved")
			break
		}
		err = nextRound(s)
		refresh = true
	default:
		err = fmt.Errorf("unsupported Azul command %q", cmd.Type)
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
	if s.Status == StatusDraft && s.Roster[s.CurrentPlayer].AI {
		move, _ := chooseMove(context.Background(), s, s.CurrentPlayer)
		fallback := contracts.RoomCommand{Type: CommandTake, PlayerID: s.CurrentPlayer, Payload: move}
		out.AIRequests = []game.AIRequest{{RoomID: s.RoomID, GameType: GameType, PlayerID: s.CurrentPlayer, State: cloneState(s), Pacing: game.AIPacingDecision, DecisionKey: fmt.Sprintf("azul:%d:%d:%s", s.Round, s.TurnNumber, s.CurrentPlayer), Deadline: s.TurnDeadline, Timeout: 750 * time.Millisecond, FallbackCommand: &fallback}}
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
		out = append(out, game.ScheduledCommand{Key: fmt.Sprintf("draft:%d:%d:%s", s.Round, s.TurnNumber, s.CurrentPlayer), ExecuteAt: s.TurnDeadline, PlayerID: s.CurrentPlayer, Type: CommandTimeout, Payload: map[string]any{"turnNumber": s.TurnNumber}})
	}
	if !s.TransitionDeadline.IsZero() && len(roundHumans(s)) == 0 {
		out = append(out, game.ScheduledCommand{Key: fmt.Sprintf("round:%d", s.Round), ExecuteAt: s.TransitionDeadline, PlayerID: s.OwnerID, Type: CommandTransition, Payload: map[string]any{"round": s.Round}})
	}
	return out, nil
}

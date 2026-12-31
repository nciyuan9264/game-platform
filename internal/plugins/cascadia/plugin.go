package cascadia

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"time"

	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
)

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
	timeout := cfg.TurnTimeoutSeconds
	if timeout == 0 {
		timeout = 60
	}
	s := &State{RoomID: cfg.RoomID, OwnerID: cfg.OwnerPlayerID, MaxPlayers: n, Visibility: visibility, TurnTimeoutSeconds: timeout, Status: StatusMatch, RandomSeed: cfg.RandomSeed, MatchRoundNo: max(1, cfg.RoundNo), Roster: map[string]*Player{}, PlayerOrder: []string{}, Cards: map[string]string{}, MarketTiles: []Tile{}, MarketAnimals: []string{}, Bag: []string{}, Deck: []Tile{}, RemovedTiles: []Tile{}, RemovedAnimals: []string{}, NatureSupply: 25, Log: []Action{}}
	for _, a := range animals {
		s.Cards[a] = "A"
	}
	if err := validateState(s); err != nil {
		return nil, err
	}
	return s, nil
}
func asState(state game.State) (*State, error) {
	s, ok := state.(*State)
	if !ok || s == nil {
		return nil, errors.New("invalid Cascadia state type")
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
	return game.RoomMetadata{Visibility: s.Visibility, TurnTimeoutSeconds: s.TurnTimeoutSeconds}, nil
}
func (*Plugin) Progress(_ context.Context, state game.State) (game.RoomProgress, error) {
	s, err := asState(state)
	if err != nil {
		return game.RoomProgress{}, err
	}
	if s.GameStartTime.IsZero() {
		return game.RoomProgress{}, nil
	}
	return game.RoomProgress{Current: s.CompletedTurns, Total: 20 * len(s.PlayerOrder)}, nil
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

func decode(data []byte, out any, required ...string) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil || fields == nil {
		return errors.New("payload is required")
	}
	for _, key := range required {
		value, ok := fields[key]
		if !ok || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("%s is required", key)
		}
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(out); err != nil {
		return errors.New("invalid Cascadia payload")
	}
	if err := d.Decode(&struct{}{}); err != io.EOF {
		return errors.New("invalid Cascadia payload")
	}
	return nil
}
func requireLobby(s *State, id string, owner bool) error {
	if s.Status != StatusMatch || s.Roster[id] == nil || owner && s.OwnerID != id {
		return errors.New("preparation command is unavailable")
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
			return errors.New("user is already seated")
		}
	}
	s.Roster[id] = &Player{UserID: user, PlayerID: id, Online: true, Ready: id == s.OwnerID, SeatIndex: freeSeat(s), Board: []Cell{}}
	s.PlayerOrder = append(s.PlayerOrder, id)
	orderPlayers(s)
	return nil
}
func begin(s *State, id string) error {
	if err := requireLobby(s, id, true); err != nil {
		return err
	}
	for _, p := range s.Roster {
		if !p.Ready || !p.Online {
			return errors.New("all players must be ready and online")
		}
	}
	if len(s.Roster) == 0 {
		return errors.New("at least one player is required")
	}
	for _, p := range s.Roster {
		p.GameReady = p.AI
	}
	s.Status = StatusWaiting
	return nil
}
func gameReady(s *State, id string, at time.Time) (bool, error) {
	p := s.Roster[id]
	if p == nil {
		return false, errors.New("player is not seated")
	}
	if s.Status != StatusWaiting {
		return false, nil
	}
	p.GameReady = true
	for _, other := range s.Roster {
		if !other.GameReady {
			return false, nil
		}
	}
	if at.IsZero() {
		return false, errors.New("command time is required")
	}
	s.GameStartTime = at.UTC()
	return true, startGame(s)
}
func arm(s *State, at time.Time) {
	s.TurnDeadline = time.Time{}
	if s.Status == StatusPlaying {
		s.TurnDeadline = at.Add(time.Duration(s.TurnTimeoutSeconds) * time.Second)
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
	changed, resetDeadline := false, false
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
			Ready bool `json:"ready"`
		}
		if err == nil {
			err = decode(data, &v, "ready")
		}
		if err == nil {
			if cmd.PlayerID == s.OwnerID && !v.Ready {
				err = errors.New("host must remain ready")
			} else {
				s.Roster[cmd.PlayerID].Ready = v.Ready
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
			err = errors.New("invalid AI seat")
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
		identity, e := game.ResolveAIIdentity(v.RestorePlayerID, func(id string) bool { return s.Roster[id] != nil }, []string{"松果", "林舟", "阿溪", "小苔"})
		if e != nil {
			err = e
			break
		}
		s.Roster[identity.PlayerID] = &Player{PlayerID: identity.PlayerID, DisplayName: identity.DisplayName, Online: true, Ready: true, GameReady: true, AI: true, SeatIndex: seat, Board: []Cell{}}
		s.PlayerOrder = append(s.PlayerOrder, identity.PlayerID)
		orderPlayers(s)
	case "match_remove_player":
		err = requireLobby(s, cmd.PlayerID, true)
		var v struct {
			PlayerID string `json:"playerID"`
		}
		if err == nil {
			err = decode(data, &v, "playerID")
		}
		if err == nil {
			if v.PlayerID == s.OwnerID || s.Roster[v.PlayerID] == nil {
				err = errors.New("invalid remove target")
			} else {
				removed = v.PlayerID
				removePlayer(s, removed)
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
			err = decode(data, &v, "visibility")
		}
		if err == nil {
			if !contains([]string{"public", "private"}, v.Visibility) || v.TurnTimeoutSeconds != nil && (*v.TurnTimeoutSeconds < 30 || *v.TurnTimeoutSeconds > 300) {
				err = errors.New("invalid room settings")
			} else {
				s.Visibility = v.Visibility
				if v.TurnTimeoutSeconds != nil {
					s.TurnTimeoutSeconds = *v.TurnTimeoutSeconds
				}
			}
		}
	case CommandConfigure:
		err = requireLobby(s, cmd.PlayerID, true)
		var v struct {
			Cards map[string]string `json:"cards"`
		}
		if err == nil {
			err = decode(data, &v, "cards")
		}
		if err == nil {
			s.Cards = v.Cards
		}
	case "match_begin":
		err = begin(s, cmd.PlayerID)
	case "game_ready":
		changed, err = gameReady(s, cmd.PlayerID, cmd.SentAt)
		resetDeadline = changed
	case CommandCommit:
		var v Commit
		err = decode(data, &v, "turnNumber", "tileIndex", "animalIndex", "q", "r", "rotation", "discardAnimal", "useNature")
		if err == nil {
			err = commit(s, cmd.PlayerID, v, false)
		}
		changed, resetDeadline = true, true
	case CommandRefresh:
		var v Refresh
		err = decode(data, &v, "turnNumber", "indices", "useNature")
		if err == nil {
			err = refresh(s, cmd.PlayerID, v, false)
		}
		changed = true
	case CommandTimeout:
		var v struct {
			TurnNumber int `json:"turnNumber"`
		}
		err = decode(data, &v, "turnNumber")
		if err != nil || cmd.ConnectionRef.Valid() || s.TurnDeadline.IsZero() || cmd.SentAt.Before(s.TurnDeadline) || requireTurn(s, cmd.PlayerID, v.TurnNumber) != nil {
			err = errors.New("timeout is stale or reserved")
			break
		}
		var move Commit
		move, err = chooseMove(ctx, s, cmd.PlayerID)
		if err == nil {
			err = commit(s, cmd.PlayerID, move, true)
		}
		changed, resetDeadline = true, true
	default:
		err = fmt.Errorf("unsupported Cascadia command %q", cmd.Type)
	}
	if err != nil {
		return game.ApplyResult{}, err
	}
	if changed {
		if cmd.SentAt.IsZero() {
			return game.ApplyResult{}, errors.New("command time is required")
		}
		if resetDeadline {
			arm(s, cmd.SentAt.UTC())
		}
	}
	if err = validateState(s); err != nil {
		return game.ApplyResult{}, err
	}
	out := game.ApplyResult{Status: s.Status, Finished: s.Status == StatusEnd}
	if changed && s.Status == StatusPlaying && s.Roster[s.CurrentPlayer].AI {
		move, e := chooseMove(context.Background(), s, s.CurrentPlayer)
		if e != nil {
			return game.ApplyResult{}, e
		}
		fallback := contracts.RoomCommand{Type: CommandCommit, PlayerID: s.CurrentPlayer, Payload: move}
		out.AIRequests = []game.AIRequest{{RoomID: s.RoomID, GameType: GameType, PlayerID: s.CurrentPlayer, State: cloneState(s), Delay: 1500 * time.Millisecond, Timeout: time.Second, FallbackCommand: &fallback}}
	}
	if removed != "" {
		out.Effects = []game.DeliveryEffect{{Audience: game.AudiencePlayer, TargetPlayerID: removed, Reliable: true, CloseAfter: true, Payload: contracts.ErrorMessage{Type: contracts.MessageTypeError, Code: "REMOVED", Message: "你已被移出房间"}}}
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
	if s.Status == StatusPlaying && !s.TurnDeadline.IsZero() {
		out = append(out, game.ScheduledCommand{Key: fmt.Sprintf("turn:%d:%s", s.TurnNumber, s.CurrentPlayer), ExecuteAt: s.TurnDeadline, PlayerID: s.CurrentPlayer, Type: CommandTimeout, Payload: map[string]any{"turnNumber": s.TurnNumber}})
	}
	return out, nil
}

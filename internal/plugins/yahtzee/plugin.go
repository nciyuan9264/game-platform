package yahtzee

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

type Plugin struct{}

func Definition() game.Definition {
	p := &Plugin{}
	return game.Definition{GameType: GameType, Version: EngineVersion, DefaultMaxPlayers: 4, Engine: p, AI: p, Scheduler: p, History: p, LegacyReplay: p}
}
func (*Plugin) GameType() string { return GameType }
func (*Plugin) Version() string  { return EngineVersion }
func zeroTime() time.Time        { return time.Time{} }
func (*Plugin) InitRoom(_ context.Context, cfg game.RoomConfig) (game.State, error) {
	n := cfg.MaxPlayers
	if n == 0 {
		n = 4
	}
	visibility := cfg.Visibility
	if visibility == "" {
		visibility = "public"
	}
	s := &State{RoomID: cfg.RoomID, OwnerID: cfg.OwnerPlayerID, Status: "match", Visibility: visibility, MaxPlayers: n, MatchRoundNo: max(1, cfg.RoundNo), RandomSeed: cfg.RandomSeed, Roster: map[string]*Player{}, PlayerOrder: []string{}, Log: []Action{}}
	return s, validateState(s)
}
func asState(state game.State) (*State, error) {
	s, ok := state.(*State)
	if !ok || s == nil {
		return nil, errors.New("invalid Yahtzee state")
	}
	return s, nil
}
func validateState(s *State) error {
	if s.RoomID == "" || s.OwnerID == "" || s.RandomSeed == 0 || s.MaxPlayers < 1 || s.MaxPlayers > 4 || s.Visibility != "public" && s.Visibility != "private" || s.Roster == nil || len(s.PlayerOrder) != len(s.Roster) || len(s.Roster) > s.MaxPlayers {
		return errors.New("invalid Yahtzee room")
	}
	if s.Status != "match" && s.Status != "waiting" && s.Status != "play" && s.Status != "end" {
		return errors.New("invalid phase")
	}
	seen, seats, users := map[string]bool{}, map[int]bool{}, map[string]bool{}
	for _, id := range s.PlayerOrder {
		p := s.Roster[id]
		if p == nil || p.PlayerID != id || seen[id] || p.SeatIndex < 0 || p.SeatIndex >= s.MaxPlayers || seats[p.SeatIndex] || p.Scores == nil || len(p.Scores) > 13 || p.YahtzeeBonus < 0 || p.YahtzeeBonus%100 != 0 {
			return errors.New("invalid player")
		}
		seen[id] = true
		seats[p.SeatIndex] = true
		if !p.AI {
			if p.UserID == "" || users[p.UserID] {
				return errors.New("invalid identity")
			}
			users[p.UserID] = true
		}
		for c, v := range p.Scores {
			limit := 0
			for i, cat := range Categories {
				if cat == c {
					limit = 30
					if i < 6 {
						limit = 5 * (i + 1)
					}
					switch c {
					case "full-house":
						limit = 25
					case "small-straight":
						limit = 30
					case "large-straight":
						limit = 40
					case "yahtzee":
						limit = 50
					}
					break
				}
			}
			if limit == 0 || v < 0 || v > limit {
				return errors.New("invalid scorecard")
			}
			for i, upper := range Categories[:6] {
				if c == upper && v%(i+1) != 0 {
					return errors.New("invalid upper score")
				}
			}
			if (c == "full-house" || c == "small-straight" || c == "large-straight" || c == "yahtzee") && v != 0 && v != limit {
				return errors.New("invalid fixed category score")
			}
		}
		if p.YahtzeeBonus > 0 && p.Scores["yahtzee"] != 50 {
			return errors.New("invalid Yahtzee bonus")
		}
	}
	if s.RollCount < 0 || s.RollCount > 3 || s.TurnNumber < 0 || s.PhaseVersion < 0 {
		return errors.New("invalid turn")
	}
	for i, d := range s.Dice {
		if s.RollCount == 0 && (d != 0 || s.Held[i]) || s.RollCount > 0 && (d < 1 || d > 6) {
			return errors.New("invalid dice")
		}
	}
	if s.Status == "play" || s.Status == "end" {
		if s.Roster[s.CurrentPlayer] == nil || s.TurnNumber < 1 || s.GameStartTime.IsZero() {
			return errors.New("invalid active game")
		}
	}
	if s.Status == "end" {
		if s.Result == nil {
			return errors.New("missing result")
		}
		for _, p := range s.Roster {
			if len(p.Scores) != 13 {
				return errors.New("incomplete scorecard")
			}
		}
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
func cloneState(s *State) *State {
	data, _ := json.Marshal(s)
	var out State
	_ = json.Unmarshal(data, &out)
	return &out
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
func (*Plugin) Progress(_ context.Context, state game.State) (game.RoomProgress, error) {
	s, e := asState(state)
	if e != nil {
		return game.RoomProgress{}, e
	}
	current := 0
	for _, p := range s.Roster {
		current += len(p.Scores)
	}
	total := 0
	if s.Status != "match" {
		total = 13 * len(s.Roster)
	}
	return game.RoomProgress{Current: current, Total: total}, nil
}
func (*Plugin) Roster(_ context.Context, state game.State) ([]game.RosterPlayer, error) {
	s, e := asState(state)
	if e != nil {
		return nil, e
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
	if _, e := asState(previous); e != nil {
		return e
	}
	_, e := asState(next)
	return e
}
func (*Plugin) ResetAutomationState(_ context.Context, state game.State) error {
	_, e := asState(state)
	return e
}
func decode(data []byte, out any) error {
	if len(bytes.TrimSpace(data)) == 0 || bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return errors.New("payload is required")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	return d.Decode(out)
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
	out := []string{}
	for _, other := range s.PlayerOrder {
		if other != id {
			out = append(out, other)
		}
	}
	s.PlayerOrder = out
}
func requireLobby(s *State, id string, owner bool) error {
	if s.Status != "match" || s.Roster[id] == nil || owner && id != s.OwnerID {
		return errors.New("当前无法修改准备房")
	}
	return nil
}
func connect(s *State, user, id string) error {
	if p := s.Roster[id]; p != nil {
		if p.AI || p.UserID != user {
			return errors.New("player identity mismatch")
		}
		p.Online = true
		return nil
	}
	if s.Status != "match" || id == "" || user == "" || freeSeat(s) == s.MaxPlayers {
		return errors.New("当前房间无法接纳玩家")
	}
	for _, p := range s.Roster {
		if p.UserID == user {
			return errors.New("玩家已入席")
		}
	}
	s.Roster[id] = &Player{UserID: user, PlayerID: id, Online: true, Ready: id == s.OwnerID, SeatIndex: freeSeat(s), Scores: map[string]int{}}
	s.PlayerOrder = append(s.PlayerOrder, id)
	orderPlayers(s)
	return nil
}
func startGame(s *State, at time.Time) {
	s.Status = "play"
	s.CurrentPlayer = s.PlayerOrder[0]
	s.TurnNumber = 1
	s.PhaseVersion++
	s.GameStartTime = at.UTC()
	s.TurnDeadline = at.Add(turnTimeout)
}
func checkAction(s *State, id string, p actionPayload) error {
	if s.Status != "play" || id != s.CurrentPlayer || p.TurnNumber == nil || p.PhaseVersion == nil || *p.TurnNumber != s.TurnNumber || *p.PhaseVersion != s.PhaseVersion {
		return errors.New("操作已过期，请以最新牌局继续")
	}
	return nil
}
func applyAction(s *State, id, kind string, p actionPayload, automatic bool) error {
	if e := checkAction(s, id, p); e != nil {
		return e
	}
	switch kind {
	case "game_roll_dice":
		return roll(s, id, automatic)
	case "game_hold_die":
		if p.Index != nil {
			return hold(s, id, *p.Index)
		}
	case "game_score":
		return scoreTurn(s, id, p.Category, automatic)
	}
	return errors.New("invalid Yahtzee action")
}
func (*Plugin) ApplyCommand(ctx context.Context, state game.State, cmd contracts.RoomCommand) (game.ApplyResult, error) {
	current, e := asState(state)
	if e != nil {
		return game.ApplyResult{}, e
	}
	s := cloneState(current)
	data, e := json.Marshal(cmd.Payload)
	if e != nil {
		return game.ApplyResult{}, e
	}
	removed := ""
	switch cmd.Type {
	case "connect":
		e = connect(s, cmd.UserID, cmd.PlayerID)
	case "disconnect":
		if p := s.Roster[cmd.PlayerID]; p != nil {
			p.Online = false
			if s.Status == "match" && cmd.PlayerID != s.OwnerID {
				removePlayer(s, cmd.PlayerID)
			}
		}
	case "match_ready":
		e = requireLobby(s, cmd.PlayerID, false)
		var p struct {
			Ready *bool `json:"ready"`
		}
		if e == nil {
			e = decode(data, &p)
		}
		if e == nil {
			if p.Ready == nil || cmd.PlayerID == s.OwnerID && !*p.Ready {
				e = errors.New("invalid readiness")
			} else {
				s.Roster[cmd.PlayerID].Ready = *p.Ready
			}
		}
	case "match_add_ai":
		e = requireLobby(s, cmd.PlayerID, true)
		if e != nil {
			break
		}
		var req game.AddAIRequest
		req, e = game.DecodeAddAIRequest(data)
		if e != nil {
			break
		}
		seat := freeSeat(s)
		if req.SeatIndex != nil {
			seat = *req.SeatIndex
		}
		if seat < 0 || seat >= s.MaxPlayers {
			e = errors.New("invalid seat")
			break
		}
		for _, p := range s.Roster {
			if p.SeatIndex == seat {
				e = errors.New("seat is occupied")
			}
		}
		if e != nil {
			break
		}
		identity, err := game.ResolveAIIdentity(req.RestorePlayerID, func(id string) bool { return s.Roster[id] != nil }, []string{"小满", "松子", "米拉"})
		if err != nil {
			e = err
			break
		}
		id := identity.PlayerID
		s.Roster[id] = &Player{PlayerID: id, DisplayName: identity.DisplayName, Online: true, Ready: true, GameReady: true, AI: true, SeatIndex: seat, Scores: map[string]int{}}
		s.PlayerOrder = append(s.PlayerOrder, id)
		orderPlayers(s)
	case "match_remove_player":
		e = requireLobby(s, cmd.PlayerID, true)
		var p struct {
			PlayerID string `json:"playerID"`
		}
		if e == nil {
			e = decode(data, &p)
		}
		if e == nil {
			if p.PlayerID == s.OwnerID || s.Roster[p.PlayerID] == nil {
				e = errors.New("invalid remove target")
			} else {
				removed = p.PlayerID
				removePlayer(s, p.PlayerID)
			}
		}
	case "room_update_settings":
		e = requireLobby(s, cmd.PlayerID, true)
		var p struct {
			Visibility         string `json:"visibility"`
			DisplayName        string `json:"displayName,omitempty"`
			TurnTimeoutSeconds *int   `json:"turnTimeoutSeconds,omitempty"`
		}
		if e == nil {
			e = decode(data, &p)
		}
		if e == nil {
			if p.Visibility != "public" && p.Visibility != "private" || p.TurnTimeoutSeconds != nil && *p.TurnTimeoutSeconds != 120 {
				e = errors.New("invalid Yahtzee settings")
			} else {
				s.Visibility = p.Visibility
			}
		}
	case "match_begin":
		e = requireLobby(s, cmd.PlayerID, true)
		if e != nil {
			break
		}
		for _, p := range s.Roster {
			if !p.Ready || !p.Online {
				e = errors.New("请等待所有玩家准备就绪")
			}
		}
		if e == nil {
			s.Status = "waiting"
			s.PhaseVersion++
			s.TurnDeadline = cmd.SentAt.Add(30 * time.Second)
			for _, p := range s.Roster {
				p.GameReady = p.AI
				p.Ready = p.AI
			}
		}
	case "game_ready":
		p := s.Roster[cmd.PlayerID]
		if p == nil {
			e = errors.New("玩家未入席")
			break
		}
		if s.Status != "waiting" {
			break
		}
		p.GameReady = true
		p.Ready = true
		all := true
		for _, p := range s.Roster {
			all = all && p.GameReady
		}
		if all {
			startGame(s, cmd.SentAt)
		}
	case "turn_timeout":
		var p actionPayload
		e = decode(data, &p)
		if e != nil || cmd.ConnectionRef.Valid() || s.TurnDeadline.IsZero() || cmd.SentAt.Before(s.TurnDeadline) || p.TurnNumber == nil || p.PhaseVersion == nil || *p.TurnNumber != s.TurnNumber || *p.PhaseVersion != s.PhaseVersion {
			e = errors.New("timeout is stale or reserved")
			break
		}
		if s.Status == "waiting" {
			if cmd.PlayerID != s.OwnerID {
				e = errors.New("invalid waiting timeout")
			} else {
				for _, p := range s.Roster {
					p.Ready = true
					p.GameReady = true
				}
				startGame(s, cmd.SentAt)
			}
		} else {
			if cmd.PlayerID != s.CurrentPlayer || s.Status != "play" {
				e = errors.New("invalid timeout actor")
				break
			}
			turn := s.TurnNumber
			for n := 0; n < 20 && s.Status == "play" && s.TurnNumber == turn; n++ {
				choice, err := chooseAction(s, cmd.PlayerID)
				if err != nil {
					e = err
					break
				}
				e = applyAction(s, cmd.PlayerID, choice.Type, choice.Payload.(actionPayload), true)
				if e != nil {
					break
				}
			}
		}
	default:
		var p actionPayload
		e = decode(data, &p)
		if e == nil {
			e = applyAction(s, cmd.PlayerID, cmd.Type, p, false)
		}
	}
	if e != nil {
		return game.ApplyResult{}, e
	}
	if s.Status != current.Status || s.TurnNumber != current.TurnNumber {
		if cmd.SentAt.IsZero() {
			return game.ApplyResult{}, errors.New("command time is required")
		}
		if s.Status == "play" {
			s.TurnDeadline = cmd.SentAt.Add(turnTimeout)
		}
	}
	if e = validateState(s); e != nil {
		return game.ApplyResult{}, e
	}
	for _, event := range s.Log[len(current.Log):] {
		if e = gamelog.FromContext(ctx).AppendOperation(ctx, game.OperationEvent{Type: event.Kind, PlayerID: event.PlayerID, Visibility: game.LogPublic, Payload: event}); e != nil {
			return game.ApplyResult{}, e
		}
	}
	out := game.ApplyResult{Status: s.Status, Finished: s.Status == "end"}
	if removed != "" {
		out.Effects = []game.DeliveryEffect{{Audience: game.AudiencePlayer, TargetPlayerID: removed, Reliable: true, CloseAfter: true, Payload: contracts.ErrorMessage{Type: contracts.MessageTypeError, Code: "REMOVED", Message: "你已被移出房间"}}}
	}
	if s.Status == "play" && s.Roster[s.CurrentPlayer].AI {
		view := cloneState(s)
		view.RandomSeed = 1
		view.RandomCounter = 0
		fallback, err := chooseAction(view, s.CurrentPlayer)
		if err == nil {
			pacing := game.AIPacingDecision
			if s.RollCount > 0 {
				pacing = game.AIPacingFollowup
			}
			out.AIRequests = []game.AIRequest{{RoomID: s.RoomID, GameType: GameType, PlayerID: s.CurrentPlayer, State: view, Pacing: pacing, DecisionKey: fmt.Sprintf("yahtzee:%d:%d:%s", s.TurnNumber, s.PhaseVersion, s.CurrentPlayer), Deadline: s.TurnDeadline, Timeout: 750 * time.Millisecond, FallbackCommand: &fallback}}
		}
	}
	*current = *s
	return out, nil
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
	id := s.CurrentPlayer
	if s.Status == "waiting" {
		id = s.OwnerID
	}
	return append(out, game.ScheduledCommand{Key: fmt.Sprintf("yahtzee:%d:%d", s.TurnNumber, s.PhaseVersion), ExecuteAt: s.TurnDeadline, PlayerID: id, Type: "turn_timeout", Payload: turnPayload(s)}), nil
}
func turnPayload(s *State) actionPayload {
	turn, phase := s.TurnNumber, s.PhaseVersion
	return actionPayload{TurnNumber: &turn, PhaseVersion: &phase}
}

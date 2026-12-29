package catan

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

const (
	GameType            = "catan"
	EngineVersion       = "catan-v1"
	ReplaySchemaVersion = 1
	turnTimeout         = 120 * time.Second
	discardTimeout      = 60 * time.Second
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
	s := &State{RoomID: cfg.RoomID, OwnerID: cfg.OwnerPlayerID, Status: StatusMatch, MaxPlayers: n, Visibility: visibility, MatchRoundNo: max(1, cfg.RoundNo), RandomSeed: cfg.RandomSeed, Roster: map[string]*Player{}, PlayerOrder: []string{}, Bank: Resources{19, 19, 19, 19, 19}, Deck: []int{}, Discards: map[string]int{}, SetupOrder: []string{}, Log: []Action{}, SetupVertex: -1}
	if s.RandomSeed == 0 || n != 3 && n != 4 {
		return nil, errors.New("Catan requires a private seed and three or four seats")
	}
	var boardErr error
	s.Board, boardErr = newBoard(s)
	if boardErr != nil {
		return nil, boardErr
	}
	for card, count := range (Resources{14, 2, 2, 2, 5}) {
		for i := 0; i < count; i++ {
			s.Deck = append(s.Deck, card)
		}
	}
	shuffle(s, s.Deck)
	if err := validateState(s); err != nil {
		return nil, err
	}
	return s, nil
}
func asState(state game.State) (*State, error) {
	s, ok := state.(*State)
	if !ok || s == nil {
		return nil, errors.New("invalid Catan state type")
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
	if _, ok := out.(*actionPayload); ok {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(data, &fields); err != nil {
			return errors.New("invalid Catan payload")
		}
		for _, key := range []string{"resources", "give", "want"} {
			if raw, exists := fields[key]; exists {
				var vector []int
				if json.Unmarshal(raw, &vector) != nil || len(vector) != 5 {
					return errors.New("resource vectors must contain exactly five integers")
				}
				for _, n := range vector {
					if n < 0 || n > 19 {
						return errors.New("invalid resource amount")
					}
				}
			}
		}
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(out); err != nil {
		return errors.New("invalid Catan payload")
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
	s.Roster[id] = &Player{UserID: user, PlayerID: id, Online: true, Ready: id == s.OwnerID, SeatIndex: freeSeat(s)}
	s.PlayerOrder = append(s.PlayerOrder, id)
	orderPlayers(s)
	return nil
}
func begin(s *State, id string) error {
	if err := requireLobby(s, id, true); err != nil {
		return err
	}
	if len(s.Roster) < 3 {
		return errors.New("卡坦岛至少需要三位玩家")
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
	switch s.Status {
	case StatusMatch, StatusEnd:
		return
	case StatusWaiting:
		s.TurnDeadline = at.Add(30 * time.Second)
	case StatusDiscard:
		s.TurnDeadline = at.Add(discardTimeout)
	default:
		s.TurnDeadline = at.Add(turnTimeout)
	}
}
func checkAction(s *State, id string, p actionPayload) error {
	if s.Roster[id] == nil || p.TurnNumber == nil || p.PhaseVersion == nil || *p.TurnNumber != s.TurnNumber || *p.PhaseVersion != s.PhaseVersion {
		return errors.New("操作已过期，请以最新牌局继续")
	}
	return nil
}
func applyGameAction(s *State, id, kind string, p actionPayload) error {
	if err := checkAction(s, id, p); err != nil {
		return err
	}
	switch kind {
	case "game_roll_dice":
		return roll(s, id)
	case "game_build":
		if p.Target != nil {
			return build(s, id, p.Building, *p.Target)
		}
	case "game_buy_development":
		return buyDevelopment(s, id)
	case "game_bank_trade":
		if p.Give != nil && p.Want != nil {
			return bankTrade(s, id, *p.Give, *p.Want)
		}
	case "game_offer_trade":
		if p.Give != nil && p.Want != nil {
			return offerTrade(s, id, *p.Give, *p.Want)
		}
	case "game_respond_trade":
		if p.OfferID != nil && p.Accept != nil {
			return respondTrade(s, id, *p.OfferID, *p.Accept)
		}
	case "game_confirm_trade":
		if p.OfferID != nil {
			return confirmTrade(s, id, *p.OfferID, p.PlayerID)
		}
	case "game_cancel_trade":
		if p.OfferID != nil {
			return cancelTrade(s, id, *p.OfferID)
		}
	case "game_discard":
		if p.Resources != nil {
			return discard(s, id, *p.Resources)
		}
	case "game_move_robber":
		if p.Target != nil {
			return moveRobber(s, id, *p.Target)
		}
	case "game_steal":
		return steal(s, id, p.PlayerID)
	case "game_play_development":
		if p.Card != nil {
			resources := Resources{}
			target := -1
			if p.Resources != nil {
				resources = *p.Resources
			}
			if p.Target != nil {
				target = *p.Target
			}
			return playDevelopment(s, id, *p.Card, resources, target)
		}
	case "game_end_turn":
		return endTurn(s, id)
	default:
		return errors.New("unsupported Catan game action")
	}
	return errors.New("操作缺少必要参数")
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
		identity, e := game.ResolveAIIdentity(v.RestorePlayerID, func(id string) bool { return s.Roster[id] != nil }, []string{"阿岚", "米拉", "索伦"})
		if e != nil {
			err = e
			break
		}
		s.Roster[identity.PlayerID] = &Player{PlayerID: identity.PlayerID, DisplayName: identity.DisplayName, Online: true, Ready: true, GameReady: true, AI: true, SeatIndex: seat}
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
				err = errors.New("invalid Catan settings")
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
		if s.Status == StatusWaiting {
			if cmd.PlayerID != s.OwnerID {
				err = errors.New("invalid waiting timeout")
				break
			}
			for _, player := range s.Roster {
				player.GameReady = true
				player.Ready = true
			}
			s.GameStartTime = cmd.SentAt.UTC()
			startGame(s)
		} else {
			if err = checkAction(s, cmd.PlayerID, v); err != nil {
				break
			}
			if s.Status != StatusDiscard && cmd.PlayerID != s.CurrentPlayer {
				err = errors.New("invalid timeout actor")
				break
			}
			if s.Status == StatusAction {
				err = endTurn(s, cmd.PlayerID)
				break
			}
			if s.Status == StatusFreeRoads {
				for s.Status == StatusFreeRoads {
					choice, e := chooseAction(ctx, s, cmd.PlayerID)
					if e != nil {
						err = e
						break
					}
					err = applyGameAction(s, cmd.PlayerID, choice.Type, choice.Payload.(actionPayload))
					if err != nil {
						break
					}
					finishIfWon(s)
				}
				break
			}
			choice, e := chooseAction(ctx, s, cmd.PlayerID)
			if e != nil {
				err = e
				break
			}
			err = applyGameAction(s, cmd.PlayerID, choice.Type, choice.Payload.(actionPayload))
		}
	default:
		var v actionPayload
		err = decode(data, &v)
		if err == nil {
			err = applyGameAction(s, cmd.PlayerID, cmd.Type, v)
		}
	}
	if err != nil {
		return game.ApplyResult{}, err
	}
	finishIfWon(s)
	if s.Status != current.Status || s.CurrentPlayer != current.CurrentPlayer || s.TurnNumber != current.TurnNumber {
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
	for _, id := range s.PlayerOrder {
		if !s.Roster[id].AI || s.Status == StatusEnd || s.Status == StatusMatch || s.Status == StatusWaiting {
			continue
		}
		needs := s.Status == StatusDiscard && s.Discards[id] > 0 || s.Status != StatusDiscard && s.CurrentPlayer == id || s.Offer != nil && s.Offer.PlayerID != id && s.Offer.Responses != nil && !hasResponse(s.Offer, id)
		if !needs {
			continue
		}
		view := decisionState(s, id)
		fallback, e := chooseAction(context.Background(), view, id)
		if e != nil {
			continue
		}
		pacing := game.AIPacingDecision
		if id == s.CurrentPlayer && (s.Status == StatusRoad || s.Status == StatusSteal || s.Status == StatusFreeRoads || s.Status == StatusAction && len(s.Log) > 0 && s.Log[len(s.Log)-1].PlayerID == id) {
			pacing = game.AIPacingFollowup
		}
		out.AIRequests = append(out.AIRequests, game.AIRequest{RoomID: s.RoomID, GameType: GameType, PlayerID: id, State: view, Pacing: pacing, DecisionKey: aiDecisionKey(s, id), Deadline: s.TurnDeadline, Timeout: 750 * time.Millisecond, FallbackCommand: &fallback})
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
	if s.Status == StatusDiscard {
		ids = []string{}
		for _, id := range s.PlayerOrder {
			if s.Discards[id] > 0 {
				ids = append(ids, id)
			}
		}
	}
	for _, id := range ids {
		out = append(out, game.ScheduledCommand{Key: fmt.Sprintf("catan:%d:%d:%s", s.TurnNumber, s.PhaseVersion, id), ExecuteAt: s.TurnDeadline, PlayerID: id, Type: "turn_timeout", Payload: turnPayload(s)})
	}
	return out, nil
}

// Constructions and trades can leave PhaseVersion unchanged. Track this
// player's last action too, while independent discarders keep their own wait.
func aiDecisionKey(s *State, id string) string {
	lastAction := 0
	for i := len(s.Log) - 1; i >= 0; i-- {
		if s.Log[i].PlayerID == id {
			lastAction = s.Log[i].ID
			break
		}
	}
	responses := 0
	if s.Offer != nil && s.Offer.PlayerID == id {
		responses = len(s.Offer.Responses)
	}
	return fmt.Sprintf("catan:%d:%d:%s:%d:%d:%d", s.TurnNumber, s.PhaseVersion, id, s.OfferNumber, lastAction, responses)
}

func hasResponse(o *Offer, id string) bool { _, ok := o.Responses[id]; return ok }
func turnPayload(s *State) actionPayload {
	turn, version := s.TurnNumber, s.PhaseVersion
	return actionPayload{TurnNumber: &turn, PhaseVersion: &version}
}

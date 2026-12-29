package goldminer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"time"

	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
	"github.com/nciyuan9264/game-platform/internal/gamelog"
)

type Plugin struct{}

func Definition() game.Definition {
	p := &Plugin{}
	return game.Definition{GameType: GameType, Version: EngineVersion, DefaultMaxPlayers: 8, Engine: p, Scheduler: p, History: p, LegacyReplay: p}
}
func (*Plugin) GameType() string { return GameType }
func (*Plugin) Version() string  { return EngineVersion }
func (*Plugin) InitRoom(_ context.Context, c game.RoomConfig) (game.State, error) {
	n := c.MaxPlayers
	if n == 0 {
		n = 8
	}
	v := c.Visibility
	if v == "" {
		v = "public"
	}
	s := &State{RoomID: c.RoomID, OwnerID: c.OwnerPlayerID, Status: "match", Mode: "cooperative", Visibility: v, MaxPlayers: n, Seed: c.RandomSeed, Rules: DefaultRules(), Players: map[string]*Player{}, Order: []string{}, Minerals: []Mineral{}, Events: []Event{}, Rounds: []RoundResult{}}
	if c.TurnTimeoutSeconds != 0 {
		s.Rules.RoundSeconds = c.TurnTimeoutSeconds
	}
	return s, valid(s)
}
func state(v game.State) (*State, error) {
	s, ok := v.(*State)
	if !ok || s == nil {
		return nil, errors.New("invalid Gold Miner state")
	}
	return s, nil
}
func (*Plugin) EncodeState(_ context.Context, v game.State) ([]byte, error) {
	s, e := state(v)
	if e != nil {
		return nil, e
	}
	return json.Marshal(s)
}
func (*Plugin) DecodeState(_ context.Context, b []byte) (game.State, error) {
	s := &State{}
	if e := json.Unmarshal(b, s); e != nil {
		return nil, e
	}
	return s, valid(s)
}
func (*Plugin) RandomSeed(_ context.Context, v game.State) (uint64, error) {
	s, e := state(v)
	if e != nil {
		return 0, e
	}
	return s.Seed, nil
}
func decode(p any, out any) error {
	b, e := json.Marshal(p)
	if e != nil {
		return e
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if e = d.Decode(out); e != nil {
		return e
	}
	if d.Decode(new(any)) != io.EOF {
		return errors.New("invalid payload")
	}
	return nil
}
func seat(s *State) int {
	for i := 0; i < s.MaxPlayers; i++ {
		found := false
		for _, p := range s.Players {
			if p.Seat == i {
				found = true
			}
		}
		if !found {
			return i
		}
	}
	return s.MaxPlayers
}
func add(s *State, id, user, name string, ai bool, index int) error {
	if s.Status != "match" || id == "" || index < 0 || index >= s.MaxPlayers {
		return errors.New("当前房间无法入席")
	}
	for _, p := range s.Players {
		if p.Seat == index || !ai && p.UserID == user {
			return errors.New("席位或玩家已存在")
		}
	}
	s.Players[id] = &Player{PlayerID: id, UserID: user, Name: name, AI: ai, Seat: index, Online: true, Ready: ai || id == s.OwnerID, Buffs: map[string]bool{}, NextBuffs: map[string]bool{}, Hook: Hook{Phase: "swing", Length: idleHookLength}}
	s.Order = append(s.Order, id) // Seat order is authoritative for deterministic same-tick ties.
	for i := 1; i < len(s.Order); i++ {
		for j := i; j > 0 && s.Players[s.Order[j]].Seat < s.Players[s.Order[j-1]].Seat; j-- {
			s.Order[j], s.Order[j-1] = s.Order[j-1], s.Order[j]
		}
	}
	return nil
}
func remove(s *State, id string) {
	delete(s.Players, id)
	out := []string{}
	for _, p := range s.Order {
		if p != id {
			out = append(out, p)
		}
	}
	s.Order = out
}
func lobby(s *State, id string, owner bool) error {
	if s.Status != "match" || s.Players[id] == nil || owner && id != s.OwnerID {
		return errors.New("当前无法修改准备房")
	}
	return nil
}
func buy(s *State, p *Player, item string) error {
	if s.Status != "shop" || p.Eliminated || p.ShopReady {
		return errors.New("当前无法购买道具")
	}
	for _, offer := range Shop {
		if offer.ID != item {
			continue
		}
		if availableCash(s, p) < offer.Price {
			return errors.New("现金不足")
		}
		if item != "dynamite" && p.NextBuffs[item] {
			return errors.New("该道具已购买")
		}
		spendCash(s, p, offer.Price)
		if item == "dynamite" {
			p.Dynamite++
		} else {
			p.NextBuffs[item] = true
		}
		emit(s, p.PlayerID, "purchase", offer.Price)
		return nil
	}
	return errors.New("未知道具")
}
func (*Plugin) ApplyCommand(ctx context.Context, v game.State, c contracts.RoomCommand) (game.ApplyResult, error) {
	current, e := state(v)
	if e != nil {
		return game.ApplyResult{}, e
	}
	s := clone(current)
	p := s.Players[c.PlayerID]
	internal := c.Type == "mining_event"
	if c.SentAt.IsZero() && (s.Status != "match" || c.Type == "match_begin") {
		return game.ApplyResult{}, errors.New("command time is required")
	}
	a := action{}
	if internal {
		if e = decode(c.Payload, &a); e != nil {
			return game.ApplyResult{}, e
		}
		if c.ConnectionRef.Valid() || c.PlayerID != s.OwnerID || a.Revision == nil || *a.Revision != s.Revision || a.Round == nil || *a.Round != s.Round || a.At != nextWake(s) || c.SentAt.UnixMilli() < a.At {
			return game.ApplyResult{}, errors.New("event is reserved or stale")
		}
		// A late timer must catch up in one command, keeping every fixed logic tick.
		// Replaying old scheduled instants one at a time accumulates storage latency.
		advance(s, max(a.At, c.SentAt.UnixMilli()))
	} else if c.Type != "connect" && c.Type != "disconnect" {
		if p == nil {
			return game.ApplyResult{}, errors.New("玩家未入席")
		}
	}
	if !internal && s.Status != "match" {
		at := c.SentAt.UnixMilli() // Gateway supplies time; clamp older arrivals, never rewind.
		advance(s, max(s.At, at))
	}
	switch c.Type {
	case "mining_event":
	case "connect":
		if p != nil {
			if p.AI || p.UserID != c.UserID {
				return game.ApplyResult{}, errors.New("player identity mismatch")
			}
			p.Online = true
		} else {
			e = add(s, c.PlayerID, c.UserID, "", false, seat(s))
		}
	case "disconnect":
		if p != nil {
			p.Online = false
			if s.Status == "match" && p.PlayerID != s.OwnerID {
				remove(s, p.PlayerID)
			}
		}
	case "match_ready":
		e = lobby(s, c.PlayerID, false)
		var req struct {
			Ready *bool `json:"ready"`
		}
		if e == nil {
			e = decode(c.Payload, &req)
		}
		if e == nil {
			if req.Ready == nil || c.PlayerID == s.OwnerID && !*req.Ready {
				e = errors.New("invalid readiness")
			} else {
				p.Ready = *req.Ready
			}
		}
	case "match_add_ai":
		e = lobby(s, c.PlayerID, true)
		var req game.AddAIRequest
		if e == nil {
			body, _ := json.Marshal(c.Payload)
			req, e = game.DecodeAddAIRequest(body)
		}
		if e == nil {
			index := seat(s)
			if req.SeatIndex != nil {
				index = *req.SeatIndex
			}
			var identity game.AIIdentity
			identity, e = game.ResolveAIIdentity(req.RestorePlayerID, func(id string) bool { return s.Players[id] != nil }, aiNames)
			if e == nil {
				e = add(s, identity.PlayerID, "", identity.DisplayName, true, index)
			}
		}
	case "match_remove_player":
		e = lobby(s, c.PlayerID, true)
		var req struct {
			PlayerID string `json:"playerID"`
		}
		if e == nil {
			e = decode(c.Payload, &req)
		}
		if e == nil {
			if req.PlayerID == s.OwnerID || s.Players[req.PlayerID] == nil {
				e = errors.New("invalid remove target")
			} else {
				remove(s, req.PlayerID)
			}
		}
	case "room_update_settings":
		e = lobby(s, c.PlayerID, true)
		var req struct {
			Visibility         string `json:"visibility"`
			DisplayName        string `json:"displayName,omitempty"`
			TurnTimeoutSeconds *int   `json:"turnTimeoutSeconds,omitempty"`
		}
		if e == nil {
			e = decode(c.Payload, &req)
		}
		if e == nil {
			if req.Visibility != "public" && req.Visibility != "private" || req.TurnTimeoutSeconds != nil && *req.TurnTimeoutSeconds != s.Rules.RoundSeconds {
				e = errors.New("invalid settings")
			} else {
				s.Visibility = req.Visibility
			}
		}
	case "game_configure":
		e = lobby(s, c.PlayerID, true)
		var req struct {
			Mode  string `json:"mode"`
			Rules *Rules `json:"rules,omitempty"`
		}
		if e == nil {
			e = decode(c.Payload, &req)
		}
		if e == nil {
			if req.Mode != "cooperative" && req.Mode != "competitive" || req.Rules != nil && !rulesValid(*req.Rules) {
				e = errors.New("invalid rules")
			} else {
				s.Mode = req.Mode
				if req.Rules != nil {
					s.Rules = *req.Rules
					s.Rules.CooperativeSharedWallet = true
					s.Rules.InstantHooks = true
				}
			}
		}
	case "match_begin":
		e = lobby(s, c.PlayerID, true)
		if e == nil {
			if s.Mode == "competitive" && len(s.Order) < 2 {
				e = errors.New("对抗模式至少需要两人")
			}
			for _, p := range s.Players {
				if !p.Ready || !p.Online {
					e = errors.New("请等待所有玩家准备")
				}
			}
		}
		if e == nil {
			s.Status = "waiting"
			s.Participants = len(s.Order)
			s.At = c.SentAt.UnixMilli() / stepMS * stepMS
			s.StartedAt = time.UnixMilli(s.At).UTC()
			s.Deadline = s.At + 3000
		}
	case "game_ready": // Shared session readiness handshake; countdown remains authoritative.
		if p != nil {
			p.GameReady = true
		}
	case "game_drop", "game_dynamite", "game_buy", "game_shop_ready":
		if e = decode(c.Payload, &a); e != nil {
			break
		}
		if a.Round == nil || *a.Round != s.Round || p.Eliminated {
			e = errors.New("操作已过期或你已出局")
			break
		}
		switch c.Type {
		case "game_drop":
			if s.Status != "play" || p.Hook.Phase != "swing" {
				e = errors.New("等待钩子收回后再下钩")
			} else {
				if a.Angle != nil || a.AimAt != nil {
					if a.Angle == nil || a.AimAt == nil || math.IsNaN(*a.Angle) || math.IsInf(*a.Angle, 0) || *a.AimAt < s.At-500 || *a.AimAt > s.At+40 || *a.AimAt < s.RoundStart || math.Abs(*a.Angle-swing(s, p, *a.AimAt)) > 0.04 {
						e = errors.New("下钩瞄准已过期，请重试")
						break
					}
				}
				drop(s, p)
				if a.Angle != nil {
					p.Hook.Angle = *a.Angle
				}
			}
		case "game_dynamite":
			if s.Status != "play" || p.Hook.ItemID == 0 || p.Dynamite <= 0 {
				e = errors.New("当前无法使用炸药")
			} else {
				p.Dynamite--
				destroy(s, p.Hook.ItemID-1)
				emit(s, p.PlayerID, "dynamite", 0)
			}
		case "game_buy":
			e = buy(s, p, a.Item)
		case "game_shop_ready":
			if s.Status != "shop" {
				e = errors.New("商店已结束")
			} else {
				p.ShopReady = true
				all := true
				for _, q := range s.Players {
					all = all && (q.ShopReady || q.Eliminated)
				}
				if all {
					startRound(s)
				}
			}
		}
	default:
		e = errors.New("unsupported Gold Miner command")
	}
	if e != nil {
		return game.ApplyResult{}, e
	}
	s.Revision++
	if e = valid(s); e != nil {
		return game.ApplyResult{}, e
	}
	for _, ev := range s.Events[len(current.Events):] {
		if e = gamelog.FromContext(ctx).AppendOperation(ctx, game.OperationEvent{Type: ev.Kind, PlayerID: ev.PlayerID, Visibility: game.LogPublic, Payload: ev}); e != nil {
			return game.ApplyResult{}, e
		}
	}
	*current = *s
	return game.ApplyResult{Status: s.Status, Finished: s.Status == "end"}, nil
}
func (*Plugin) PendingCommands(_ context.Context, v game.State) ([]game.ScheduledCommand, error) {
	s, e := state(v)
	if e != nil {
		return nil, e
	}
	at := nextWake(s)
	if at == 0 {
		return []game.ScheduledCommand{}, nil
	}
	r, rev := s.Round, s.Revision
	return []game.ScheduledCommand{{Key: fmt.Sprintf("goldminer:%d:%d:%d", r, rev, at), ExecuteAt: time.UnixMilli(at), PlayerID: s.OwnerID, Type: "mining_event", Payload: action{Round: &r, Revision: &rev, At: at}}}, nil
}
func (*Plugin) RoomMetadata(_ context.Context, v game.State) (game.RoomMetadata, error) {
	s, e := state(v)
	if e != nil {
		return game.RoomMetadata{}, e
	}
	return game.RoomMetadata{Visibility: s.Visibility, TurnTimeoutSeconds: s.Rules.RoundSeconds}, nil
}
func (*Plugin) Progress(_ context.Context, v game.State) (game.RoomProgress, error) {
	s, e := state(v)
	if e != nil {
		return game.RoomProgress{}, e
	}
	return game.RoomProgress{Current: len(s.Rounds), Total: len(s.Rules.Targets)}, nil
}
func (*Plugin) Roster(_ context.Context, v game.State) ([]game.RosterPlayer, error) {
	s, e := state(v)
	if e != nil {
		return nil, e
	}
	out := []game.RosterPlayer{}
	for _, id := range s.Order {
		p := s.Players[id]
		out = append(out, game.RosterPlayer{PlayerID: id, UserID: p.UserID, DisplayName: p.Name, SeatIndex: p.Seat, Online: p.Online, IsAI: p.AI, Ready: p.Ready})
	}
	return out, nil
}
func (*Plugin) ObserveHumanPresence(_ context.Context, v game.State, has bool) (game.HumanPresenceCheck, error) {
	s, e := state(v)
	if e != nil {
		return game.HumanPresenceCheck{}, e
	}
	if has {
		s.NoHumans = 0
	} else {
		s.NoHumans++
	}
	return game.HumanPresenceCheck{ConsecutiveEmpty: s.NoHumans, Limit: 3, ShouldClose: s.NoHumans >= 3}, nil
}
func (*Plugin) PrepareNextMatch(_ context.Context, previous, next game.State) error {
	a, e := state(previous)
	if e != nil {
		return e
	}
	b, e := state(next)
	if e != nil {
		return e
	}
	b.Mode = a.Mode
	b.Rules = a.Rules
	return nil
}

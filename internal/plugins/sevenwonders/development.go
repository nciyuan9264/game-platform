package sevenwonders

import (
	"context"
	"encoding/json"
	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
	"time"
)

func DevelopmentCatalog() any {
	return map[string]any{"cards": cards, "wonders": wonders, "tokens": tokens}
}
func DevelopmentFixtures() (map[string]any, error) {
	ctx := context.Background()
	p := &Plugin{}
	state, e := p.InitRoom(ctx, game.RoomConfig{RoomID: "PREVIEW-SEVENWONDERS", OwnerPlayerID: "preview-player", MaxPlayers: 2, RandomSeed: 42})
	if e != nil {
		return nil, e
	}
	s := state.(*State)
	apply := func(id, kind string, payload any) error {
		_, e := p.ApplyCommand(ctx, s, contracts.RoomCommand{PlayerID: id, UserID: id, Type: kind, Payload: payload, SentAt: time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)})
		return e
	}
	for _, id := range []string{"preview-player", "preview-rival"} {
		if e = apply(id, "connect", nil); e != nil {
			return nil, e
		}
	}
	if e = apply("preview-rival", "match_ready", map[string]any{"ready": true}); e != nil {
		return nil, e
	}
	if e = apply("preview-player", "match_begin", nil); e != nil {
		return nil, e
	}
	for _, id := range s.PlayerOrder {
		if e = apply(id, "game_ready", nil); e != nil {
			return nil, e
		}
	}
	frames := map[string]any{}
	capture := func(scene string) {
		view, _ := p.BuildPlayerView(ctx, s, game.ViewRequest{PlayerID: "preview-player", MatchID: "preview-sevenwonders-r1", Seq: 2, PlayerProfiles: map[string]game.PlayerProfile{"preview-player": {DisplayName: "预览玩家"}, "preview-rival": {DisplayName: "文明对手"}}})
		b, _ := json.Marshal(view)
		var out map[string]any
		_ = json.Unmarshal(b, &out)
		frames[scene] = out
	}
	capture("draft")
	for i := 0; i < 300 && s.Status != StatusEnd; i++ {
		if s.Status == StatusPlaying && s.Age == 1 && removedCount(s) == 0 {
			capture("opening")
		}
		if s.Status == StatusPlaying && s.Age == 1 && removedCount(s) >= 8 {
			if _, ok := frames["play"]; !ok {
				capture("play")
			}
		}
		if s.Status == StatusProgress && s.CurrentPlayer == "preview-player" {
			if _, ok := frames["progress"]; !ok {
				capture("progress")
			}
		}
		if s.Status == StatusStarter {
			if _, ok := frames["starter"]; !ok {
				capture("starter")
			}
		}
		v, k, e := chooseMove(ctx, s, s.CurrentPlayer)
		if e != nil {
			return nil, e
		}
		if e = apply(s.CurrentPlayer, k, v); e != nil {
			return nil, e
		}
	}
	capture("result")
	if _, ok := frames["progress"]; !ok {
		frames["progress"] = frames["play"]
	}
	return frames, nil
}

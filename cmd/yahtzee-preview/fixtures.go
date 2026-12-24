package main

import (
	"context"
	"encoding/json"
	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
	"github.com/nciyuan9264/game-platform/internal/plugins/yahtzee"
	"os"
	"time"
)

// Fixtures use the production rules and public view builder, with a fixed seed.
func writeFixtures(path string) error {
	ctx := context.Background()
	p := yahtzee.Definition()
	fixtures := map[string]any{}
	for _, scene := range []string{"play", "roll", "result"} {
		state, e := p.Engine.InitRoom(ctx, game.RoomConfig{RoomID: "PREVIEW-YAHTZEE", OwnerPlayerID: human, MaxPlayers: 4, RandomSeed: 42})
		if e != nil {
			return e
		}
		s := state.(*yahtzee.State)
		apply := func(id, kind string, payload any, at time.Time) error {
			_, err := p.Engine.ApplyCommand(ctx, s, contracts.RoomCommand{PlayerID: id, UserID: id, Type: kind, Payload: payload, SentAt: at})
			return err
		}
		at := time.Now().UTC()
		if e = apply(human, "connect", nil, at); e != nil {
			return e
		}
		for i := 1; i <= 3; i++ {
			if e = apply(human, "match_add_ai", map[string]any{"seatIndex": i}, at); e != nil {
				return e
			}
		}
		if e = apply(human, "match_begin", nil, at); e != nil {
			return e
		}
		if e = apply(human, "game_ready", nil, at); e != nil {
			return e
		}
		if scene == "roll" {
			if e = apply(human, "game_roll_dice", map[string]any{"turnNumber": s.TurnNumber, "phaseVersion": s.PhaseVersion}, at); e != nil {
				return e
			}
		}
		if scene == "result" {
			for s.Status != "end" {
				commands, e := p.Scheduler.PendingCommands(ctx, s)
				if e != nil {
					return e
				}
				command := commands[0]
				if e = apply(command.PlayerID, command.Type, command.Payload, command.ExecuteAt); e != nil {
					return e
				}
			}
		}
		view, e := p.Engine.BuildPlayerView(ctx, s, game.ViewRequest{PlayerID: human, MatchID: "preview-yahtzee-r1", Seq: 2, PlayerProfiles: map[string]game.PlayerProfile{human: {DisplayName: "预览玩家"}}})
		if e != nil {
			return e
		}
		fixtures[scene] = view
	}
	blob, e := json.MarshalIndent(fixtures, "", "  ")
	if e != nil {
		return e
	}
	return os.WriteFile(path, append(blob, '\n'), 0644)
}

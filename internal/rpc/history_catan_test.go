package rpc

import (
	"context"
	"encoding/json"
	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/history"
	"testing"
)

func TestCatanReplayDoesNotExposePrivateCommandPayload(t *testing.T) {
	payload, err := history.EncodeReplayFrame(1, map[string]any{"roomData": map[string]any{"players": map[string]any{}, "playerOrder": []string{}, "gameStatus": "action"}, "playersData": map[string]any{}, "result": nil})
	if err != nil {
		t.Fatal(err)
	}
	event := &history.Event{Seq: 1, PlayerID: "alice", CommandType: "game_discard", Payload: json.RawMessage(`{"resources":[4,3,0,0,0]}`), ReplayPayload: payload}
	snapshot, err := (&Handler{}).buildReplaySnapshot(context.Background(), history.Game{GameType: contracts.GameCatan, ReplaySchemaVersion: 1}, nil, event, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Catan.CurrentEvent == nil || snapshot.Catan.CurrentEvent.PayloadJSON != nil {
		t.Fatal("private discard payload leaked")
	}
	if len(event.Payload) == 0 {
		t.Fatal("audit payload was deleted")
	}
}

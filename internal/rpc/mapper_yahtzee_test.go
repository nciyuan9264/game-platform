package rpc

import (
	platform "github.com/nciyuan9264/game-platform-client/kitex_gen/pam/game/platform/v1"
	"github.com/nciyuan9264/game-platform/internal/contracts"
	"testing"
)

func TestYahtzeeRoomMetricsBound(t *testing.T) {
	metric := roomMetrics(contracts.RoomRecord{GameType: contracts.GameYahtzee, ProgressCurrent: 7, ProgressTotal: 52})
	if metric.Yahtzee == nil || metric.Yahtzee.ProgressCurrent != 7 || metric.Yahtzee.ProgressTotal != 52 {
		t.Fatal(metric)
	}
}

func TestYahtzeeRoomTimeout(t *testing.T) {
	if seconds, err := createRoomTurnTimeoutSeconds(contracts.GameYahtzee, &platform.CreateRoomReq{}); err != nil || seconds != 120 {
		t.Fatal(seconds, err)
	}
	wrong := int32(60)
	if _, err := createRoomTurnTimeoutSeconds(contracts.GameYahtzee, &platform.CreateRoomReq{TurnTimeoutSeconds: &wrong}); err == nil {
		t.Fatal("Yahtzee accepted a different hand timeout")
	}
}

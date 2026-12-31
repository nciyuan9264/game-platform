package rpc

import (
	platform "github.com/nciyuan9264/game-platform-client/kitex_gen/pam/game/platform/v1"
	"github.com/nciyuan9264/game-platform/internal/contracts"
	"testing"
)

func TestHunaoMetricsAndTimeout(t *testing.T) {
	metric := roomMetrics(contracts.RoomRecord{GameType: contracts.GameHunao, ProgressCurrent: 2, ProgressTotal: 4})
	if metric.Hunao == nil || metric.Hunao.ProgressCurrent != 2 || metric.Hunao.ProgressTotal != 4 {
		t.Fatal("invalid Hunao metrics")
	}
	if seconds, e := createRoomTurnTimeoutSeconds(contracts.GameHunao, &platform.CreateRoomReq{}); e != nil || seconds != 120 {
		t.Fatal(seconds, e)
	}
	wrong := int32(30)
	if _, e := createRoomTurnTimeoutSeconds(contracts.GameHunao, &platform.CreateRoomReq{TurnTimeoutSeconds: &wrong}); e == nil {
		t.Fatal("accepted unsupported timeout")
	}
}

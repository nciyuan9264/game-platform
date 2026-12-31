package rpc

import (
	platform "github.com/nciyuan9264/game-platform-client/kitex_gen/pam/game/platform/v1"
	"github.com/nciyuan9264/game-platform/internal/contracts"
	"testing"
)

func TestCascadiaProgressSurvivesThriftRoundTrip(t *testing.T) {
	metrics := roomMetrics(contracts.RoomRecord{GameType: contracts.GameCascadia, ProgressCurrent: 27, ProgressTotal: 80})
	if metrics.CountSetFieldsRoomMetrics() != 1 || metrics.Cascadia == nil {
		t.Fatal("missing Cascadia metrics union")
	}
	b := make([]byte, metrics.BLength())
	metrics.FastWriteNocopy(b, nil)
	var out platform.RoomMetrics
	if _, err := out.FastRead(b); err != nil {
		t.Fatal(err)
	}
	if out.Cascadia.ProgressCurrent != 27 || out.Cascadia.ProgressTotal != 80 {
		t.Fatal("lost bounded twenty-turn progress")
	}
}

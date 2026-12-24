package rpc

import (
	platform "github.com/nciyuan9264/game-platform-client/kitex_gen/pam/game/platform/v1"
	"github.com/nciyuan9264/game-platform/internal/contracts"
	"testing"
)

func TestCarcassonneRoomMetricsThriftRoundTrip(t *testing.T) {
	metrics := roomMetrics(contracts.RoomRecord{GameType: contracts.GameCarcassonne, ProgressCurrent: 25, ProgressTotal: 71})
	if metrics.CountSetFieldsRoomMetrics() != 1 || metrics.Carcassonne == nil {
		t.Fatal("missing metrics variant")
	}
	buffer := make([]byte, metrics.BLength())
	metrics.FastWriteNocopy(buffer, nil)
	var restored platform.RoomMetrics
	if _, e := restored.FastRead(buffer); e != nil {
		t.Fatal(e)
	}
	if restored.Carcassonne.ProgressCurrent != 25 || restored.Carcassonne.ProgressTotal != 71 {
		t.Fatal("lost bounded progress")
	}
}

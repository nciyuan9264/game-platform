package rpc

import (
	platform "github.com/nciyuan9264/game-platform-client/kitex_gen/pam/game/platform/v1"
	"github.com/nciyuan9264/game-platform/internal/contracts"
	"testing"
)

func TestCatanRoomMetricsSurviveThriftCodecWithoutInventingProgress(t *testing.T) {
	info := &platform.RoomInfo{RoomID: "catan-codec", GameType: contracts.GameCatan, Status: "match", Visibility: "private", OwnerUserID: "3", OwnerPlayerID: "3", MaxPlayers: 4, CurrentMatchID: "catan-r1", CurrentMatchStatus: "preparing", NextRoundNo: 2, Players: []*platform.RoomPlayer{}, Metrics: roomMetrics(contracts.RoomRecord{GameType: contracts.GameCatan, ProgressCurrent: 99, ProgressTotal: 100})}
	if info.Metrics.CountSetFieldsRoomMetrics() != 1 || info.Metrics.Catan == nil {
		t.Fatal("Catan metrics union is empty")
	}
	buffer := make([]byte, info.BLength())
	if info.FastWriteNocopy(buffer, nil) != len(buffer) {
		t.Fatal("Catan codec length mismatch")
	}
	decoded := &platform.RoomInfo{}
	if _, err := decoded.FastRead(buffer); err != nil {
		t.Fatal(err)
	}
	if decoded.Metrics.Catan == nil || decoded.Metrics.Catan.ProgressCurrent != 0 || decoded.Metrics.Catan.ProgressTotal != 0 {
		t.Fatal("Catan exposed invented progress")
	}
}

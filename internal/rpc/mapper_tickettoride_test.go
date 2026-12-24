package rpc

import (
	platform "github.com/nciyuan9264/game-platform-client/kitex_gen/pam/game/platform/v1"
	"github.com/nciyuan9264/game-platform/internal/contracts"
	"testing"
)

func TestTicketToRideMetricsNeverInventProgress(t *testing.T) {
	metrics := roomMetrics(contracts.RoomRecord{GameType: contracts.GameTicketToRide, ProgressCurrent: 31, ProgressTotal: 100})
	info := &platform.RoomInfo{RoomID: "ttr", GameType: contracts.GameTicketToRide, Status: "match", Visibility: "public", OwnerUserID: "u", OwnerPlayerID: "p", MaxPlayers: 5, CurrentMatchID: "r1", Players: []*platform.RoomPlayer{}, Metrics: metrics}
	if metrics.Tickettoride == nil || metrics.CountSetFieldsRoomMetrics() != 1 {
		t.Fatal("missing game metrics")
	}
	buffer := make([]byte, info.BLength())
	info.FastWriteNocopy(buffer, nil)
	out := &platform.RoomInfo{}
	if _, err := out.FastRead(buffer); err != nil {
		t.Fatal(err)
	}
	if out.Metrics.Tickettoride.ProgressCurrent != 0 || out.Metrics.Tickettoride.ProgressTotal != 0 {
		t.Fatal("invented progress")
	}
}

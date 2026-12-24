package rpc

import (
	"testing"

	platform "github.com/nciyuan9264/game-platform-client/kitex_gen/pam/game/platform/v1"
	"github.com/nciyuan9264/game-platform/internal/contracts"
)

func TestAzulRoomInfoThriftRoundTrip(t *testing.T) {
	// Exercise the actual response codec: an empty metrics union panics even
	// though room creation has already persisted successfully.
	info := &platform.RoomInfo{
		RoomID: "azul-codec", GameType: contracts.GameAzul, Status: "match",
		Visibility: "private", OwnerUserID: "3", OwnerPlayerID: "3",
		MaxPlayers: 4, CurrentMatchID: "azul-codec-r1", CurrentMatchStatus: "preparing",
		NextRoundNo: 2, Players: []*platform.RoomPlayer{},
		Metrics: roomMetrics(contracts.RoomRecord{GameType: contracts.GameAzul}),
	}
	if info.Metrics == nil || info.Metrics.CountSetFieldsRoomMetrics() != 1 {
		t.Fatal("Azul must provide exactly one room metrics variant")
	}
	buffer := make([]byte, info.BLength())
	if written := info.FastWriteNocopy(buffer, nil); written != len(buffer) {
		t.Fatalf("written %d, expected %d", written, len(buffer))
	}
	decoded := &platform.RoomInfo{}
	if _, err := decoded.FastRead(buffer); err != nil {
		t.Fatal(err)
	}
	if decoded.Metrics.GetAzul() == nil || decoded.Metrics.GetAzul().ProgressTotal != 0 {
		t.Fatal("Azul metrics must survive serialization without a fabricated total")
	}
}

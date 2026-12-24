package rpc

import (
	platform "github.com/nciyuan9264/game-platform-client/kitex_gen/pam/game/platform/v1"
	"github.com/nciyuan9264/game-platform/internal/contracts"
	"testing"
)

func TestSevenWondersRoomMetrics(t *testing.T) {
	m := roomMetrics(contracts.RoomRecord{GameType: contracts.GameSevenWonders, ProgressCurrent: 21, ProgressTotal: 60})
	if m.Sevenwonders == nil || m.Sevenwonders.ProgressCurrent != 21 || m.Sevenwonders.ProgressTotal != 60 {
		t.Fatal(m)
	}
	buf := make([]byte, m.BLength())
	m.FastWrite(buf)
	var out platform.RoomMetrics
	if _, e := out.FastRead(buf); e != nil || out.Sevenwonders == nil {
		t.Fatal(e)
	}
}

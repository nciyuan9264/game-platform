package transport

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/nats-io/nats.go"
	"github.com/nciyuan9264/game-platform/internal/contracts"
)

func replayMessage(t *testing.T, kind string, seq int64) *nats.Msg {
	t.Helper()
	payload, err := json.Marshal(contracts.CommandLogRecord{MatchID: "match", Kind: kind, Seq: seq})
	if err != nil {
		t.Fatal(err)
	}
	return &nats.Msg{Data: payload}
}

func TestCommandReplayRetriesBeforeReturningDurableFence(t *testing.T) {
	calls := 0
	logs, err := readCommandLog("match", 0, 1, func(int) ([]*nats.Msg, error) {
		calls++
		if calls == 1 {
			return nil, nats.ErrTimeout
		}
		return []*nats.Msg{replayMessage(t, contracts.CommandLogKindOwnerFence, 0)}, nil
	})
	if err != nil || len(logs) != 1 || logs[0].Kind != contracts.CommandLogKindOwnerFence || calls != 2 {
		t.Fatalf("replay after delayed fence: logs=%+v calls=%d err=%v", logs, calls, err)
	}
}

func TestCommandReplayReadsPastPartialBatches(t *testing.T) {
	calls := 0
	logs, err := readCommandLog("match", 1, 3, func(int) ([]*nats.Msg, error) {
		calls++
		if calls == 1 {
			return []*nats.Msg{replayMessage(t, contracts.CommandLogKindOwnerFence, 0)}, nil
		}
		return []*nats.Msg{
			replayMessage(t, contracts.CommandLogKindCommand, 1),
			replayMessage(t, contracts.CommandLogKindCommand, 2),
		}, nil
	})
	if err != nil || len(logs) != 2 || logs[0].Kind != contracts.CommandLogKindOwnerFence || logs[1].Seq != 2 || calls != 2 {
		t.Fatalf("partial replay: logs=%+v calls=%d err=%v", logs, calls, err)
	}
}

func TestCommandReplayRejectsIncompleteDurableLog(t *testing.T) {
	calls := 0
	logs, err := readCommandLog("match", 0, 2, func(int) ([]*nats.Msg, error) {
		calls++
		if calls == 1 {
			return []*nats.Msg{replayMessage(t, contracts.CommandLogKindOwnerFence, 0)}, nil
		}
		return nil, nats.ErrTimeout
	})
	if !errors.Is(err, nats.ErrTimeout) || logs != nil || calls != 1+commandReplayRetries {
		t.Fatalf("incomplete replay: logs=%+v calls=%d err=%v", logs, calls, err)
	}
}

func TestCommandReplaySkipsFetchForEmptyDurableLog(t *testing.T) {
	logs, err := readCommandLog("match", 0, 0, func(int) ([]*nats.Msg, error) {
		t.Fatal("empty durable log should not fetch")
		return nil, nil
	})
	if err != nil || len(logs) != 0 {
		t.Fatalf("empty replay: logs=%+v err=%v", logs, err)
	}
}

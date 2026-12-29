package roomhost

import (
	"context"
	"testing"
	"time"

	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
)

func TestAIRequestPacingRanges(t *testing.T) {
	for _, tc := range []struct {
		class game.AIPacingClass
		min   time.Duration
		max   time.Duration
	}{{game.AIPacingDecision, 3 * time.Second, 5 * time.Second}, {game.AIPacingFollowup, time.Second, 2 * time.Second}} {
		for i := 0; i < 200; i++ {
			delay := aiRequestDelay(game.AIRequest{Pacing: tc.class}, time.Now())
			if delay < tc.min || delay > tc.max {
				t.Fatalf("%s delay %s outside %s–%s", tc.class, delay, tc.min, tc.max)
			}
		}
	}
}

func TestAIRequestDeadlineLeavesPlannerBudget(t *testing.T) {
	now := time.Now()
	req := game.AIRequest{Pacing: game.AIPacingDecision, Timeout: 750 * time.Millisecond, Deadline: now.Add(2600 * time.Millisecond)}
	if got := aiRequestDelay(req, now); got != 1750*time.Millisecond {
		t.Fatalf("delay=%s, want 1.75s with planner budget", got)
	}
	req.Deadline = now.Add(500 * time.Millisecond)
	if got := aiRequestDelay(req, now); got != 0 {
		t.Fatalf("near-expiry delay=%s, want immediate", got)
	}
}

func TestAIRequestPreservesLegacyExplicitDelay(t *testing.T) {
	if got := aiRequestDelay(game.AIRequest{Delay: 5 * time.Second}, time.Now()); got != 5*time.Second {
		t.Fatalf("Acquire legacy delay changed: %s", got)
	}
	t.Setenv("ROOMHOST_AI_THINK_DELAY_MIN_MS", "1300")
	t.Setenv("ROOMHOST_AI_THINK_DELAY_MAX_MS", "1300")
	if got := aiRequestDelay(game.AIRequest{}, time.Now()); got != 1300*time.Millisecond {
		t.Fatalf("legacy default delay=%s", got)
	}
}

func TestAIRequestPacingConfiguration(t *testing.T) {
	t.Setenv("ROOMHOST_AI_DECISION_DELAY_MIN_MS", "4000")
	t.Setenv("ROOMHOST_AI_DECISION_DELAY_MAX_MS", "4000")
	t.Setenv("ROOMHOST_AI_FOLLOWUP_DELAY_MIN_MS", "1200")
	t.Setenv("ROOMHOST_AI_FOLLOWUP_DELAY_MAX_MS", "1200")
	if got := aiRequestDelay(game.AIRequest{Pacing: game.AIPacingDecision}, time.Now()); got != 4*time.Second {
		t.Fatalf("decision delay=%s", got)
	}
	if got := aiRequestDelay(game.AIRequest{Pacing: game.AIPacingFollowup}, time.Now()); got != 1200*time.Millisecond {
		t.Fatalf("followup delay=%s", got)
	}
}

func TestPendingAIKeepsSameDecisionAndCancelsChangedPhase(t *testing.T) {
	t.Setenv("ROOMHOST_AI_DECISION_DELAY_MIN_MS", "10000")
	t.Setenv("ROOMHOST_AI_DECISION_DELAY_MAX_MS", "10000")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	actor := &RoomActor{ctx: ctx, cancel: cancel, host: &Host{store: &fakeRoomhostStore{}, nodeID: "pacing-host"},
		record: contracts.RoomRecord{RoomID: "pacing-room", GameType: "test", Epoch: 1}, match: contracts.MatchRecord{MatchID: "pacing-match"}}
	req := game.AIRequest{RoomID: "pacing-room", PlayerID: "ai-1", Pacing: game.AIPacingDecision, DecisionKey: "turn-1:phase-1"}
	actor.mu.Lock()
	actor.scheduleAIRequestsLocked([]game.AIRequest{req}, "trace")
	first := actor.aiPending[req.PlayerID]
	actor.scheduleAIRequestsLocked([]game.AIRequest{req}, "trace")
	if got := actor.aiPending[req.PlayerID]; got.generation != first.generation {
		actor.mu.Unlock()
		t.Fatal("same decision restarted its wait")
	}
	req.DecisionKey = "turn-1:phase-2"
	actor.scheduleAIRequestsLocked([]game.AIRequest{req}, "trace")
	if got := actor.aiPending[req.PlayerID]; got.generation == first.generation || got.key != req.DecisionKey {
		actor.mu.Unlock()
		t.Fatal("new phase did not replace pending AI")
	}
	actor.scheduleAIRequestsLocked(nil, "trace")
	if len(actor.aiPending) != 0 {
		actor.mu.Unlock()
		t.Fatal("inactive AI decisions were retained")
	}
	actor.mu.Unlock()
}

func TestApplyAIRejectsCancelledOrStaleDecisionBeforeEngine(t *testing.T) {
	actor := &RoomActor{record: contracts.RoomRecord{Epoch: 2}, match: contracts.MatchRecord{MatchID: "match-2"},
		aiPending: map[string]aiRun{"ai": {key: "new-phase"}}}
	req := game.AIRequest{PlayerID: "ai", DecisionKey: "new-phase"}
	cmd := contracts.RoomCommand{MatchID: "match-2", Epoch: 2}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, applied := actor.applyAI(ctx, req, cmd); applied {
		t.Fatal("cancelled decision reached the engine")
	}
	cmd.MatchID = "match-1"
	if _, applied := actor.applyAI(context.Background(), req, cmd); applied {
		t.Fatal("previous match decision reached the engine")
	}
	cmd.MatchID, cmd.Epoch = "match-2", 1
	if _, applied := actor.applyAI(context.Background(), req, cmd); applied {
		t.Fatal("previous owner decision reached the engine")
	}
	cmd.Epoch = 2
	req.DecisionKey = "old-phase"
	if _, applied := actor.applyAI(context.Background(), req, cmd); applied {
		t.Fatal("previous phase decision reached the engine")
	}
}

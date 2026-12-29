package roomhost

import (
	"context"
	"math/rand"
	"time"

	"github.com/nciyuan9264/game-platform/internal/contracts"
	"github.com/nciyuan9264/game-platform/internal/game"
)

type aiRun struct {
	key        string
	generation uint64
	cancel     context.CancelFunc
}

func aiRequestDelay(req game.AIRequest, now time.Time) time.Duration {
	if req.Pacing == "" {
		if req.Delay > 0 {
			return req.Delay
		}
		return aiThinkDelay()
	}
	minMs, maxMs := 3000, 5000
	minKey, maxKey := "ROOMHOST_AI_DECISION_DELAY_MIN_MS", "ROOMHOST_AI_DECISION_DELAY_MAX_MS"
	if req.Pacing == game.AIPacingFollowup {
		minMs, maxMs = 1000, 2000
		minKey, maxKey = "ROOMHOST_AI_FOLLOWUP_DELAY_MIN_MS", "ROOMHOST_AI_FOLLOWUP_DELAY_MAX_MS"
	}
	minMs = max(0, envInt(minKey, minMs))
	maxMs = max(minMs, envInt(maxKey, maxMs))
	delay := time.Duration(minMs) * time.Millisecond
	if maxMs > minMs {
		delay += time.Duration(rand.Intn(maxMs-minMs+1)) * time.Millisecond
	}
	if !req.Deadline.IsZero() {
		budget := req.Timeout
		if budget <= 0 {
			budget = aiDecisionTimeout
		}
		available := req.Deadline.Sub(now) - budget - 100*time.Millisecond
		if available < delay {
			delay = max(time.Duration(0), available)
		}
	}
	return delay
}

// Caller holds r.mu. One pending decision per player survives repeated snapshots;
// a new phase or match cancels the previous decision rather than dispatching it later.
func (r *RoomActor) scheduleAIRequestsLocked(requests []game.AIRequest, traceID string) {
	wanted := make(map[string]string, len(requests))
	for _, req := range requests {
		if req.DecisionKey != "" {
			wanted[req.PlayerID] = req.DecisionKey
		}
	}
	for player, active := range r.aiPending {
		if key, ok := wanted[player]; !ok || key != active.key {
			active.cancel()
			delete(r.aiPending, player)
		}
	}
	for _, req := range requests {
		matchID, epoch := r.match.MatchID, r.record.Epoch
		if req.GameType == "" {
			req.GameType = r.record.GameType
		}
		if req.DecisionKey == "" {
			go r.runAI(r.ctx, req, traceID, matchID, epoch)
			continue
		}
		if active, ok := r.aiPending[req.PlayerID]; ok && active.key == req.DecisionKey {
			continue
		}
		if r.aiPending == nil {
			r.aiPending = make(map[string]aiRun)
		}
		r.aiGeneration++
		generation := r.aiGeneration
		ctx, cancel := context.WithCancel(r.ctx)
		r.aiPending[req.PlayerID] = aiRun{key: req.DecisionKey, generation: generation, cancel: cancel}
		go func(req game.AIRequest, matchID string, epoch int64) {
			defer cancel()
			defer func() {
				r.mu.Lock()
				defer r.mu.Unlock()
				if active, ok := r.aiPending[req.PlayerID]; ok && active.generation == generation {
					delete(r.aiPending, req.PlayerID)
				}
			}()
			r.runAI(ctx, req, traceID, matchID, epoch)
		}(req, matchID, epoch)
	}
}

func (r *RoomActor) cancelAILocked() {
	for player, active := range r.aiPending {
		active.cancel()
		delete(r.aiPending, player)
	}
}

// Check cancellation under the same lock as Apply, so a command waiting for
// the room lock cannot outlive the phase that requested it.
func (r *RoomActor) applyAI(ctx context.Context, req game.AIRequest, cmd contracts.RoomCommand) (contracts.CommandAck, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if ctx.Err() != nil || r.closed || cmd.MatchID != r.match.MatchID || cmd.Epoch != r.record.Epoch {
		return contracts.CommandAck{}, false
	}
	if req.DecisionKey != "" {
		active, ok := r.aiPending[req.PlayerID]
		if !ok || active.key != req.DecisionKey {
			return contracts.CommandAck{}, false
		}
	}
	return r.applyLocked(ctx, cmd), true
}

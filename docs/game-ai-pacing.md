# Game AI pacing baseline

This policy applies to Azul, Catan, Ticket to Ride, Seven Wonders Duel,
Yahtzee and Carcassonne. Acquire keeps its existing five-second delay.

## Player-visible cadence

| Decision | Waiting time | Examples |
| --- | --- | --- |
| Normal decision | Random 3–5 seconds | First action of a turn, Azul tile choice, Carcassonne tile placement |
| Followup | Random 1–2 seconds | Second train-card draw, dice holds/re-rolls, setup road, meeple placement, pending wonder effect |
| Timeout takeover | No presentation wait | The scheduled timeout executes the existing legal fallback immediately |

Azul v3 uses an explicit six-second decision delay to leave room for its
one-second selection wait, two-second pick hold, flight and one-second landing
hold. It keeps decision-key deduplication and does not change other games'
random pacing ranges.

The wait happens before the planner; the planner retains its existing 750 ms
budget. The remaining turn deadline caps the wait and reserves planner time
plus 100 ms. A nearly expired turn skips presentation waiting. Random pacing
does not consume the game's deterministic random stream or alter replay data.

Catan trade responses are independent decisions. Its current player's
consecutive constructions, trades and development-card actions are followups.
Seven Wonders Duel's consecutive initial draft picks and pending effects are
followups; a new ordinary building decision uses normal pacing.

## Scheduler requirements

- Keep one pending decision per player and decision key.
- Repeated snapshots for the same decision retain the original waiting time.
- A changed phase, action, match or owner epoch invalidates old work.
- Independent Catan discarders retain their waits when another player discards.
- Check cancellation under the room lock before applying an AI command.
- Finish persistence before cancelling a completed match's pending decisions.
- Room shutdown cancels timers and pending planners.

## Configuration and verification

RoomHost owns the default ranges. Plugins opt in with `AIRequest.Pacing`,
`DecisionKey` and `Deadline`; plugins without pacing preserve their old delay.
Optional millisecond overrides are:

- `ROOMHOST_AI_DECISION_DELAY_MIN_MS` / `ROOMHOST_AI_DECISION_DELAY_MAX_MS`
- `ROOMHOST_AI_FOLLOWUP_DELAY_MIN_MS` / `ROOMHOST_AI_FOLLOWUP_DELAY_MAX_MS`

`ai_decision_scheduled` and `ai_decision_dispatch` runtime events include
`pacing`, `decisionKey` and `delayMs`. Validate the selected wait and the actual
command timestamps in a private room, including a normal-to-followup transition,
then close the test room. Run games serially on the production server.

Changes to scheduling alone can use the compatible-runtime release procedure
in [the release runbook](game-release-runbook.md). Deploy only the six opted-in
RoomHosts, retain occupied draining slots, and keep engine/replay versions.
The manual deploy workflow's `ai-pacing` component selects exactly these six
games and rolls out one slot at a time. Supply the explicit compatibility reason
and disable deployment notifications.

Automated regression lives in `internal/roomhost/ai_pacing_test.go` and
`internal/plugins/catan/ai_pacing_test.go`, alongside the existing game-rule,
timeout and replay regressions. Run `go test -race ./internal/roomhost` for
pending-decision lifecycle changes.

package game

// AIPacingClass describes presentation cadence, independent of planner cost.
type AIPacingClass string

const (
	AIPacingDecision AIPacingClass = "decision"
	AIPacingFollowup AIPacingClass = "followup"
)

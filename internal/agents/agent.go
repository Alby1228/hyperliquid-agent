package agents

import "context"

// Agent is the interface that all specialist and chief agents implement.
type Agent interface {
	// Name returns the agent identifier ("tech", "derivatives", "sentiment", "onchain", "risk").
	Name() string

	// Analyze runs the agent's analysis and returns a vote.
	// Must respect ctx deadline (30s timeout typical).
	// On any error, the caller should treat this as a flat/abstain vote, not a veto.
	Analyze(ctx context.Context, input *AgentInput) (*AgentVote, error)
}

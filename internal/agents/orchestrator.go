package agents

import (
	"context"
	"log"
	"sync"
	"time"

	"hyperliquid-agent/internal/config"
)

// Orchestrator runs the multi-agent decision pipeline.
// It fans out to all 5 voting agents in parallel, collects results,
// and aggregates votes. Gating (veto/majority), weight loading and the
// chief call are driven by the engine, which owns the ledger.
type Orchestrator struct {
	Tech        Agent
	Derivatives Agent
	Sentiment   Agent
	Onchain     Agent
	Risk        Agent
	Chief       *ChiefAgent

	Timeout time.Duration // per-agent timeout, default 30s
}

// NewOrchestrator creates a new Orchestrator with all agents.
func NewOrchestrator(tech, deriv, sent, onchain, risk Agent, chief *ChiefAgent) *Orchestrator {
	return &Orchestrator{
		Tech: tech, Derivatives: deriv, Sentiment: sent,
		Onchain: onchain, Risk: risk, Chief: chief,
		Timeout: 30 * time.Second,
	}
}

// UpdateModels propagates AI config changes to all LLM agents.
// Tech and derivatives use the primary model; sentiment and onchain use
// the lightweight model when configured (fall back to primary otherwise).
// The chief agent always uses the primary model.
func (o *Orchestrator) UpdateModels(cfg *config.AIConfig) {
	setModel := func(a Agent, model string) {
		switch ag := a.(type) {
		case *TechAgent:
			ag.SetModel(model)
		case *DerivativesAgent:
			ag.SetModel(model)
		case *SentimentAgent:
			ag.SetModel(model)
		case *OnchainAgent:
			ag.SetModel(model)
		}
	}

	light := cfg.LightModel
	if light == "" {
		light = cfg.Model
	}

	setModel(o.Tech, cfg.Model)
	setModel(o.Derivatives, cfg.Model)
	setModel(o.Sentiment, light)
	setModel(o.Onchain, light)

	if o.Chief != nil {
		o.Chief.SetModel(cfg.Model)
	}

	log.Printf("[orchestrator] agent models updated: primary=%s light=%s", cfg.Model, light)
}

// RunVotePhase fans out to all 5 voting agents in parallel and collects results.
// Returns the aggregated VoteResult. Agents that error or time out produce
// a flat/abstain vote — they do not block the pipeline.
func (o *Orchestrator) RunVotePhase(ctx context.Context, input *AgentInput) *VoteResult {
	agents := []Agent{o.Tech, o.Derivatives, o.Sentiment, o.Onchain, o.Risk}
	votes := make([]*AgentVote, len(agents))
	var wg sync.WaitGroup
	abstentions := make([]bool, len(agents))

	for i, agent := range agents {
		wg.Add(1)
		go func(idx int, a Agent) {
			defer wg.Done()

			agentCtx, cancel := context.WithTimeout(ctx, o.Timeout)
			defer cancel()

			vote, err := a.Analyze(agentCtx, input)
			if err != nil || vote == nil {
				// Timeout or error = flat/abstain vote (not veto).
				abstentions[idx] = true
				votes[idx] = &AgentVote{
					Agent:        a.Name(),
					Direction:    "flat",
					Confidence:   0,
					SizeFraction: 0,
					Veto:         false,
					Rationale:    "agent error or timeout",
					EntryPrice:   input.CurrentPrice,
				}
				return
			}
			// Ensure the agent name is set.
			if vote.Agent == "" {
				vote.Agent = a.Name()
			}
			votes[idx] = vote
		}(i, agent)
	}

	wg.Wait()

	result := aggregateVotes(votes)

	// Count abstentions (timeouts/errors) for the data-anomaly gate.
	absCount := 0
	for _, a := range abstentions {
		if a {
			absCount++
		}
	}
	result.AbstentionCount = absCount

	return result
}

// aggregateVotes collects votes, checks veto, checks majority consensus,
// and compiles a VoteResult.
func aggregateVotes(votePtrs []*AgentVote) *VoteResult {
	votes := make([]AgentVote, 0, len(votePtrs))
	for _, v := range votePtrs {
		if v != nil {
			votes = append(votes, *v)
		}
	}

	vetoed, vetoBy, vetoReasons := CheckVeto(votes)
	consensusMet, consensusDirection := CheckMajority(votes)

	return &VoteResult{
		Votes:              votes,
		Vetoed:             vetoed,
		VetoBy:             vetoBy,
		VetoReasons:        vetoReasons,
		ConsensusMet:       consensusMet,
		ConsensusDirection: consensusDirection,
	}
}

// CheckVeto returns true if any vote has Veto=true, along with
// the list of vetoing agents and their reasons.
func CheckVeto(votes []AgentVote) (vetoed bool, vetoBy []string, vetoReasons []string) {
	for _, v := range votes {
		if v.Veto {
			vetoed = true
			vetoBy = append(vetoBy, v.Agent)
			if v.VetoReason != "" {
				vetoReasons = append(vetoReasons, v.VetoReason)
			}
		}
	}
	return
}

// CheckMajority checks if at least 3 non-flat votes agree on the same direction.
// Returns true and the direction if consensus is met.
func CheckMajority(votes []AgentVote) (consensus bool, direction string) {
	longCount := 0
	shortCount := 0

	for _, v := range votes {
		switch v.Direction {
		case "long":
			longCount++
		case "short":
			shortCount++
		}
	}

	if longCount >= 3 {
		return true, "long"
	}
	if shortCount >= 3 {
		return true, "short"
	}

	return false, ""
}

// CalculateWeightedScore computes a weighted directional score from votes.
// Each vote contributes: weight * confidence * (1 for long, -1 for short, 0 for flat).
// Result is in range [-1, 1].
func CalculateWeightedScore(votes []AgentVote, weights AgentWeights) float64 {
	score := 0.0
	totalWeight := 0.0

	for _, v := range votes {
		w, ok := weights[v.Agent]
		if !ok {
			w = 0.20 // default weight if agent not found
		}
		totalWeight += w

		switch v.Direction {
		case "long":
			score += w * v.Confidence
		case "short":
			score -= w * v.Confidence
		// flat contributes 0.
		}
	}

	// Normalize so result is in [-1, 1] regardless of absolute weight values.
	if totalWeight > 0 {
		score /= totalWeight
	}

	return score
}

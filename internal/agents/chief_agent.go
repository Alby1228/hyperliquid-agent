package agents

import (
	"context"
	"fmt"
	"strings"

	"hyperliquid-agent/internal/ai"
)

// ChiefAgent is the final decision maker. It consumes all 5 specialist votes
// with their Sharpe-based weights and produces the binding ChiefDecision.
type ChiefAgent struct {
	provider     ai.Provider
	systemPrompt string
	model        string
}

// NewChiefAgent creates a new ChiefAgent with the given AI provider.
func NewChiefAgent(provider ai.Provider) *ChiefAgent {
	return &ChiefAgent{
		provider:     provider,
		systemPrompt: ChiefAgentSystemPrompt,
	}
}

// SetModel overrides the default model for this agent.
func (a *ChiefAgent) SetModel(model string) {
	a.model = model
}

// SetSystemPrompt overrides the default system prompt.
func (a *ChiefAgent) SetSystemPrompt(prompt string) {
	if prompt != "" {
		a.systemPrompt = prompt
	}
}

// Name returns the agent identifier.
func (a *ChiefAgent) Name() string { return "chief" }

// Decide consumes all votes with their weights, last week's per-agent Sharpe
// values, and the current market input to produce the final decision.
// sharpeValues maps agent name → last week's Sharpe ratio (0 when cold-start).
func (a *ChiefAgent) Decide(ctx context.Context, votes []AgentVote, weights AgentWeights, sharpeValues map[string]float64, symbol string, input *AgentInput) (*ChiefDecision, error) {
	vr := aggregateVotePtrs(votes)

	prompt := buildChiefPrompt(vr, weights, sharpeValues, symbol, input)

	req := &ai.ChatRequest{
		Model: a.model,
		Messages: []ai.ChatMessage{
			{Role: "system", Content: a.systemPrompt},
			{Role: "user", Content: prompt},
		},
		Temperature: 0.2, // Lower temperature for decision consistency.
		MaxTokens:   2048,
	}

	resp, err := a.provider.Chat(ctx, req)
	if err != nil {
		return a.hold(fmt.Sprintf("LLM call failed: %v", err), symbol), nil
	}

	decision, err := parseChiefDecision(resp.Choices[0].Message.Content)
	if err != nil {
		return a.hold(fmt.Sprintf("parse error: %v", err), symbol), nil
	}

	if decision.Symbol == "" {
		decision.Symbol = symbol
	}

	return decision, nil
}

// hold returns a safe "hold" decision for error cases.
func (a *ChiefAgent) hold(reason string, symbol string) *ChiefDecision {
	return &ChiefDecision{
		Action:       "hold",
		Symbol:       symbol,
		SizeFraction: 0,
		EntryPrice:   0,
		StopLoss:     0,
		TakeProfit:   0,
		Rationale:    reason,
		Confidence:   0,
	}
}

// buildChiefPrompt constructs the comprehensive prompt for the chief agent.
// sharpeValues maps agent name → last week's Sharpe ratio (0 when cold-start).
func buildChiefPrompt(vr *VoteResult, weights AgentWeights, sharpeValues map[string]float64, symbol string, input *AgentInput) string {
	var sb strings.Builder

	sb.WriteString("=== VOTE SUMMARY ===\n\n")

	// Display each vote with its weight and Sharpe.
	totalWeight := 0.0
	for _, w := range weights {
		totalWeight += w
	}

	sb.WriteString(fmt.Sprintf("Symbol: %s | Current Price: %.4f | %.2f%% 24h\n\n", symbol, input.CurrentPrice, input.Change24h))

	sb.WriteString("--- Individual Votes ---\n")
	for _, v := range vr.Votes {
		w := weights[v.Agent]
		sharpe := sharpeValues[v.Agent]
		vetoFlag := ""
		if v.Veto {
			vetoFlag = fmt.Sprintf(" [VETO: %s]", v.VetoReason)
		}
		sb.WriteString(fmt.Sprintf("%s (weight: %.3f, last-week Sharpe: %+.2f): direction=%s confidence=%.2f size=%.2f%s\n  Rationale: %s\n",
			v.Agent, w, sharpe, v.Direction, v.Confidence, v.SizeFraction, vetoFlag, v.Rationale))
	}

	// Consensus summary.
	sb.WriteString("\n--- Consensus Analysis ---\n")
	if vr.Vetoed {
		sb.WriteString(fmt.Sprintf("VETO ACTIVE by: %s\n", strings.Join(vr.VetoBy, ", ")))
		sb.WriteString(fmt.Sprintf("Veto reasons: %s\n", strings.Join(vr.VetoReasons, "; ")))
		sb.WriteString("ACTION: No new positions allowed when veto is active.\n")
	} else if vr.ConsensusMet {
		sb.WriteString(fmt.Sprintf("CONSENSUS MET on direction: %s\n", vr.ConsensusDirection))
	} else {
		sb.WriteString("NO CONSENSUS — fewer than 3 agents agree on direction.\n")
	}

	sb.WriteString(fmt.Sprintf("Weighted Score: %.4f (positive=bullish, negative=bearish)\n", vr.WeightedScore))

	// Direction tallies.
	longCount, shortCount, flatCount := countDirections(vr.Votes)
	sb.WriteString(fmt.Sprintf("Direction Tally: long=%d short=%d flat=%d\n", longCount, shortCount, flatCount))

	// Agent weight and Sharpe information.
	sb.WriteString("\n--- Agent Weights (Sharpe-based) ---\n")
	for name, w := range weights {
		sharpe := sharpeValues[name]
		sb.WriteString(fmt.Sprintf("%s: weight=%.3f (%.1f%%) last-week Sharpe=%+.2f\n",
			name, w, w/totalWeight*100, sharpe))
	}

	// Account context.
	sb.WriteString("\n=== ACCOUNT CONSTRAINTS ===\n")
	sb.WriteString(fmt.Sprintf("Balance: %.2f | Available Margin: %.2f\n", input.Balance, input.AvailableMargin))
	sb.WriteString(fmt.Sprintf("Today PnL: %.2f | Weekly PnL: %.2f\n", input.TodayPnL, input.WeeklyPnL))
	sb.WriteString(fmt.Sprintf("Max Position Size: %.1f%% of balance | Max Leverage: %dx\n",
		input.MaxPositionPct*100, input.MaxLeverage))
	sb.WriteString(fmt.Sprintf("Max Concurrent Positions: %d | Daily Drawdown Limit: %.1f%%\n",
		input.MaxConcurrentPos, input.DailyDrawdownPct))

	if input.HasPosition {
		sb.WriteString(fmt.Sprintf("\nExisting Position: %s %s | Size: %.4f | PnL: %.2f\n",
			input.PositionCoin, input.PositionDir, input.PositionSize, input.PositionPnL))
	} else {
		sb.WriteString("\nNo existing positions.\n")
	}

	sb.WriteString(fmt.Sprintf("Total Positions: %d/%d\n", input.TotalPositions, input.MaxConcurrentPos))
	sb.WriteString(fmt.Sprintf("Hours Since Listed: %.1f\n", input.HoursSinceListed))

	sb.WriteString("\n=== COST & EXECUTION NOTES ===\n")
	sb.WriteString("Prefer MAKER (limit) orders to save on fees. Default entry is a limit order.\n")
	sb.WriteString("Account is small (<$1k): size conservatively; avoid overtrading (1h cycle).\n")
	sb.WriteString("High-turnover strategies will bleed to fees — only open when conviction is high.\n")
	sb.WriteString("If confidence is moderate, prefer smaller size fractions and wider SL/TP.\n")

	sb.WriteString("\n=== DECISION REQUIRED ===\n")
	sb.WriteString("Based on the vote summary, weights, and account constraints above, make your final decision.\n")
	sb.WriteString("Remember: >=3 agents must agree to open; veto blocks all opens; when uncertain, hold.\n")
	sb.WriteString("\nRespond with valid JSON only.")

	return sb.String()
}

// countDirections tallies the number of votes per direction.
func countDirections(votes []AgentVote) (long, short, flat int) {
	for _, v := range votes {
		switch v.Direction {
		case "long":
			long++
		case "short":
			short++
		default:
			flat++
		}
	}
	return
}

// aggregateVotePtrs is a convenience wrapper that converts pointer slice to
// value slice and calls aggregateVotes. Used by ChiefAgent.Decide.
func aggregateVotePtrs(votePtrs []AgentVote) *VoteResult {
	votes := make([]*AgentVote, len(votePtrs))
	for i := range votePtrs {
		votes[i] = &votePtrs[i]
	}
	return aggregateVotes(votes)
}

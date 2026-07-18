package agents

import (
	"context"
	"fmt"
	"strings"

	"hyperliquid-agent/internal/ai"
)

// DerivativesAgent analyzes derivatives market data: funding rates,
// open interest trends, and liquidation flows. It uses an LLM to
// interpret structured data and returns a vote.
type DerivativesAgent struct {
	provider     ai.Provider
	systemPrompt string
	model        string
}

// NewDerivativesAgent creates a new DerivativesAgent with the given AI provider.
func NewDerivativesAgent(provider ai.Provider) *DerivativesAgent {
	return &DerivativesAgent{
		provider:     provider,
		systemPrompt: DerivativesAgentSystemPrompt,
	}
}

// SetModel overrides the default model for this agent.
func (a *DerivativesAgent) SetModel(model string) {
	a.model = model
}

// SetSystemPrompt overrides the default system prompt.
func (a *DerivativesAgent) SetSystemPrompt(prompt string) {
	if prompt != "" {
		a.systemPrompt = prompt
	}
}

// Name returns the agent identifier.
func (a *DerivativesAgent) Name() string { return "derivatives" }

// Analyze evaluates derivatives data and returns a vote via LLM.
func (a *DerivativesAgent) Analyze(ctx context.Context, input *AgentInput) (*AgentVote, error) {
	prompt := buildDerivativesPrompt(input)

	req := &ai.ChatRequest{
		Model: a.model,
		Messages: []ai.ChatMessage{
			{Role: "system", Content: a.systemPrompt},
			{Role: "user", Content: prompt},
		},
		Temperature: 0.3,
		MaxTokens:   1024,
	}

	resp, err := a.provider.Chat(ctx, req)
	if err != nil {
		return a.abstain(fmt.Sprintf("LLM call failed: %v", err), input.CurrentPrice), nil
	}

	vote, err := parseVote(resp.Choices[0].Message.Content, input.CurrentPrice)
	if err != nil {
		return a.abstain(fmt.Sprintf("parse error: %v", err), input.CurrentPrice), nil
	}

	vote.Agent = a.Name()
	return vote, nil
}

func (a *DerivativesAgent) abstain(reason string, price float64) *AgentVote {
	return &AgentVote{
		Agent:        a.Name(),
		Direction:    "flat",
		Confidence:   0,
		SizeFraction: 0,
		Veto:         false,
		Rationale:    reason,
		EntryPrice:   price,
	}
}

// buildDerivativesPrompt constructs the user message with derivatives data.
func buildDerivativesPrompt(input *AgentInput) string {
	var sb strings.Builder

	sb.WriteString(fmt.Sprintf("=== DERIVATIVES DATA: %s ===\n", input.Symbol))
	sb.WriteString(fmt.Sprintf("Current Price: %.4f | Mark Price: %.4f\n", input.CurrentPrice, input.MarkPrice))
	sb.WriteString(fmt.Sprintf("Funding Rate: %.6f%% (%.8f)\n", input.FundingRate*100, input.FundingRate))
	sb.WriteString(fmt.Sprintf("Open Interest: %.0f\n", input.OpenInterest))
	sb.WriteString(fmt.Sprintf("24h Change: %.2f%% | 24h Volume: %.0f\n", input.Change24h, input.Volume24h))

	// Funding rate analysis hints
	sb.WriteString("\n=== FUNDING RATE ANALYSIS ===\n")
	absFunding := input.FundingRate
	if absFunding < 0 {
		absFunding = -absFunding
	}
	switch {
	case input.FundingRate < -0.0001:
		sb.WriteString(fmt.Sprintf("Funding is NEGATIVE (%.6f%%) — shorts are paying longs. Crowded short side.\n", input.FundingRate*100))
		sb.WriteString("Risk: potential short squeeze if price starts rising.\n")
	case input.FundingRate > 0.0005:
		sb.WriteString(fmt.Sprintf("Funding is VERY POSITIVE (%.6f%%) — longs are paying shorts heavily. Crowded long side.\n", input.FundingRate*100))
		sb.WriteString("Risk: potential long squeeze if price starts falling.\n")
	case input.FundingRate > 0.0001:
		sb.WriteString(fmt.Sprintf("Funding is positive (%.6f%%) — mild long bias in market.\n", input.FundingRate*100))
	default:
		sb.WriteString(fmt.Sprintf("Funding is neutral (%.6f%%). No strong positioning skew.\n", input.FundingRate*100))
	}

	absFundingPct := absFunding * 100
	if absFundingPct > 1.0 {
		sb.WriteString("WARNING: Funding rate is extremely high (>1%). Consider veto if this appears to be a data error.\n")
	}

	// Open Interest analysis
	sb.WriteString("\n=== OPEN INTEREST CONTEXT ===\n")
	sb.WriteString(fmt.Sprintf("OI: %.0f | Combined with %.2f%% 24h price change.\n", input.OpenInterest, input.Change24h))
	if input.Change24h > 2 && input.OpenInterest > 0 {
		sb.WriteString("Price up significantly. If OI is also rising, trend is confirmed. If OI is flat/falling, trend may be weak.\n")
	} else if input.Change24h < -2 {
		sb.WriteString("Price down significantly. If OI is also rising, trend is confirmed. If OI is flat/falling, trend may be weak.\n")
	}

	// Liquidation context (inferred from OI + funding)
	sb.WriteString("\n=== LIQUIDATION RISK ===\n")
	sb.WriteString("High funding rate + high OI = elevated liquidation risk if the crowded side unwinds.\n")

	sb.WriteString(fmt.Sprintf("\n=== ACCOUNT CONTEXT ===\n"))
	sb.WriteString(fmt.Sprintf("Balance: %.2f | Available Margin: %.2f\n", input.Balance, input.AvailableMargin))
	if input.HasPosition {
		sb.WriteString(fmt.Sprintf("Current Position: %s %s | PnL: %.2f\n",
			input.PositionCoin, input.PositionDir, input.PositionPnL))
	}

	sb.WriteString("\nAnalyze the derivatives data and respond with valid JSON only.")

	return sb.String()
}

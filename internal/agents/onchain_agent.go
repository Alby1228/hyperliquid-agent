package agents

import (
	"context"
	"fmt"
	"strings"

	"hyperliquid-agent/internal/ai"
)

// OnchainAgent analyzes on-chain metrics: DeFiLlama TVL trends and
// stablecoin flows. It is lightweight and can use a smaller/cheaper model.
type OnchainAgent struct {
	provider     ai.Provider
	systemPrompt string
	model        string
}

// NewOnchainAgent creates a new OnchainAgent with the given AI provider.
func NewOnchainAgent(provider ai.Provider) *OnchainAgent {
	return &OnchainAgent{
		provider:     provider,
		systemPrompt: OnchainAgentSystemPrompt,
	}
}

// SetModel overrides the default model for this agent.
func (a *OnchainAgent) SetModel(model string) {
	a.model = model
}

// SetSystemPrompt overrides the default system prompt.
func (a *OnchainAgent) SetSystemPrompt(prompt string) {
	if prompt != "" {
		a.systemPrompt = prompt
	}
}

// Name returns the agent identifier.
func (a *OnchainAgent) Name() string { return "onchain" }

// Analyze evaluates on-chain data and returns a vote via LLM.
func (a *OnchainAgent) Analyze(ctx context.Context, input *AgentInput) (*AgentVote, error) {
	prompt := buildOnchainPrompt(input)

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

func (a *OnchainAgent) abstain(reason string, price float64) *AgentVote {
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

// buildOnchainPrompt constructs the user message with on-chain data.
func buildOnchainPrompt(input *AgentInput) string {
	var sb strings.Builder

	sb.WriteString(fmt.Sprintf("=== ON-CHAIN DATA: %s ===\n", input.Symbol))
	sb.WriteString(fmt.Sprintf("Current Price: %.4f | 24h Change: %.2f%%\n", input.CurrentPrice, input.Change24h))
	sb.WriteString(fmt.Sprintf("DeFiLlama TVL: $%.0f\n", input.DefiLlamaTVL))
	sb.WriteString(fmt.Sprintf("TVL 24h Change: %.2f%%\n", input.DefiLlamaTVLChange24h))
	sb.WriteString(fmt.Sprintf("Stablecoin Net Flow (24h): $%.0f\n", input.DefiLlamaStableFlow))

	// TVL trend analysis
	sb.WriteString("\n=== TVL ANALYSIS ===\n")
	switch {
	case input.DefiLlamaTVLChange24h > 10:
		sb.WriteString("TVL is SURGING (>10% in 24h) — strong capital inflow, very bullish.\n")
	case input.DefiLlamaTVLChange24h > 5:
		sb.WriteString("TVL is RISING (>5% in 24h) — healthy capital inflow, bullish.\n")
	case input.DefiLlamaTVLChange24h > 0:
		sb.WriteString("TVL is slightly up — mild capital inflow, neutral-bullish.\n")
	case input.DefiLlamaTVLChange24h > -5:
		sb.WriteString("TVL is slightly down — mild capital outflow, neutral-bearish.\n")
	case input.DefiLlamaTVLChange24h > -10:
		sb.WriteString("TVL is DECLINING (>5% in 24h) — notable capital outflow, bearish.\n")
	default:
		sb.WriteString("TVL is PLUMMETING (>10% in 24h) — significant capital flight, very bearish.\n")
	}

	if input.DefiLlamaTVL <= 0 {
		sb.WriteString("WARNING: TVL data appears to be missing or zero. Consider veto if this seems like a data feed error.\n")
	}

	// Stablecoin flow analysis
	sb.WriteString("\n=== STABLECOIN FLOW ANALYSIS ===\n")
	flowAbs := input.DefiLlamaStableFlow
	if flowAbs < 0 {
		flowAbs = -flowAbs
	}
	switch {
	case input.DefiLlamaStableFlow > 100_000_000:
		sb.WriteString(fmt.Sprintf("Major stablecoin INFLOW: $%.0f — large buying power entering, bullish.\n", input.DefiLlamaStableFlow))
	case input.DefiLlamaStableFlow > 10_000_000:
		sb.WriteString(fmt.Sprintf("Stablecoin inflow: $%.0f — buying power increasing, mildly bullish.\n", input.DefiLlamaStableFlow))
	case input.DefiLlamaStableFlow > -10_000_000:
		sb.WriteString(fmt.Sprintf("Stablecoin flow near neutral: $%.0f — no significant signal.\n", input.DefiLlamaStableFlow))
	case input.DefiLlamaStableFlow > -100_000_000:
		sb.WriteString(fmt.Sprintf("Stablecoin outflow: $%.0f — capital rotating out, mildly bearish.\n", input.DefiLlamaStableFlow))
	default:
		sb.WriteString(fmt.Sprintf("Major stablecoin OUTFLOW: $%.0f — capital fleeing, bearish.\n", input.DefiLlamaStableFlow))
	}

	// Combined signal
	sb.WriteString("\n=== COMBINED ON-CHAIN SIGNAL ===\n")
	tvlUp := input.DefiLlamaTVLChange24h > 3
	stableIn := input.DefiLlamaStableFlow > 10_000_000
	tvlDown := input.DefiLlamaTVLChange24h < -3
	stableOut := input.DefiLlamaStableFlow < -10_000_000

	switch {
	case tvlUp && stableIn:
		sb.WriteString("Both TVL and stablecoins signal bullish — strong buy signal.\n")
	case tvlDown && stableOut:
		sb.WriteString("Both TVL and stablecoins signal bearish — strong sell/avoid signal.\n")
	case tvlUp && stableOut:
		sb.WriteString("Divergent signal: TVL up but stablecoins leaving — uncertain, lean flat.\n")
	case tvlDown && stableIn:
		sb.WriteString("Divergent signal: TVL down but stablecoins entering — uncertain, lean flat.\n")
	default:
		sb.WriteString("No strong on-chain signal — neutral.\n")
	}

	sb.WriteString(fmt.Sprintf("\n=== ACCOUNT CONTEXT ===\n"))
	sb.WriteString(fmt.Sprintf("Balance: %.2f | Available Margin: %.2f\n", input.Balance, input.AvailableMargin))
	sb.WriteString(fmt.Sprintf("Hours Since Listed: %.1f\n", input.HoursSinceListed))
	if input.HasPosition {
		sb.WriteString(fmt.Sprintf("Current Position: %s %s | PnL: %.2f\n",
			input.PositionCoin, input.PositionDir, input.PositionPnL))
	}

	sb.WriteString("\nAnalyze the on-chain metrics and respond with valid JSON only.")

	return sb.String()
}

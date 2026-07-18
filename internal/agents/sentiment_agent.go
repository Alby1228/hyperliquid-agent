package agents

import (
	"context"
	"fmt"
	"strings"

	"hyperliquid-agent/internal/ai"
)

// SentimentAgent analyzes market sentiment using the Fear & Greed Index
// and CryptoPanic news headlines. It is lightweight and can use a
// smaller/cheaper model.
type SentimentAgent struct {
	provider     ai.Provider
	systemPrompt string
	model        string
}

// NewSentimentAgent creates a new SentimentAgent with the given AI provider.
func NewSentimentAgent(provider ai.Provider) *SentimentAgent {
	return &SentimentAgent{
		provider:     provider,
		systemPrompt: SentimentAgentSystemPrompt,
	}
}

// SetModel overrides the default model for this agent.
func (a *SentimentAgent) SetModel(model string) {
	a.model = model
}

// SetSystemPrompt overrides the default system prompt.
func (a *SentimentAgent) SetSystemPrompt(prompt string) {
	if prompt != "" {
		a.systemPrompt = prompt
	}
}

// Name returns the agent identifier.
func (a *SentimentAgent) Name() string { return "sentiment" }

// Analyze evaluates sentiment data and returns a vote via LLM.
func (a *SentimentAgent) Analyze(ctx context.Context, input *AgentInput) (*AgentVote, error) {
	prompt := buildSentimentPrompt(input)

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

func (a *SentimentAgent) abstain(reason string, price float64) *AgentVote {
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

// buildSentimentPrompt constructs the user message with sentiment data.
func buildSentimentPrompt(input *AgentInput) string {
	var sb strings.Builder

	sb.WriteString(fmt.Sprintf("=== SENTIMENT DATA: %s ===\n", input.Symbol))
	sb.WriteString(fmt.Sprintf("Current Price: %.4f | 24h Change: %.2f%%\n", input.CurrentPrice, input.Change24h))
	sb.WriteString(fmt.Sprintf("Fear & Greed Index: %d (%s)\n", input.FearGreedIndex, input.FearGreedLabel))

	// Contextualize the index
	switch {
	case input.FearGreedIndex <= 25:
		sb.WriteString("SENTIMENT: EXTREME FEAR — historically a contrarian buying opportunity.\n")
	case input.FearGreedIndex <= 45:
		sb.WriteString("SENTIMENT: FEAR — cautious, leans bullish for entries.\n")
	case input.FearGreedIndex <= 55:
		sb.WriteString("SENTIMENT: NEUTRAL — no strong directional bias from sentiment.\n")
	case input.FearGreedIndex <= 75:
		sb.WriteString("SENTIMENT: GREED — cautious, potential topping pattern.\n")
	default:
		sb.WriteString("SENTIMENT: EXTREME GREED — historically a contrarian selling opportunity.\n")
	}

	// News headlines
	sb.WriteString(fmt.Sprintf("\n=== NEWS HEADLINES (%d articles) ===\n", len(input.CryptoPanicNews)))
	if len(input.CryptoPanicNews) == 0 {
		sb.WriteString("No news headlines available.\n")
	} else {
		maxNews := 15
		if len(input.CryptoPanicNews) < maxNews {
			maxNews = len(input.CryptoPanicNews)
		}
		for i := 0; i < maxNews; i++ {
			n := input.CryptoPanicNews[i]
			sb.WriteString(fmt.Sprintf("[%d] %s (Source: %s)\n", i+1, n.Title, n.Source))
		}
		if len(input.CryptoPanicNews) > maxNews {
			sb.WriteString(fmt.Sprintf("... and %d more headlines.\n", len(input.CryptoPanicNews)-maxNews))
		}
	}

	sb.WriteString(fmt.Sprintf("\n=== ACCOUNT CONTEXT ===\n"))
	sb.WriteString(fmt.Sprintf("Balance: %.2f | Available Margin: %.2f\n", input.Balance, input.AvailableMargin))
	sb.WriteString(fmt.Sprintf("Hours Since Listed: %.1f\n", input.HoursSinceListed))
	if input.HasPosition {
		sb.WriteString(fmt.Sprintf("Current Position: %s %s | PnL: %.2f\n",
			input.PositionCoin, input.PositionDir, input.PositionPnL))
	}

	sb.WriteString("\nSynthesize the sentiment signals (Fear & Greed + news) into a directional opinion. Respond with valid JSON only.")

	return sb.String()
}

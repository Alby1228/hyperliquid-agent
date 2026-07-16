package ai

import (
	"fmt"
	"strings"

	"hyperliquid-agent/internal/config"
)

// PromptBuilder constructs structured prompts for the AI model from scanner results,
// account state, and risk constraints.
type PromptBuilder struct {
	systemPrompt string
}

// DefaultSystemPrompt is the built-in trading strategy prompt used when
// the user has not provided a custom one.
const DefaultSystemPrompt = `You are a professional cryptocurrency perpetual futures trader operating on Hyperliquid.
Your task is to analyze market data and make trading decisions.

Rules:
1. Only output valid JSON matching the required format.
2. Never exceed risk limits.
3. Prioritize capital preservation over aggressive returns.
4. Consider market context: funding rates, volume surges, volatility, and recent price action.
5. Only open positions with clear rationale — prefer "hold" over uncertain trades.
6. For any trade, include a stop-loss and take-profit.
7. Your confidence score (0-100) should reflect how sure you are about the trade direction.
8. Be concise in your reasoning.

Available actions:
- "open_long": Open a new long position
- "open_short": Open a new short position
- "close": Close an existing position
- "hold": No action

Output format: a JSON array of decision objects.`

// NewPromptBuilder creates a new PromptBuilder.
func NewPromptBuilder(systemPrompt string) *PromptBuilder {
	if systemPrompt == "" {
		systemPrompt = DefaultSystemPrompt
	}
	return &PromptBuilder{
		systemPrompt: systemPrompt,
	}
}

// UpdateSystemPrompt updates the system prompt at runtime.
func (b *PromptBuilder) UpdateSystemPrompt(prompt string) {
	if prompt != "" {
		b.systemPrompt = prompt
	}
}

// Build constructs a ChatRequest with structured market data and constraints.
func (b *PromptBuilder) Build(
	candidates []config.ScannedCoin,
	account *AccountState,
	riskCfg *config.RiskConfig,
) *ChatRequest {
	var sb strings.Builder

	// --- ACCOUNT STATUS ---
	sb.WriteString("=== ACCOUNT STATUS ===\n")
	sb.WriteString(fmt.Sprintf("Balance: %s USD\n", formatFloat(account.Balance)))
	sb.WriteString(fmt.Sprintf("Available Margin: %s USD\n", formatFloat(account.AvailableMargin)))
	sb.WriteString(fmt.Sprintf("Today PnL: %s USD\n", formatFloat(account.TodayPnl)))
	sb.WriteString(fmt.Sprintf("Today Start Balance: %s USD\n", formatFloat(account.TodayStartBalance)))
	sb.WriteString(fmt.Sprintf("Drawdown Remaining: %s USD\n",
		formatFloat(riskCfg.DailyDrawdownLimitPct)))

	if len(account.Positions) > 0 {
		sb.WriteString("\n=== CURRENT POSITIONS ===\n")
		for _, pos := range account.Positions {
			sb.WriteString(fmt.Sprintf(
				"- %s %s | Size: %s | Entry: %s | Current: %s | Leverage: %dx | PnL: %s (%.2f%%) | SL: %s | TP: %s\n",
				pos.Coin, pos.Direction,
				formatFloat(pos.Size),
				formatFloat(pos.EntryPrice),
				formatFloat(pos.CurrentPrice),
				pos.Leverage,
				formatFloat(pos.PnL),
				pos.PnLPct,
				formatFloat(pos.StopLoss),
				formatFloat(pos.TakeProfit),
			))
		}
	} else {
		sb.WriteString("No open positions.\n")
	}

	// --- CANDIDATE COINS ---
	sb.WriteString("\n=== CANDIDATE COINS ===\n")
	for i, c := range candidates {
		sb.WriteString(fmt.Sprintf("\n[%d] %s (Score: %.2f)\n", i+1, c.Coin, c.Score))
		sb.WriteString(fmt.Sprintf("    Price: %s | 24h Change: %.2f%% | Volume 24h: %s\n",
			formatFloat(c.Price), c.Change24h, formatFloat(c.Volume24h)))
		sb.WriteString(fmt.Sprintf("    Open Interest: %s | Funding Rate: %.6f%% | Hours Listed: %.1f\n",
			formatFloat(c.OpenInterest), c.FundingRate*100, c.HoursSinceListed))

		if len(c.FactorScores) > 0 {
			sb.WriteString("    Factor Scores: ")
			first := true
			for name, score := range c.FactorScores {
				if !first {
					sb.WriteString(", ")
				}
				sb.WriteString(fmt.Sprintf("%s=%.1f", name, score))
				first = false
			}
			sb.WriteString("\n")
		}
	}

	// --- RISK CONSTRAINTS ---
	sb.WriteString("\n=== RISK CONSTRAINTS ===\n")
	sb.WriteString(fmt.Sprintf("Max Position Size: %d%% of balance\n", int(riskCfg.MaxPositionPct*100)))
	sb.WriteString(fmt.Sprintf("Max Leverage: %dx\n", riskCfg.MaxLeverage))
	sb.WriteString(fmt.Sprintf("Default Leverage: %dx\n", riskCfg.DefaultLeverage))
	sb.WriteString(fmt.Sprintf("Max Concurrent Positions: %d\n", riskCfg.MaxConcurrentPositions))
	sb.WriteString(fmt.Sprintf("Daily Drawdown Limit: %.1f%%\n", riskCfg.DailyDrawdownLimitPct))
	sb.WriteString(fmt.Sprintf("Stop Loss: %.1f%% | Take Profit: %.1f%%\n",
		riskCfg.StopLossPct, riskCfg.TakeProfitPct))
	sb.WriteString(fmt.Sprintf("Max Daily Trades: %d\n", riskCfg.MaxDailyTrades))
	sb.WriteString(fmt.Sprintf("Cooldown After Loss: %d minutes\n", riskCfg.CooldownMinutes))

	// --- OUTPUT FORMAT ---
	sb.WriteString("\n=== OUTPUT FORMAT ===\n")
	sb.WriteString(`Respond with a JSON array of decision objects. Each object must have these fields:
{
  "action": "open_long" | "open_short" | "close" | "hold",
  "coin": "COIN_NAME",
  "size": 0.0,          // position size in USD
  "leverage": 0,        // integer leverage, 0 for default
  "entry_price": 0.0,   // 0 for market order
  "stop_loss": 0.0,     // 0 for auto-calculation
  "take_profit": 0.0,   // 0 for auto-calculation
  "confidence": 0,       // 0-100
  "reasoning": "brief explanation of your decision"
}

Only include non-"hold" decisions in the array. Respond ONLY with the JSON array, no other text.
`)

	userMsg := ChatMessage{
		Role:    "user",
		Content: sb.String(),
	}

	systemMsg := ChatMessage{
		Role:    "system",
		Content: b.systemPrompt,
	}

	return &ChatRequest{
		Messages:    []ChatMessage{systemMsg, userMsg},
		Temperature: 0.3, // Low temperature for consistent trading decisions.
		MaxTokens:   4096,
	}
}

// formatFloat formats a float64 to a clean string with up to 6 decimal places,
// trimming trailing zeros.
func formatFloat(n float64) string {
	s := fmt.Sprintf("%.6f", n)
	// Trim trailing zeros.
	s = strings.TrimRight(s, "0")
	// Trim trailing dot.
	s = strings.TrimRight(s, ".")
	if s == "" || s == "-" {
		return "0"
	}
	return s
}

// AccountState is a subset of core.AccountState used for prompt building.
// This avoids an import cycle between ai and core packages.
type AccountState struct {
	Balance           float64
	AvailableMargin   float64
	TotalPnl          float64
	TodayPnl          float64
	TodayStartBalance float64
	Positions         []AccountPosition
}

// AccountPosition is a subset of config.Position for prompt building.
type AccountPosition struct {
	Coin         string
	Direction    string
	Size         float64
	EntryPrice   float64
	CurrentPrice float64
	Leverage     int
	PnL          float64
	PnLPct       float64
	StopLoss     float64
	TakeProfit   float64
}

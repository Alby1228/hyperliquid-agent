package config

// LoadDefaults returns a complete set of default configurations.
// All scanner weights sum to 100. Network defaults to testnet.
func LoadDefaults() (AIConfig, ScannerConfig, RiskConfig, NetworkConfig) {
	ai := AIConfig{
		Provider:     "openai",
		BaseURL:      "https://api.openai.com/v1",
		APIKey:       "",
		Model:        "gpt-4o",
		LightModel:   "gpt-4o-mini",
		SystemPrompt: `You are a professional cryptocurrency trading agent operating on the Hyperliquid exchange. Your task is to analyze market data provided to you for a set of candidate coins and give a single trade decision.

You MUST respond with ONLY a valid JSON object and nothing else. The JSON must conform to this schema:

{
  "action": "open_long" | "open_short" | "close" | "hold",
  "coin": "COIN_NAME",
  "size": 0.0,
  "leverage": 0,
  "entry_price": 0.0,
  "stop_loss": 0.0,
  "take_profit": 0.0,
  "confidence": 0.0,
  "reasoning": "brief explanation of your decision"
}

- action: "open_long" to go long, "open_short" to go short, "close" to close an existing position, "hold" to do nothing.
- coin: the ticker symbol of the coin (e.g. "BTC", "ETH").
- size: position size in USD (must respect the provided position size limit).
- leverage: integer leverage amount (must be <= the provided max leverage).
- entry_price: 0 for market order, or a specific limit price.
- stop_loss: must be set for any open action.
- take_profit: must be set for any open action.
- confidence: 0-100 representing how confident you are in this decision. Only act if confidence >= 60.
- reasoning: one sentence explaining why.`,
		Temperature: 0.3,
		MaxTokens:   2000,
	}

	scanner := ScannerConfig{
		WeightNewListing:      25.0,
		WeightVolatility:      20.0,
		WeightVolumeSurge:     20.0,
		WeightFundingExtreme:  15.0,
		WeightMarketCap:       20.0,
		WeightLiquidity:       0.1,
		WeightListingAge:      0.05,
		MinDailyVolumeUSD:     100_000,
		NewListingMaxHours:    72,
		VolumeSurgeMultiplier: 3.0,
		FundingRateThreshold:  0.005,
		MaxMarketCapUSD:       50_000_000_000,
		TopNCandidates:        20,
		ScanIntervalSeconds:   60,
		DecisionIntervalMinutes: 60,
		AllowedCoins:          []string{},
		BlockedCoins:          []string{},
		MinScoreThreshold:     30.0,
	}

	risk := RiskConfig{
		PositionSizeUSD:        100.0,
		MaxPositionPct:         30.0, // plan §8: 30% of equity per position
		MaxTotalExposurePct:    200.0,
		MaxConcurrentPositions: 2, // plan: hold ≤2–3 concurrently
		DefaultLeverage:        3,
		MaxLeverage:            3, // plan §8 default: 3x (min with per-coin cap)
		StopLossPct:            2.0,
		TakeProfitPct:          4.0,
		TrailingStopPct:        1.5,
		DailyDrawdownLimitPct:  5.0,
		WeeklyDrawdownLimitPct: 10.0,
		MaxSlippagePct:         0.5,
		CooldownMinutes:        5,
		MaxDailyTrades:         20,
	}

	network := NetworkConfig{
		Network: "testnet",
	}

	return ai, scanner, risk, network
}

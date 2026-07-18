package config

// AIConfig holds configuration for the AI/LLM provider.
type AIConfig struct {
	Provider     string  `json:"provider"`      // "openai" | "deepseek" | "anthropic" | "custom"
	BaseURL      string  `json:"base_url"`
	APIKey       string  `json:"api_key"`       // AES encrypted at rest
	Model        string  `json:"model"`         // default model; chief/tech/derivatives use this
	LightModel   string  `json:"light_model"`   // optional lighter/cheaper model for sentiment + onchain
	SystemPrompt string  `json:"system_prompt"`
	Temperature  float64 `json:"temperature"`
	MaxTokens    int     `json:"max_tokens"`
}

// ScannerConfig holds configuration for the market scanner module.
type ScannerConfig struct {
	WeightNewListing      float64  `json:"weight_new_listing"`
	WeightVolatility      float64  `json:"weight_volatility"`
	WeightVolumeSurge     float64  `json:"weight_volume_surge"`
	WeightFundingExtreme  float64  `json:"weight_funding_extreme"`
	WeightMarketCap       float64  `json:"weight_market_cap"`
	WeightLiquidity       float64  `json:"weight_liquidity"`
	WeightListingAge      float64  `json:"weight_listing_age"`
	MinDailyVolumeUSD     float64  `json:"min_daily_volume_usd"`
	NewListingMaxHours    int      `json:"new_listing_max_hours"`
	VolumeSurgeMultiplier float64  `json:"volume_surge_multiplier"`
	FundingRateThreshold  float64  `json:"funding_rate_threshold"`
	MaxMarketCapUSD       float64  `json:"max_market_cap_usd"`
	TopNCandidates        int      `json:"top_n_candidates"`
	ScanIntervalSeconds   int      `json:"scan_interval_seconds"`
	// DecisionIntervalMinutes throttles the multi-agent LLM decision pipeline
	// (plan: 15m–1h). The scan tick itself stays fast for SL/TP and status.
	DecisionIntervalMinutes int    `json:"decision_interval_minutes"`
	AllowedCoins          []string `json:"allowed_coins"`
	BlockedCoins          []string `json:"blocked_coins"`
	MinScoreThreshold     float64  `json:"min_score_threshold"`
}

// RiskConfig holds risk management parameters.
type RiskConfig struct {
	PositionSizeUSD         float64 `json:"position_size_usd"`
	MaxPositionPct          float64 `json:"max_position_pct"`
	MaxTotalExposurePct     float64 `json:"max_total_exposure_pct"`
	MaxConcurrentPositions  int     `json:"max_concurrent_positions"`
	DefaultLeverage         int     `json:"default_leverage"`
	MaxLeverage             int     `json:"max_leverage"`
	StopLossPct             float64 `json:"stop_loss_pct"`
	TakeProfitPct           float64 `json:"take_profit_pct"`
	TrailingStopPct         float64 `json:"trailing_stop_pct"`
	DailyDrawdownLimitPct   float64 `json:"daily_drawdown_limit_pct"`
	WeeklyDrawdownLimitPct  float64 `json:"weekly_drawdown_limit_pct"`
	MaxSlippagePct          float64 `json:"max_slippage_pct"`
	CooldownMinutes         int     `json:"cooldown_minutes"`
	MaxDailyTrades          int     `json:"max_daily_trades"`
}

// NetworkConfig holds network selection.
type NetworkConfig struct {
	Network string `json:"network"` // "testnet" | "mainnet"
}

// EngineState represents the current state of the trading engine.
type EngineState string

const (
	EngineStateStopped EngineState = "stopped"
	EngineStateRunning EngineState = "running"
	EngineStatePaused  EngineState = "paused"
	EngineStateError   EngineState = "error"
)

// AgentStatus is pushed to the frontend regularly.
type AgentStatus struct {
	Running          bool          `json:"running"`
	State            EngineState   `json:"state"`
	Address          string        `json:"address"`
	Balance          float64       `json:"balance"`
	AvailableMargin  float64       `json:"available_margin"`
	TotalPnL         float64       `json:"total_pnl"`
	TodayPnL         float64       `json:"today_pnl"`
	TodayDrawdown    float64       `json:"today_drawdown"`
	DrawdownLimit    float64       `json:"drawdown_limit"`
	IsCircuitBreaker bool          `json:"is_circuit_breaker"`
	OpenPositions    []Position    `json:"open_positions"`
	ScannerResults   []ScannedCoin `json:"scanner_results"`
	LastTickTime     string        `json:"last_tick_time"`
	TodayTradeCount  int           `json:"today_trade_count"`
	Uptime           string        `json:"uptime"`
	TotalTicks       int64         `json:"total_ticks"`
	SuccessfulTicks  int64         `json:"successful_ticks"`
	FailedTicks      int64         `json:"failed_ticks"`
	ManualMode       bool          `json:"manual_mode"`
}

// Position represents an open position.
type Position struct {
	Coin         string  `json:"coin"`
	Direction    string  `json:"direction"` // "long" | "short"
	Size         float64 `json:"size"`
	EntryPrice   float64 `json:"entry_price"`
	CurrentPrice float64 `json:"current_price"`
	Leverage     int     `json:"leverage"`
	PnL          float64 `json:"pnl"`
	PnLPct       float64 `json:"pnl_pct"`
	StopLoss     float64 `json:"stop_loss"`
	TakeProfit   float64 `json:"take_profit"`
}

// ScannedCoin represents a coin found by the scanner with its score breakdown.
type ScannedCoin struct {
	Coin             string             `json:"coin"`
	Score            float64            `json:"score"`
	FactorScores     map[string]float64 `json:"factor_scores"`
	Price            float64            `json:"price"`
	Change24h        float64            `json:"change_24h"`
	Volume24h        float64            `json:"volume_24h"`
	OpenInterest     float64            `json:"open_interest"`
	FundingRate      float64            `json:"funding_rate"`
	MarketCap        float64            `json:"market_cap"`
	HoursSinceListed float64            `json:"hours_since_listed"`
	AIReasoning      string             `json:"ai_reasoning,omitempty"`
}

// TradeDecision is what the AI returns, parsed from JSON.
type TradeDecision struct {
	Action     string  `json:"action"`      // "open_long" | "open_short" | "close" | "hold"
	Coin       string  `json:"coin"`
	Size       float64 `json:"size"`
	Leverage   int     `json:"leverage"`
	EntryPrice float64 `json:"entry_price"` // 0 = market
	StopLoss   float64 `json:"stop_loss"`
	TakeProfit float64 `json:"take_profit"`
	Confidence float64 `json:"confidence"` // 0-100
	Reasoning  string  `json:"reasoning"`
}

// Trade represents a trade recorded in the database.
type Trade struct {
	ID        int64   `json:"id"`
	Coin      string  `json:"coin"`
	Direction string  `json:"direction"`
	Size      float64 `json:"size"`
	Price     float64 `json:"price"`
	Leverage  int     `json:"leverage"`
	PnL       float64 `json:"pnl"`
	Status    string  `json:"status"` // "open" | "closed"
	AIReason  string  `json:"ai_reason"`
	OpenedAt  string  `json:"opened_at"`
	ClosedAt  string  `json:"closed_at,omitempty"`
}

// Order represents an order placed on the exchange.
type Order struct {
	ID        int64   `json:"id"`
	Coin      string  `json:"coin"`
	Direction string  `json:"direction"`
	Type      string  `json:"type"` // "limit" | "market" | "stop_loss" | "take_profit"
	Size      float64 `json:"size"`
	Price     float64 `json:"price"`
	Status    string  `json:"status"` // "open" | "filled" | "cancelled"
	CreatedAt string  `json:"created_at"`
}

// LogEntry represents a single log line from the agent.
type LogEntry struct {
	Timestamp string `json:"timestamp"`
	Level     string `json:"level"` // "INFO" | "WARN" | "ERROR"
	Message   string `json:"message"`
	Data      string `json:"data,omitempty"`
}

// Candle represents an OHLCV candle.
type Candle struct {
	Time   int64   `json:"time"`
	Open   float64 `json:"open"`
	High   float64 `json:"high"`
	Low    float64 `json:"low"`
	Close  float64 `json:"close"`
	Volume float64 `json:"volume"`
}

// MarketSnapshot holds the latest data for all coins.
type MarketSnapshot struct {
	Coins map[string]CoinData `json:"coins"`
}

// CoinData holds key market data for a single coin.
type CoinData struct {
	Name            string  `json:"name"`
	MidPrice        float64 `json:"mid_price"`
	MarkPrice       float64 `json:"mark_price"`
	OraclePrice     float64 `json:"oracle_price"`
	Change24h       float64 `json:"change_24h"`
	High24h         float64 `json:"high_24h"`
	Low24h          float64 `json:"low_24h"`
	Volume24h       float64 `json:"volume_24h"`
	OpenInterest    float64 `json:"open_interest"`
	FundingRate     float64 `json:"funding_rate"`
	SzDecimals      int     `json:"sz_decimals"`
	MaxLeverage     int     `json:"max_leverage"`
	IsDelisted      bool    `json:"is_delisted"`
	LastListingTime int64   `json:"last_listing_time"`
}

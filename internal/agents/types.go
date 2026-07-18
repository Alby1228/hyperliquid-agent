package agents

// AgentVote is the unified output from each voting agent.
type AgentVote struct {
	Agent        string  `json:"agent"`
	Direction    string  `json:"direction"`     // "long" | "short" | "flat"
	Confidence   float64 `json:"confidence"`    // 0–1
	SizeFraction float64 `json:"size_fraction"` // 0–1
	Veto         bool    `json:"veto"`
	VetoReason   string  `json:"veto_reason"`
	Rationale    string  `json:"rationale"`
	EntryPrice   float64 `json:"entry_price"`
}

// ChiefDecision is the output from the chief decision agent.
type ChiefDecision struct {
	Action       string  `json:"action"`        // "open_long" | "open_short" | "close" | "hold"
	Symbol       string  `json:"symbol"`
	SizeFraction float64 `json:"size_fraction"`
	EntryPrice   float64 `json:"entry_price"` // 0 = market
	StopLoss     float64 `json:"stop_loss"`
	TakeProfit   float64 `json:"take_profit"`
	Rationale    string  `json:"rationale"`
	Confidence   float64 `json:"confidence"` // 0–1
}

// AgentWeights maps agent name to its current weight (sums to 1).
type AgentWeights map[string]float64

// VoteResult holds the aggregated voting outcome.
type VoteResult struct {
	Votes              []AgentVote  `json:"votes"`
	Vetoed             bool         `json:"vetoed"`
	VetoBy             []string     `json:"veto_by"`
	VetoReasons        []string     `json:"veto_reasons"`
	ConsensusMet       bool         `json:"consensus_met"`
	ConsensusDirection string       `json:"consensus_direction"`
	WeightedScore      float64      `json:"weighted_score"`
	Weights            AgentWeights `json:"weights"`
	AbstentionCount    int          `json:"abstention_count"` // agents that timed out or errored
}

// AgentInput is the data package passed to each agent's Analyze method.
// Contains everything the agent needs to form an opinion.
type AgentInput struct {
	Symbol       string
	CurrentPrice float64

	// Market data
	Change24h    float64
	Volume24h    float64
	OpenInterest float64
	FundingRate  float64
	High24h      float64
	Low24h       float64
	MarkPrice    float64

	// Derived indicators (pre-calculated by code, not LLM)
	CandleData   []CandleData // recent OHLCV for indicator calculation
	OrderBookBid float64      // best bid
	OrderBookAsk float64      // best ask
	BidDepth     float64      // +/-1% bid depth
	AskDepth     float64      // +/-1% ask depth

	// Account context
	Balance         float64
	AvailableMargin float64
	TodayPnL        float64
	WeeklyPnL       float64
	HasPosition     bool
	PositionCoin    string
	PositionDir     string // "long" | "short"
	PositionSize    float64
	PositionPnL     float64
	TotalPositions  int

	// External data
	FearGreedIndex       int
	FearGreedLabel       string
	CryptoPanicNews      []NewsHeadline
	DefiLlamaTVL         float64
	DefiLlamaStableFlow  float64 // net stablecoin inflow/outflow (24h)
	DefiLlamaTVLChange24h float64

	// Risk constraints (read-only reference)
	MaxLeverage      int
	MaxPositionPct   float64
	MaxConcurrentPos int
	DailyDrawdownPct float64

	// Time info
	HoursSinceListed float64
}

// CandleData is a single OHLCV candle for indicator calculation.
type CandleData struct {
	Time   int64
	Open   float64
	High   float64
	Low    float64
	Close  float64
	Volume float64
}

// NewsHeadline from CryptoPanic or similar sources.
type NewsHeadline struct {
	Title       string
	Source      string
	PublishedAt int64
}

// IndicatorResult holds pre-calculated technical indicators.
type IndicatorResult struct {
	RSI           float64 `json:"rsi"`
	MACDLine      float64 `json:"macd_line"`
	MACDSignal    float64 `json:"macd_signal"`
	MACDHistogram float64 `json:"macd_histogram"`
	BBUpper       float64 `json:"bb_upper"`
	BBMiddle      float64 `json:"bb_middle"`
	BBLower       float64 `json:"bb_lower"`
	BBWidth       float64 `json:"bb_width"`
	BBPosition    float64 `json:"bb_position"`   // 0-1 where price sits in the band
	EMA20         float64 `json:"ema_20"`
	EMA50         float64 `json:"ema_50"`
	VolumeSMA     float64 `json:"volume_sma"`    // average volume over period
	VolumeRatio   float64 `json:"volume_ratio"`  // current vol / average vol
	ATR14         float64 `json:"atr_14"`
}

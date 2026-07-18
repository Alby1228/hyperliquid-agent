package agents

import (
	"context"
	"fmt"
	"math"
	"strings"

	"hyperliquid-agent/internal/ai"
)

// TechAgent performs technical analysis using pre-calculated indicators
// interpreted by an LLM. Indicators (RSI, MACD, Bollinger Bands, EMA,
// ATR, volume profile) are calculated in code; the LLM only interprets.
type TechAgent struct {
	provider     ai.Provider
	systemPrompt string
	model        string
}

// NewTechAgent creates a new TechAgent with the given AI provider.
func NewTechAgent(provider ai.Provider) *TechAgent {
	return &TechAgent{
		provider:     provider,
		systemPrompt: TechAgentSystemPrompt,
	}
}

// SetModel overrides the default model for this agent.
func (a *TechAgent) SetModel(model string) {
	a.model = model
}

// SetSystemPrompt overrides the default system prompt.
func (a *TechAgent) SetSystemPrompt(prompt string) {
	if prompt != "" {
		a.systemPrompt = prompt
	}
}

// Name returns the agent identifier.
func (a *TechAgent) Name() string { return "tech" }

// Analyze calculates technical indicators from candle data, builds a prompt,
// calls the LLM, and parses the JSON response into an AgentVote.
func (a *TechAgent) Analyze(ctx context.Context, input *AgentInput) (*AgentVote, error) {
	indicators := calculateIndicators(input.CandleData)

	prompt := buildTechPrompt(input, indicators)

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

// abstain returns a flat/abstain vote (not a veto) for error cases.
func (a *TechAgent) abstain(reason string, price float64) *AgentVote {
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

// buildTechPrompt constructs the user message with indicator data.
func buildTechPrompt(input *AgentInput, ind *IndicatorResult) string {
	var sb strings.Builder

	sb.WriteString(fmt.Sprintf("=== MARKET DATA: %s ===\n", input.Symbol))
	sb.WriteString(fmt.Sprintf("Current Price: %.4f | Mark Price: %.4f\n", input.CurrentPrice, input.MarkPrice))
	sb.WriteString(fmt.Sprintf("24h Change: %.2f%% | 24h Volume: %.0f\n", input.Change24h, input.Volume24h))
	if input.High24h > 0 {
		sb.WriteString(fmt.Sprintf("24h High: %.4f | 24h Low: %.4f\n", input.High24h, input.Low24h))
	}

	sb.WriteString(fmt.Sprintf("\n=== TECHNICAL INDICATORS ===\n"))
	sb.WriteString(fmt.Sprintf("RSI(14): %.2f\n", ind.RSI))
	sb.WriteString(fmt.Sprintf("MACD Line: %.6f | Signal: %.6f | Histogram: %.6f\n", ind.MACDLine, ind.MACDSignal, ind.MACDHistogram))
	sb.WriteString(fmt.Sprintf("Bollinger Bands: Upper=%.4f Middle=%.4f Lower=%.4f (Width: %.2f%%)\n",
		ind.BBUpper, ind.BBMiddle, ind.BBLower, ind.BBWidth))
	sb.WriteString(fmt.Sprintf("BB Position: %.2f (0=lower band, 1=upper band)\n", ind.BBPosition))
	sb.WriteString(fmt.Sprintf("EMA20: %.4f | EMA50: %.4f\n", ind.EMA20, ind.EMA50))
	sb.WriteString(fmt.Sprintf("ATR(14): %.4f\n", ind.ATR14))
	sb.WriteString(fmt.Sprintf("Volume SMA: %.0f | Current/ Avg Ratio: %.2fx\n", ind.VolumeSMA, ind.VolumeRatio))

	// EMA crossover signal
	if ind.EMA20 > 0 && ind.EMA50 > 0 {
		if ind.EMA20 > ind.EMA50 {
			sb.WriteString("EMA Signal: BULLISH (EMA20 > EMA50)\n")
		} else {
			sb.WriteString("EMA Signal: BEARISH (EMA20 < EMA50)\n")
		}
	}

	// RSI zone
	switch {
	case ind.RSI >= 70:
		sb.WriteString("RSI Zone: OVERBOUGHT\n")
	case ind.RSI <= 30:
		sb.WriteString("RSI Zone: OVERSOLD\n")
	default:
		sb.WriteString("RSI Zone: NEUTRAL\n")
	}

	sb.WriteString(fmt.Sprintf("\n=== ORDER BOOK ===\n"))
	sb.WriteString(fmt.Sprintf("Best Bid: %.4f | Best Ask: %.4f | Spread: %.4f\n",
		input.OrderBookBid, input.OrderBookAsk, input.OrderBookAsk-input.OrderBookBid))
	sb.WriteString(fmt.Sprintf("Bid Depth (+/-1%%): %.4f | Ask Depth: %.4f\n", input.BidDepth, input.AskDepth))
	if input.BidDepth > 0 && input.AskDepth > 0 {
		ratio := input.BidDepth / input.AskDepth
		if ratio > 1.2 {
			sb.WriteString("Order Book: BULLISH (buy pressure)\n")
		} else if ratio < 0.8 {
			sb.WriteString("Order Book: BEARISH (sell pressure)\n")
		} else {
			sb.WriteString("Order Book: BALANCED\n")
		}
	}

	sb.WriteString(fmt.Sprintf("\n=== ACCOUNT CONTEXT ===\n"))
	sb.WriteString(fmt.Sprintf("Balance: %.2f | Available Margin: %.2f\n", input.Balance, input.AvailableMargin))
	sb.WriteString(fmt.Sprintf("Today PnL: %.2f | Has Position: %v\n", input.TodayPnL, input.HasPosition))
	if input.HasPosition {
		sb.WriteString(fmt.Sprintf("Position: %s %s | Size: %.4f | PnL: %.2f\n",
			input.PositionCoin, input.PositionDir, input.PositionSize, input.PositionPnL))
	}

	sb.WriteString("\nAnalyze the technical setup and respond with valid JSON only.")

	return sb.String()
}

// calculateIndicators computes all technical indicators from OHLCV candle data.
// Requires at least 50 candles for reliable EMA50.
func calculateIndicators(candles []CandleData) *IndicatorResult {
	if len(candles) == 0 {
		return &IndicatorResult{}
	}

	closes := make([]float64, len(candles))
	highs := make([]float64, len(candles))
	lows := make([]float64, len(candles))
	volumes := make([]float64, len(candles))

	for i, c := range candles {
		closes[i] = c.Close
		highs[i] = c.High
		lows[i] = c.Low
		volumes[i] = c.Volume
	}

	last := len(candles) - 1
	currentPrice := closes[last]

	result := &IndicatorResult{
		RSI:           calcRSI(closes, 14),
		EMA20:         calcEMA(closes, 20),
		EMA50:         calcEMA(closes, 50),
		ATR14:         calcATR(highs, lows, closes, 14),
		VolumeSMA:     calcSMA(volumes, 20),
	}

	// MACD
	result.MACDLine, result.MACDSignal, result.MACDHistogram = calcMACD(closes, 12, 26, 9)

	// Volume ratio
	if result.VolumeSMA > 0 && len(volumes) > 0 {
		result.VolumeRatio = volumes[last] / result.VolumeSMA
	}

	// Bollinger Bands
	result.BBUpper, result.BBMiddle, result.BBLower = calcBollingerBands(closes, 20, 2.0)
	if result.BBUpper > result.BBLower {
		result.BBWidth = (result.BBUpper - result.BBLower) / result.BBMiddle * 100
		result.BBPosition = (currentPrice - result.BBLower) / (result.BBUpper - result.BBLower)
		result.BBPosition = math.Max(0, math.Min(1, result.BBPosition))
	}

	return result
}

// calcRSI computes the Relative Strength Index (Wilder's smoothing).
func calcRSI(closes []float64, period int) float64 {
	if len(closes) < period+1 {
		return 50 // neutral default when insufficient data
	}

	gains := 0.0
	losses := 0.0

	for i := len(closes) - period; i < len(closes); i++ {
		change := closes[i] - closes[i-1]
		if change > 0 {
			gains += change
		} else {
			losses += math.Abs(change)
		}
	}

	avgGain := gains / float64(period)
	avgLoss := losses / float64(period)

	if avgLoss == 0 {
		return 100
	}

	rs := avgGain / avgLoss
	return 100 - (100 / (1 + rs))
}

// calcEMA computes Exponential Moving Average.
func calcEMA(data []float64, period int) float64 {
	if len(data) < period || period <= 0 {
		return 0
	}

	// Start with SMA for the first EMA value.
	sma := 0.0
	for i := 0; i < period; i++ {
		sma += data[i]
	}
	sma /= float64(period)

	multiplier := 2.0 / float64(period+1)
	ema := sma

	for i := period; i < len(data); i++ {
		ema = (data[i]-ema)*multiplier + ema
	}

	return ema
}

// calcSMA computes Simple Moving Average.
func calcSMA(data []float64, period int) float64 {
	if len(data) < period || period <= 0 {
		if len(data) > 0 {
			sum := 0.0
			for _, v := range data {
				sum += v
			}
			return sum / float64(len(data))
		}
		return 0
	}

	sum := 0.0
	for i := len(data) - period; i < len(data); i++ {
		sum += data[i]
	}
	return sum / float64(period)
}

// calcMACD computes MACD line, signal line, and histogram.
func calcMACD(closes []float64, fast, slow, signal int) (macd, sig, hist float64) {
	if len(closes) < slow+signal {
		return 0, 0, 0
	}

	emaFast := calcEMA(closes, fast)
	emaSlow := calcEMA(closes, slow)
	macd = emaFast - emaSlow

	// For signal line, we need the MACD series, so we compute it point by point.
	macdValues := make([]float64, len(closes))
	for i := 1; i < len(closes); i++ {
		fastEma := calcEMA(closes[:i+1], fast)
		slowEma := calcEMA(closes[:i+1], slow)
		if fastEma > 0 && slowEma > 0 {
			macdValues[i] = fastEma - slowEma
		}
	}

	// Calculate signal line as EMA of MACD values.
	sig = calcEMA(macdValues[slow:], signal)
	hist = macd - sig

	return
}

// calcBollingerBands computes Bollinger Bands (SMA +/- k*stddev).
func calcBollingerBands(closes []float64, period int, k float64) (upper, middle, lower float64) {
	if len(closes) < period {
		if len(closes) > 0 {
			middle = closes[len(closes)-1]
			return middle, middle, middle
		}
		return 0, 0, 0
	}

	middle = calcSMA(closes, period)

	// Calculate standard deviation.
	sumSq := 0.0
	count := 0
	for i := len(closes) - period; i < len(closes); i++ {
		diff := closes[i] - middle
		sumSq += diff * diff
		count++
	}

	if count == 0 {
		return middle, middle, middle
	}

	stdDev := math.Sqrt(sumSq / float64(count))

	upper = middle + k*stdDev
	lower = middle - k*stdDev

	return
}

// calcATR computes Average True Range.
func calcATR(highs, lows, closes []float64, period int) float64 {
	if len(closes) < period+1 {
		return 0
	}

	trValues := make([]float64, len(closes))
	for i := 1; i < len(closes); i++ {
		high := highs[i]
		low := lows[i]
		prevClose := closes[i-1]

		tr1 := high - low
		tr2 := math.Abs(high - prevClose)
		tr3 := math.Abs(low - prevClose)

		trValues[i] = math.Max(tr1, math.Max(tr2, tr3))
	}

	// Use EMA smoothing for ATR.
	return calcEMA(trValues[1:], period)
}

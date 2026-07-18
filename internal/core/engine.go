package core

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"sync"
	"time"

	"hyperliquid-agent/internal/agents"
	"hyperliquid-agent/internal/ai"
	"hyperliquid-agent/internal/config"
	"hyperliquid-agent/internal/datafeeds"
	"hyperliquid-agent/internal/db"
	"hyperliquid-agent/internal/scanner"
)

// Engine is the main orchestrator that runs the tick loop:
// market data -> scanner -> multi-agent voting -> chief decision -> risk -> execution -> ledger.
type Engine struct {
	marketData     *MarketDataService
	account        *AccountService
	risk           *RiskManager
	orderMgr       *OrderManager
	scanr          *scanner.Scanner
	aiProvider     ai.Provider
	promptBuilder  *ai.PromptBuilder
	decisionParser *ai.DecisionParser
	orchestrator   *agents.Orchestrator // multi-agent pipeline (v3.1)
	dataFeeds      *datafeeds.Service   // external data feeds (F&G, CryptoPanic, DeFiLlama)
	database       *sql.DB

	cfg struct {
		scanner *config.ScannerConfig
		risk    *config.RiskConfig
		ai      *config.AIConfig
	}

	state           config.EngineState
	stopCh          chan struct{}
	pauseCh         chan struct{}
	tickCount       int64
	successTick     int64
	failTick        int64
	lastError       string
	startTime       time.Time
	lastDecisionRun time.Time // last multi-agent decision round (throttled by DecisionIntervalMinutes)
	status          *config.AgentStatus
	statusMu        sync.RWMutex
	manualMode      bool
}

// NewEngine creates a new Engine with all dependencies.
func NewEngine(
	marketData *MarketDataService,
	account *AccountService,
	risk *RiskManager,
	orderMgr *OrderManager,
	scannerInst *scanner.Scanner,
	aiProvider ai.Provider,
	promptBuilder *ai.PromptBuilder,
	decisionParser *ai.DecisionParser,
	orchestrator *agents.Orchestrator,
	dataFeeds *datafeeds.Service,
	database *sql.DB,
	scannerCfg *config.ScannerConfig,
	riskCfg *config.RiskConfig,
	aiCfg *config.AIConfig,
) *Engine {
	e := &Engine{
		marketData:     marketData,
		account:        account,
		risk:           risk,
		orderMgr:       orderMgr,
		scanr:          scannerInst,
		aiProvider:     aiProvider,
		promptBuilder:  promptBuilder,
		decisionParser: decisionParser,
		orchestrator:   orchestrator,
		dataFeeds:      dataFeeds,
		database:       database,
		stopCh:         make(chan struct{}),
		pauseCh:        make(chan struct{}),
		state:          config.EngineStateStopped,
		status: &config.AgentStatus{
			Running: false,
			State:   config.EngineStateStopped,
		},
	}
	e.cfg.scanner = scannerCfg
	e.cfg.risk = riskCfg
	e.cfg.ai = aiCfg
	return e
}

// Start begins the tick loop in a background goroutine.
func (e *Engine) Start(ctx context.Context) error {
	e.statusMu.Lock()
	if e.state == config.EngineStateRunning || e.state == config.EngineStatePaused {
		e.statusMu.Unlock()
		return fmt.Errorf("engine already %s", e.state)
	}
	e.state = config.EngineStateRunning
	e.status.Running = true
	e.status.State = config.EngineStateRunning
	e.startTime = time.Now()
	e.stopCh = make(chan struct{}) // 每次启动重新创建通道，避免重复关闭
	e.statusMu.Unlock()

	log.Println("[engine] starting tick loop")

	go e.tickLoop(ctx)
	return nil
}

// Stop signals the engine to stop and waits for the current tick to complete.
func (e *Engine) Stop() {
	e.statusMu.Lock()
	if e.state == config.EngineStateStopped {
		e.statusMu.Unlock()
		return
	}
	wasRunning := e.state == config.EngineStateRunning
	e.state = config.EngineStateStopped
	e.status.Running = false
	e.status.State = config.EngineStateStopped
	e.statusMu.Unlock()

	if wasRunning {
		log.Println("[engine] stopping tick loop")
		close(e.stopCh)
	}
}

// Pause pauses the tick loop but keeps market data running. The engine doesn't
// execute trades while paused but continues gathering data.
func (e *Engine) Pause() error {
	e.statusMu.Lock()
	if e.state != config.EngineStateRunning {
		e.statusMu.Unlock()
		return fmt.Errorf("engine is not running (state=%s)", e.state)
	}
	e.state = config.EngineStatePaused
	e.status.State = config.EngineStatePaused
	e.pauseCh = make(chan struct{})
	e.statusMu.Unlock()

	log.Println("[engine] tick loop paused")
	return nil
}

// Resume resumes a paused engine.
func (e *Engine) Resume() error {
	e.statusMu.Lock()
	if e.state != config.EngineStatePaused {
		e.statusMu.Unlock()
		return fmt.Errorf("engine is not paused (state=%s)", e.state)
	}
	e.state = config.EngineStateRunning
	e.status.State = config.EngineStateRunning
	close(e.pauseCh) // Resume the tick loop.
	e.statusMu.Unlock()

	log.Println("[engine] tick loop resumed")
	return nil
}

// SetManualMode enables/disables manual mode where the engine scans and
// evaluates but does not auto-execute trades. The user must approve via UI.
func (e *Engine) SetManualMode(enabled bool) {
	e.statusMu.Lock()
	e.manualMode = enabled
	e.status.ManualMode = enabled
	e.statusMu.Unlock()

	if enabled {
		log.Println("[engine] manual mode enabled: trades require user approval")
	} else {
		log.Println("[engine] manual mode disabled: auto-execution active")
	}
}

// IsManualMode returns whether manual mode is enabled.
func (e *Engine) IsManualMode() bool {
	e.statusMu.RLock()
	defer e.statusMu.RUnlock()
	return e.manualMode
}

// GetState returns the current engine state.
func (e *Engine) GetState() config.EngineState {
	e.statusMu.RLock()
	defer e.statusMu.RUnlock()
	return e.state
}

// IsRunning returns whether the engine is currently running.
func (e *Engine) IsRunning() bool {
	e.statusMu.RLock()
	defer e.statusMu.RUnlock()
	return e.state == config.EngineStateRunning
}

// GetStatus returns a copy of the current engine status.
func (e *Engine) GetStatus() *config.AgentStatus {
	e.statusMu.RLock()
	defer e.statusMu.RUnlock()

	cp := *e.status

	// Calculate uptime.
	if e.state == config.EngineStateRunning && !e.startTime.IsZero() {
		cp.Uptime = time.Since(e.startTime).Truncate(time.Second).String()
	} else if !e.startTime.IsZero() {
		cp.Uptime = time.Since(e.startTime).Truncate(time.Second).String()
	}
	cp.TotalTicks = e.tickCount
	cp.SuccessfulTicks = e.successTick
	cp.FailedTicks = e.failTick
	cp.ManualMode = e.manualMode

	if cp.OpenPositions != nil {
		copied := make([]config.Position, len(cp.OpenPositions))
		copy(copied, cp.OpenPositions)
		cp.OpenPositions = copied
	}
	if cp.ScannerResults != nil {
		copied := make([]config.ScannedCoin, len(cp.ScannerResults))
		copy(copied, cp.ScannerResults)
		cp.ScannerResults = copied
	}
	return &cp
}

// GetLastError returns the last error that occurred during a tick.
func (e *Engine) GetLastError() string {
	e.statusMu.RLock()
	defer e.statusMu.RUnlock()
	return e.lastError
}

// tickLoop is the main event loop that runs scanner -> AI -> execution ticks.
func (e *Engine) tickLoop(ctx context.Context) {
	interval := time.Duration(e.cfg.scanner.ScanIntervalSeconds) * time.Second
	if interval <= 0 {
		interval = 30 * time.Second
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	log.Printf("[engine] tick loop started, interval=%v", interval)

	for {
		select {
		case <-e.stopCh:
			log.Println("[engine] tick loop stopped")
			return

		case <-ticker.C:
			e.statusMu.RLock()
			st := e.state
			pauseCh := e.pauseCh
			e.statusMu.RUnlock()

			if st == config.EngineStatePaused {
				// Wait until resumed. Use the pauseCh reference captured above.
				log.Println("[engine] tick loop waiting (paused)")
				select {
				case <-e.stopCh:
					return
				case <-pauseCh:
					log.Println("[engine] tick loop resumed from pause")
					continue
				}
			}

			e.runTick(ctx)
		}
	}
}

// runTick performs a single iteration of the trading loop.
func (e *Engine) runTick(ctx context.Context) {
	e.tickCount++
	tickStart := time.Now()

	log.Printf("[engine] tick #%d starting", e.tickCount)

	// Step 1: Get latest market snapshot.
	snapshot := e.marketData.GetSnapshot()
	if snapshot == nil || len(snapshot.Coins) == 0 {
		e.recordTickFailure("no market data available")
		log.Println("[engine] no market data available, skipping tick")
		return
	}

	// Step 2: Refresh account state.
	if err := e.account.Refresh(ctx); err != nil {
		log.Printf("[engine] account refresh error (non-fatal): %v", err)
	}

	// Step 3: Run scanner to get top-N candidates.
	accountState := e.account.GetState()
	candidates := e.scanr.Scan(snapshot, accountState)
	if len(candidates) == 0 {
		log.Println("[engine] no candidates found, skipping AI call")
		e.updateStatus(accountState, candidates)
		e.recordTickSuccess()
		return
	}

	log.Printf("[engine] scanner found %d candidates", len(candidates))

	// Subscribe to candle WebSocket streams for top candidates so the
	// TechAgent has recent OHLCV data for indicator calculation.
	candidateSymbols := make([]string, len(candidates))
	for i, c := range candidates {
		candidateSymbols[i] = c.Coin
	}
	e.marketData.WatchCoinCandles(candidateSymbols)

	// Step 4-6 (v3.1): Multi-agent voting pipeline, throttled to the decision
	// interval (plan §5: decisions run every 15m–1h). The fast scan tick keeps
	// scanner results, SL/TP checks and order sync below responsive.
	interval := time.Duration(e.cfg.scanner.DecisionIntervalMinutes) * time.Minute
	if interval <= 0 {
		interval = time.Hour
	}
	if e.lastDecisionRun.IsZero() || time.Since(e.lastDecisionRun) >= interval {
		e.runDecisionRound(ctx, snapshot, accountState, candidates, interval)
		e.lastDecisionRun = time.Now()
	}

	// Step 9: Check stop-loss / take-profit for existing positions.
	e.checkPositionExits(ctx)

	// Step 10: Sync orders with exchange.
	if err := e.orderMgr.SyncOrders(ctx); err != nil {
		log.Printf("[engine] order sync error: %v", err)
	}

	// Update status for frontend (include latest agent votes).
	e.updateStatus(accountState, candidates)

	e.recordTickSuccess()

	log.Printf("[engine] tick #%d completed in %v", e.tickCount, time.Since(tickStart))
}

// runDecisionRound runs the multi-agent pipeline for all candidate symbols
// plus currently held coins. Called from runTick at the decision interval.
// For each symbol: 5 voting agents (parallel) -> veto gate -> majority check
// -> chief decision -> boundary clamp -> execution, with a ledger record on
// every path.
func (e *Engine) runDecisionRound(ctx context.Context, snapshot *config.MarketSnapshot, accountState *AccountState, candidates []config.ScannedCoin, interval time.Duration) {
	trigger := fmt.Sprintf("interval_%dm", int(interval.Minutes()))

	symbols := make([]string, 0, len(candidates))
	for _, c := range candidates {
		symbols = append(symbols, c.Coin)
	}
	// Include currently held coins for exit decisions.
	for _, pos := range accountState.Positions {
		found := false
		for _, s := range symbols {
			if s == pos.Coin {
				found = true
				break
			}
		}
		if !found {
			symbols = append(symbols, pos.Coin)
		}
	}

	// Load current weekly weights (or use defaults).
	weights, weightSnapshots := e.loadWeights()

	// Build a sharpe-values map for the chief's prompt (plan §6).
	sharpeValues := make(map[string]float64, len(weightSnapshots))
	for _, ws := range weightSnapshots {
		sharpeValues[ws.Agent] = ws.SharpeRatio
	}

	e.statusMu.RLock()
	manual := e.manualMode
	e.statusMu.RUnlock()

	for _, symbol := range symbols {
		cycleID := fmt.Sprintf("%s-%s", time.Now().UTC().Format("2006-01-02T15:04Z"), symbol)

		// Build AgentInput for this symbol.
		input := e.buildAgentInput(symbol, snapshot, accountState)

		log.Printf("[engine] running multi-agent pipeline for %s", symbol)

		// Run vote phase (5 agents in parallel).
		voteResult := e.orchestrator.RunVotePhase(ctx, input)
		voteResult.Weights = weights

		// Calculate weighted score.
		voteResult.WeightedScore = agents.CalculateWeightedScore(voteResult.Votes, weights)

		log.Printf("[engine] %s: vetoed=%v consensus=%v dir=%s score=%.3f abstentions=%d",
			symbol, voteResult.Vetoed, voteResult.ConsensusMet,
			voteResult.ConsensusDirection, voteResult.WeightedScore,
			voteResult.AbstentionCount)

		// Data anomaly gate: >=3 agents timed out/errored → mark & hold
		// (plan §5: "≥3 个 Agent 弃权 → 本轮 HOLD 并在台账标记数据/模型异常").
		if voteResult.AbstentionCount >= 3 {
			log.Printf("[engine] %s DATA ANOMALY: %d agents unresponsive — holding",
				symbol, voteResult.AbstentionCount)
			e.writeLedger(cycleID, symbol, trigger, voteResult, weights, nil, "data_anomaly", "")
			continue
		}

		// Veto gate: any veto = skip this symbol entirely.
		if voteResult.Vetoed {
			log.Printf("[engine] %s VETOED by: %v — skipping", symbol, voteResult.VetoBy)
			e.writeLedger(cycleID, symbol, trigger, voteResult, weights, nil, "vetoed", "")
			continue
		}

		// Majority check: need >=3 votes in same direction.
		if !voteResult.ConsensusMet {
			log.Printf("[engine] %s NO CONSENSUS — holding", symbol)
			e.writeLedger(cycleID, symbol, trigger, voteResult, weights, nil, "no_consensus", "")
			continue
		}

		// Chief decision (LLM final say) — includes last week's Sharpe values
		// per plan §6: "连同各家上周夏普原值一起写进首席决策 Agent 的 prompt".
		chiefDecision, err := e.orchestrator.Chief.Decide(ctx, voteResult.Votes, weights, sharpeValues, symbol, input)
		if err != nil {
			log.Printf("[engine] %s chief decision error: %v — holding", symbol, err)
			e.writeLedger(cycleID, symbol, trigger, voteResult, weights, nil, "chief_error", "")
			continue
		}

		log.Printf("[engine] %s chief decision: %s size_frac=%.2f rationale=%s",
			symbol, chiefDecision.Action, chiefDecision.SizeFraction, chiefDecision.Rationale)

		// Convert ChiefDecision to TradeDecision for execution.
		if chiefDecision.Action == "hold" || chiefDecision.Action == "" {
			e.writeLedger(cycleID, symbol, trigger, voteResult, weights, chiefDecision, "hold", "")
			continue
		}

		// Plan rule #1: the chief may only OPEN in the consensus direction.
		// If it insists on the opposite side, abandon this round (no order).
		if (chiefDecision.Action == "open_long" && voteResult.ConsensusDirection == "short") ||
			(chiefDecision.Action == "open_short" && voteResult.ConsensusDirection == "long") {
			log.Printf("[engine] %s chief chose %s against consensus %s — abandoning round",
				symbol, chiefDecision.Action, voteResult.ConsensusDirection)
			e.writeLedger(cycleID, symbol, trigger, voteResult, weights, chiefDecision, "chief_opposed_consensus",
				`{"status":"rejected","reason":"chief direction opposes majority consensus"}`)
			continue
		}

		// Build TradeDecision for the existing order manager.
		tradeDecision := e.chiefToTradeDecision(chiefDecision, symbol, input)

		// Execute (or skip in manual mode).
		var orderResult string
		if manual {
			log.Printf("[engine] manual mode: decision for %s requires user approval", symbol)
			orderResult = "manual_mode_pending"
		} else {
			if err := e.orderMgr.ExecuteDecision(ctx, tradeDecision); err != nil {
				log.Printf("[engine] %s execution failed: %v", symbol, err)
				orderResult = fmt.Sprintf(`{"error":"%s"}`, err.Error())
			} else {
				orderResult = fmt.Sprintf(`{"status":"executed","action":"%s","size_frac":%.3f}`,
					chiefDecision.Action, chiefDecision.SizeFraction)
			}
		}

		e.writeLedger(cycleID, symbol, trigger, voteResult, weights, chiefDecision, "executed", orderResult)
	}
}

// recordTickSuccess increments the successful tick counter.
func (e *Engine) recordTickSuccess() {
	e.statusMu.Lock()
	e.successTick++
	e.lastError = ""
	e.statusMu.Unlock()
}

// recordTickFailure records a tick failure.
func (e *Engine) recordTickFailure(errMsg string) {
	e.statusMu.Lock()
	e.failTick++
	e.lastError = errMsg
	// If too many consecutive failures, set error state.
	if e.failTick > 0 && e.failTick%5 == 0 {
		if e.state == config.EngineStateRunning {
			e.status.State = config.EngineStateError
			log.Printf("[engine] multiple failures detected (%d), state set to error", e.failTick)
		}
	}
	e.statusMu.Unlock()
}

// checkPositionExits iterates open positions and checks SL/TP triggers.
func (e *Engine) checkPositionExits(ctx context.Context) {
	positions := e.account.GetPositions()
	snapshot := e.marketData.GetSnapshot()

	// Skip auto-execution in manual mode.
	e.statusMu.RLock()
	manual := e.manualMode
	e.statusMu.RUnlock()

	for _, pos := range positions {
		coinData, ok := snapshot.Coins[pos.Coin]
		if !ok {
			continue
		}

		currentPrice := coinData.MidPrice
		if currentPrice <= 0 {
			currentPrice = coinData.MarkPrice
		}

		pos.CurrentPrice = currentPrice

		if e.risk.CheckStopLoss(&pos, currentPrice) {
			log.Printf("[engine] STOP LOSS triggered for %s (%s) at price=%.4f, SL=%.4f",
				pos.Coin, pos.Direction, currentPrice, pos.StopLoss)
			if manual {
				log.Printf("[engine] manual mode: SL exit for %s requires approval", pos.Coin)
			} else {
				if err := e.orderMgr.ClosePosition(ctx, pos.Coin); err != nil {
					log.Printf("[engine] SL close failed for %s: %v", pos.Coin, err)
				}
			}
			continue
		}

		if e.risk.CheckTakeProfit(&pos, currentPrice) {
			log.Printf("[engine] TAKE PROFIT triggered for %s (%s) at price=%.4f, TP=%.4f",
				pos.Coin, pos.Direction, currentPrice, pos.TakeProfit)
			if manual {
				log.Printf("[engine] manual mode: TP exit for %s requires approval", pos.Coin)
			} else {
				if err := e.orderMgr.ClosePosition(ctx, pos.Coin); err != nil {
					log.Printf("[engine] TP close failed for %s: %v", pos.Coin, err)
				}
			}
		}
	}
}

// updateStatus refreshes the AgentStatus for the frontend.
func (e *Engine) updateStatus(accountState *AccountState, candidates []config.ScannedCoin) {
	e.statusMu.Lock()
	defer e.statusMu.Unlock()

	dailyTrades, dailyPnL := e.risk.GetDailyStats()

	e.status.LastTickTime = time.Now().Format(time.RFC3339)
	e.status.Balance = accountState.Balance
	e.status.AvailableMargin = accountState.AvailableMargin
	e.status.TodayPnL = dailyPnL
	e.status.TodayDrawdown = e.account.CalculateDrawdown()
	e.status.DrawdownLimit = e.cfg.risk.DailyDrawdownLimitPct
	e.status.OpenPositions = accountState.Positions
	e.status.ScannerResults = candidates
	e.status.TodayTradeCount = dailyTrades
	e.status.IsCircuitBreaker = e.risk.IsCircuitBroken()
	e.status.Address = accountState.Address
}

// UpdateScannerConfig updates the scanner configuration at runtime.
func (e *Engine) UpdateScannerConfig(cfg *config.ScannerConfig) {
	e.cfg.scanner = cfg
	e.scanr.UpdateConfig(cfg)
	log.Printf("[engine] scanner config updated")
}

// UpdateRiskConfig updates the risk configuration at runtime.
func (e *Engine) UpdateRiskConfig(cfg *config.RiskConfig) {
	e.cfg.risk = cfg
	e.risk.UpdateConfig(cfg)
	log.Printf("[engine] risk config updated")
}

// UpdateAIConfig updates the AI configuration at runtime.
func (e *Engine) UpdateAIConfig(cfg *config.AIConfig) {
	e.cfg.ai = cfg
	e.aiProvider.UpdateConfig(cfg)
	e.orchestrator.UpdateModels(cfg)
	log.Printf("[engine] AI config updated (model=%s, light=%s)", cfg.Model, cfg.LightModel)
}

// TestAIConnection probes the AI provider with a minimal request and returns
// any error. Config changes must be saved before testing (UpdateAIConfig
// propagates to the provider).
func (e *Engine) TestAIConnection(ctx context.Context) error {
	return e.aiProvider.TestConnection(ctx)
}

// GetTickCount returns the current tick count.
func (e *Engine) GetTickCount() int64 {
	return e.tickCount
}

// hoursSince computes hours elapsed since a Unix timestamp.
func hoursSince(ts int64) float64 {
	if ts <= 0 {
		return 0
	}
	return float64(time.Now().Unix()-ts) / 3600.0
}

// GetOrchestrator returns the multi-agent orchestrator.
func (e *Engine) GetOrchestrator() *agents.Orchestrator {
	return e.orchestrator
}

// buildAgentInput constructs an AgentInput from market snapshot and account state
// for a given symbol.
func (e *Engine) buildAgentInput(symbol string, snapshot *config.MarketSnapshot, accountState *AccountState) *agents.AgentInput {
	coin, ok := snapshot.Coins[symbol]
	if !ok {
		return &agents.AgentInput{Symbol: symbol}
	}

	price := coin.MidPrice
	if price <= 0 {
		price = coin.MarkPrice
	}

	// Account context.
	input := &agents.AgentInput{
		Symbol:             symbol,
		CurrentPrice:       price,
		Change24h:          coin.Change24h,
		Volume24h:          coin.Volume24h,
		OpenInterest:       coin.OpenInterest,
		FundingRate:        coin.FundingRate,
		High24h:            coin.High24h,
		Low24h:             coin.Low24h,
		MarkPrice:          coin.MarkPrice,
		CandleData:         e.marketData.GetCandles(symbol),
		Balance:            accountState.Balance,
		AvailableMargin:    accountState.AvailableMargin,
		TodayPnL:           accountState.TodayPnl,
		TotalPositions:     len(accountState.Positions),
		MaxLeverage:        e.cfg.risk.MaxLeverage,
		MaxPositionPct:     e.cfg.risk.MaxPositionPct / 100, // config stores percent; agents expect fraction 0–1
		MaxConcurrentPos:   e.cfg.risk.MaxConcurrentPositions,
		DailyDrawdownPct:   e.cfg.risk.DailyDrawdownLimitPct,
		HoursSinceListed:   hoursSince(coin.LastListingTime),
	}

	// Check if we already hold this coin.
	for _, pos := range accountState.Positions {
		if pos.Coin == symbol {
			input.HasPosition = true
			input.PositionCoin = pos.Coin
			input.PositionDir = pos.Direction
			input.PositionSize = pos.Size
			input.PositionPnL = pos.PnL
			break
		}
	}

	// Populate external data from feeds.
	if e.dataFeeds != nil {
		if fg := e.dataFeeds.GetFearGreed(); fg != nil {
			input.FearGreedIndex = fg.Value
			input.FearGreedLabel = fg.Label
		}
		if news := e.dataFeeds.GetNews(); news != nil {
			// Convert datafeeds.NewsHeadline → agents.NewsHeadline.
			agentNews := make([]agents.NewsHeadline, len(news))
			for i, n := range news {
				agentNews[i] = agents.NewsHeadline{
					Title:       n.Title,
					Source:      n.Source,
					PublishedAt: n.PublishedAt,
				}
			}
			input.CryptoPanicNews = agentNews
		}
		if dl := e.dataFeeds.GetDeFiLlama(); dl != nil {
			input.DefiLlamaTVL = dl.TVL
			input.DefiLlamaTVLChange24h = dl.TVLChange24h
			input.DefiLlamaStableFlow = dl.StablecoinFlow
		}
	}

	return input
}

// loadWeights returns the current weekly weights (or default equal weights) and
// the full weight snapshots (for Sharpe display in the chief prompt, per plan §6).
func (e *Engine) loadWeights() (agents.AgentWeights, []db.WeightSnapshot) {
	weights, err := db.GetLatestWeights(e.database)
	if err != nil || len(weights) == 0 {
		// Cold start: equal weights, no snapshots.
		return agents.AgentWeights{
			"tech": 0.20, "derivatives": 0.20, "sentiment": 0.20,
			"onchain": 0.20, "risk": 0.20,
		}, nil
	}

	w := make(agents.AgentWeights)
	for _, ws := range weights {
		w[ws.Agent] = ws.Weight
	}
	return w, weights
}

// writeLedger persists the decision cycle and all agent votes to SQLite.
func (e *Engine) writeLedger(cycleID, symbol, trigger string, vr *agents.VoteResult, weights agents.AgentWeights, chief *agents.ChiefDecision, outcome, orderResult string) {
	now := time.Now().Unix()

	// Backfill the previous cycle's exit prices FIRST, before inserting the
	// current cycle — UpdatePreviousCycleExitPrices targets the most recent
	// cycle for the symbol, which must still be the previous one at this point.
	currentPrice := 0.0
	snapshot := e.marketData.GetSnapshot()
	if snapshot != nil {
		if coin, ok := snapshot.Coins[symbol]; ok {
			currentPrice = coin.MidPrice
		}
	}
	if currentPrice > 0 {
		if err := db.UpdatePreviousCycleExitPrices(e.database, symbol, currentPrice); err != nil {
			log.Printf("[engine] failed to backfill exit prices: %v", err)
		}
	}

	consensusDir := ""
	if vr.ConsensusMet {
		consensusDir = vr.ConsensusDirection
	}

	chiefAction := ""
	chiefSizeFrac := 0.0
	chiefRationale := ""
	if chief != nil {
		chiefAction = chief.Action
		chiefSizeFrac = chief.SizeFraction
		chiefRationale = chief.Rationale
	}

	cycle := &db.DecisionCycle{
		CycleID:            cycleID,
		Symbol:             symbol,
		Timestamp:          now,
		Trigger:            trigger,
		ConsensusMet:       vr.ConsensusMet,
		ConsensusDirection: consensusDir,
		Vetoed:             vr.Vetoed,
		WeightedScore:      vr.WeightedScore,
		ChiefAction:        chiefAction,
		ChiefSizeFraction:  chiefSizeFrac,
		ChiefRationale:     chiefRationale,
		OrderResult:        orderResult,
		CreatedAt:          now,
	}

	if err := db.InsertDecisionCycle(e.database, cycle); err != nil {
		log.Printf("[engine] failed to write decision cycle: %v", err)
		return
	}

	// Write all agent votes in a single transaction.
	records := make([]db.AgentVoteRecord, 0, len(vr.Votes))
	for _, v := range vr.Votes {
		records = append(records, db.AgentVoteRecord{
			CycleID:      cycleID,
			Agent:        v.Agent,
			Direction:    v.Direction,
			Confidence:   v.Confidence,
			SizeFraction: v.SizeFraction,
			Veto:         v.Veto,
			VetoReason:   v.VetoReason,
			Rationale:    v.Rationale,
			EntryPrice:   v.EntryPrice,
			CreatedAt:    now,
		})
	}
	if err := db.InsertAgentVotes(e.database, records); err != nil {
		log.Printf("[engine] failed to write agent votes: %v", err)
	}
}

// chiefToTradeDecision converts a ChiefDecision to the existing config.TradeDecision format
// for execution through the existing OrderManager.
func (e *Engine) chiefToTradeDecision(chief *agents.ChiefDecision, symbol string, input *agents.AgentInput) *config.TradeDecision {
	action := chief.Action // "open_long" | "open_short" | "close" | "hold"

	entryPrice := chief.EntryPrice
	if entryPrice <= 0 {
		entryPrice = input.CurrentPrice
	}

	// Position sizing per plan §8:
	//   notional (USD) = size_fraction × equity × max_position_pct × max_leverage
	// MaxPositionPct is stored in percent (e.g. 30.0), hence /100.
	// The exchange order size is in COIN units, so convert via entry price.
	notionalUSD := chief.SizeFraction * input.Balance * (e.cfg.risk.MaxPositionPct / 100) * float64(e.cfg.risk.MaxLeverage)
	size := 0.0
	if entryPrice > 0 {
		size = notionalUSD / entryPrice
	}

	stopLoss := chief.StopLoss
	takeProfit := chief.TakeProfit

	// Auto-calculate SL/TP if not set by chief.
	if stopLoss == 0 && entryPrice > 0 {
		if action == "open_long" {
			stopLoss = entryPrice * (1 - e.cfg.risk.StopLossPct/100)
		} else if action == "open_short" {
			stopLoss = entryPrice * (1 + e.cfg.risk.StopLossPct/100)
		}
	}
	if takeProfit == 0 && entryPrice > 0 {
		if action == "open_long" {
			takeProfit = entryPrice * (1 + e.cfg.risk.TakeProfitPct/100)
		} else if action == "open_short" {
			takeProfit = entryPrice * (1 - e.cfg.risk.TakeProfitPct/100)
		}
	}

	return &config.TradeDecision{
		Action:     action,
		Coin:       symbol,
		Size:       size,
		Leverage:   e.cfg.risk.DefaultLeverage,
		EntryPrice: entryPrice,
		StopLoss:   stopLoss,
		TakeProfit: takeProfit,
		Confidence: chief.Confidence * 100,
		Reasoning:  chief.Rationale,
	}
}

// convertToAIAccountState converts core.AccountState to ai.AccountState for prompt building.
// DEPRECATED: kept for backward compatibility with legacy single-AI path.
func convertToAIAccountState(state *AccountState) *ai.AccountState {
	positions := make([]ai.AccountPosition, len(state.Positions))
	for i, p := range state.Positions {
		positions[i] = ai.AccountPosition{
			Coin:         p.Coin,
			Direction:    p.Direction,
			Size:         p.Size,
			EntryPrice:   p.EntryPrice,
			CurrentPrice: p.CurrentPrice,
			Leverage:     p.Leverage,
			PnL:          p.PnL,
			PnLPct:       p.PnLPct,
			StopLoss:     p.StopLoss,
			TakeProfit:   p.TakeProfit,
		}
	}
	return &ai.AccountState{
		Balance:           state.Balance,
		AvailableMargin:   state.AvailableMargin,
		TotalPnl:          state.TotalPnl,
		TodayPnl:          state.TodayPnl,
		TodayStartBalance: state.TodayStartBalance,
		Positions:         positions,
	}
}

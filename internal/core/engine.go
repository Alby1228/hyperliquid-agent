package core

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"sync"
	"time"

	"hyperliquid-agent/internal/ai"
	"hyperliquid-agent/internal/config"
	"hyperliquid-agent/internal/scanner"
)

// Engine is the main orchestrator that runs the tick loop:
// market data -> scanner -> AI -> risk -> execution -> monitoring.
type Engine struct {
	marketData     *MarketDataService
	account        *AccountService
	risk           *RiskManager
	orderMgr       *OrderManager
	scanr          *scanner.Scanner
	aiProvider     ai.Provider
	promptBuilder  *ai.PromptBuilder
	decisionParser *ai.DecisionParser
	db             *sql.DB

	cfg struct {
		scanner *config.ScannerConfig
		risk    *config.RiskConfig
		ai      *config.AIConfig
	}

	state       config.EngineState
	stopCh      chan struct{}
	pauseCh     chan struct{}
	tickCount   int64
	successTick int64
	failTick    int64
	lastError   string
	startTime   time.Time
	status      *config.AgentStatus
	statusMu    sync.RWMutex
	manualMode  bool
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
	db *sql.DB,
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
		db:             db,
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

	// Step 4: Build AI prompt.
	aiAccountState := convertToAIAccountState(accountState)
	chatReq := e.promptBuilder.Build(candidates, aiAccountState, e.cfg.risk)

	// Step 5: Call AI.
	response, err := e.aiProvider.Chat(ctx, chatReq)
	if err != nil {
		errMsg := fmt.Sprintf("AI call failed: %v", err)
		log.Printf("[engine] %s", errMsg)
		e.recordTickFailure(errMsg)
		return
	}

	// Step 6: Parse decisions.
	decisions, err := e.decisionParser.Parse(response)
	if err != nil {
		errMsg := fmt.Sprintf("failed to parse AI response: %v", err)
		log.Printf("[engine] %s", errMsg)
		e.recordTickFailure(errMsg)
		return
	}

	log.Printf("[engine] AI returned %d decisions", len(decisions))

	// Step 7-8: Execute each decision through risk manager and order manager.
	// In manual mode, skip auto-execution.
	e.statusMu.RLock()
	manual := e.manualMode
	e.statusMu.RUnlock()

	if manual {
		log.Printf("[engine] manual mode: %d decisions require user approval", len(decisions))
	} else {
		for _, d := range decisions {
			if err := e.orderMgr.ExecuteDecision(ctx, &d); err != nil {
				log.Printf("[engine] decision failed for %s (action=%s): %v", d.Coin, d.Action, err)
			}
		}
	}

	// Step 9: Check stop-loss / take-profit for existing positions.
	e.checkPositionExits(ctx)

	// Step 10: Sync orders with exchange.
	if err := e.orderMgr.SyncOrders(ctx); err != nil {
		log.Printf("[engine] order sync error: %v", err)
	}

	// Update status for frontend.
	e.updateStatus(accountState, candidates)

	e.recordTickSuccess()

	log.Printf("[engine] tick #%d completed in %v", e.tickCount, time.Since(tickStart))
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
	log.Printf("[engine] AI config updated")
}

// GetTickCount returns the current tick count.
func (e *Engine) GetTickCount() int64 {
	return e.tickCount
}

// convertToAIAccountState converts core.AccountState to ai.AccountState for prompt building.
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

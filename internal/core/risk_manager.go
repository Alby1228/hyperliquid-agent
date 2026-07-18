package core

import (
	"database/sql"
	"fmt"
	"math"
	"sync"
	"time"

	"hyperliquid-agent/internal/config"
	"hyperliquid-agent/internal/db"
)

// RiskManager enforces all risk checks before a trade decision is executed.
// This is a hard-defence layer — ALL AI decisions must pass validation.
type RiskManager struct {
	config             *config.RiskConfig
	account            *AccountService
	db                 *sql.DB
	todayTrades        int
	dailyPnL           float64
	circuitBroken      bool
	circuitBreakReason string
	lastTradeTime      time.Time
	lastTradeWasLoss   bool
	mu                 sync.Mutex
}

// NewRiskManager creates a new RiskManager.
func NewRiskManager(cfg *config.RiskConfig, account *AccountService, db *sql.DB) *RiskManager {
	return &RiskManager{
		config:  cfg,
		account: account,
		db:      db,
	}
}

// ValidateDecision runs all risk checks against a proposed trade decision.
// Returns nil if the decision passes validation, or a descriptive error if rejected.
// This method may MODIFY the decision (e.g., cap size, set leverage defaults, add SL/TP).
func (rm *RiskManager) ValidateDecision(decision *config.TradeDecision) error {
	rm.mu.Lock()
	defer rm.mu.Unlock()

	// 1. Circuit breaker: if tripped, reject all opens (allows closes).
	if rm.circuitBroken {
		if decision.Action != "close" {
			return fmt.Errorf("circuit breaker tripped: %s", rm.circuitBreakReason)
		}
	}

	// "hold" and "close" actions skip most checks.
	if decision.Action == "hold" {
		return nil
	}

	if decision.Action == "close" {
		return nil
	}

	// 2. Daily trade count check.
	if rm.todayTrades >= rm.config.MaxDailyTrades {
		return fmt.Errorf("daily trade limit reached: %d/%d", rm.todayTrades, rm.config.MaxDailyTrades)
	}

	// 3. Drawdown check.
	drawdownPct := rm.account.CalculateDrawdown()
	if drawdownPct >= rm.config.DailyDrawdownLimitPct {
		rm.circuitBroken = true
		rm.circuitBreakReason = fmt.Sprintf(
			"daily drawdown limit exceeded: %.2f%% >= %.2f%%",
			drawdownPct, rm.config.DailyDrawdownLimitPct,
		)
		return fmt.Errorf("circuit breaker tripped: %s", rm.circuitBreakReason)
	}

	// 4. Position limit check.
	accountState := rm.account.GetState()
	openPositions := len(accountState.Positions)
	if openPositions >= rm.config.MaxConcurrentPositions {
		return fmt.Errorf("max concurrent positions reached: %d/%d",
			openPositions, rm.config.MaxConcurrentPositions)
	}

	// 5. Duplicate position check — if we already have a position on this coin
	// in the opposite direction, reject (must close first).
	hasPos, existingPos := rm.account.HasPosition(decision.Coin)
	if hasPos && existingPos != nil {
		decisionDir := "long"
		if decision.Action == "open_short" {
			decisionDir = "short"
		}
		if existingPos.Direction != decisionDir {
			return fmt.Errorf("duplicate position on %s: existing %s position must be closed before opening %s",
				decision.Coin, existingPos.Direction, decisionDir)
		}
		// Same direction — also reject; modify existing position instead.
		return fmt.Errorf("already have a %s position on %s; close or modify existing position",
			existingPos.Direction, decision.Coin)
	}

	balance := rm.account.GetBalance()

	// 6. Notional cap (plan §8): size×price must not exceed
	//    balance × MaxPositionPct × MaxLeverage. decision.Size is in COIN units;
	//    MaxPositionPct is stored in percent, hence /100.
	if decision.EntryPrice > 0 {
		maxNotional := balance * (rm.config.MaxPositionPct / 100) * float64(rm.config.MaxLeverage)
		notional := decision.Size * decision.EntryPrice
		if notional > maxNotional {
			decision.Size = maxNotional / decision.EntryPrice
			notional = maxNotional
		}

		// 6b. Hyperliquid minimum order notional is $10 — abandon smaller orders.
		if notional < 10 {
			return fmt.Errorf("order notional $%.2f below Hyperliquid $10 minimum — abandoning", notional)
		}
	}
	if decision.Size <= 0 {
		return fmt.Errorf("invalid position size: %.4f", decision.Size)
	}

	// 7. Total exposure check (values in USD; percent config /100).
	totalPositionValue := 0.0
	for _, pos := range accountState.Positions {
		totalPositionValue += pos.Size * pos.EntryPrice
	}
	newPositionValue := decision.Size * decision.EntryPrice
	if decision.EntryPrice == 0 {
		// If market order (entry_price=0), estimate using size only for exposure calc.
		newPositionValue = decision.Size
	}
	maxExposure := balance * (rm.config.MaxTotalExposurePct / 100)
	if totalPositionValue+newPositionValue > maxExposure {
		return fmt.Errorf("total exposure would exceed limit: %.2f + %.2f > %.2f",
			totalPositionValue, newPositionValue, maxExposure)
	}

	// 8. Leverage cap.
	if decision.Leverage > rm.config.MaxLeverage {
		decision.Leverage = rm.config.MaxLeverage
	}
	if decision.Leverage <= 0 {
		decision.Leverage = rm.config.DefaultLeverage
	}

	// 9. Stop loss: if not set, calculate from StopLossPct.
	if decision.StopLoss == 0 && decision.EntryPrice > 0 {
		if decision.Action == "open_long" {
			decision.StopLoss = decision.EntryPrice * (1 - rm.config.StopLossPct/100)
		} else {
			decision.StopLoss = decision.EntryPrice * (1 + rm.config.StopLossPct/100)
		}
	}

	// 10. Take profit: if not set, calculate from TakeProfitPct.
	if decision.TakeProfit == 0 && decision.EntryPrice > 0 {
		if decision.Action == "open_long" {
			decision.TakeProfit = decision.EntryPrice * (1 + rm.config.TakeProfitPct/100)
		} else {
			decision.TakeProfit = decision.EntryPrice * (1 - rm.config.TakeProfitPct/100)
		}
	}

	// 11. Cooldown: if last trade was a loss and time since < CooldownMinutes, reject.
	if rm.lastTradeWasLoss && !rm.lastTradeTime.IsZero() {
		cooldownDuration := time.Duration(rm.config.CooldownMinutes) * time.Minute
		if time.Since(rm.lastTradeTime) < cooldownDuration {
			remaining := cooldownDuration - time.Since(rm.lastTradeTime)
			return fmt.Errorf("cooldown active: %.0f seconds remaining (last trade was a loss)",
				remaining.Seconds())
		}
	}

	return nil
}

// UpdateConfig updates the risk configuration at runtime.
func (rm *RiskManager) UpdateConfig(cfg *config.RiskConfig) {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	rm.config = cfg
}

// GetConfig returns a copy of the current risk config.
func (rm *RiskManager) GetConfig() *config.RiskConfig {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	cp := *rm.config
	return &cp
}

// IsCircuitBroken returns whether the circuit breaker is tripped.
func (rm *RiskManager) IsCircuitBroken() bool {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	return rm.circuitBroken
}

// CircuitBreakReason returns the reason for the circuit breaker trip.
func (rm *RiskManager) CircuitBreakReason() string {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	return rm.circuitBreakReason
}

// ResetCircuitBreaker resets the circuit breaker (e.g., after user acknowledgement).
func (rm *RiskManager) ResetCircuitBreaker() {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	rm.circuitBroken = false
	rm.circuitBreakReason = ""
}

// ResetDaily resets the daily trade counter and PnL tracking.
// Should be called at midnight UTC.
func (rm *RiskManager) ResetDaily() {
	rm.mu.Lock()
	defer rm.mu.Unlock()

	rm.todayTrades = 0
	rm.dailyPnL = 0
	rm.lastTradeTime = time.Time{}
	rm.lastTradeWasLoss = false
	// Don't reset circuit breaker — it resets when account is back within limits.
}

// RecordTrade increments the trade counter and updates daily PnL tracking.
func (rm *RiskManager) RecordTrade(trade *config.Trade) {
	rm.mu.Lock()
	defer rm.mu.Unlock()

	rm.todayTrades++
	rm.dailyPnL += trade.PnL
	rm.lastTradeTime = time.Now()
	rm.lastTradeWasLoss = trade.PnL < 0
}

// GetDailyStats returns the current daily trade count and PnL.
func (rm *RiskManager) GetDailyStats() (trades int, pnl float64) {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	return rm.todayTrades, rm.dailyPnL
}

// CheckStopLoss checks if a position's stop loss has been triggered at the current price.
// Returns true if SL is triggered.
func (rm *RiskManager) CheckStopLoss(position *config.Position, currentPrice float64) bool {
	if position.StopLoss <= 0 || currentPrice <= 0 {
		return false
	}

	if position.Direction == "long" {
		// For longs: trigger if price drops below SL.
		return currentPrice <= position.StopLoss
	}
	// For shorts: trigger if price rises above SL.
	return currentPrice >= position.StopLoss
}

// CheckTakeProfit checks if a position's take profit has been triggered at the current price.
// Returns true if TP is triggered.
func (rm *RiskManager) CheckTakeProfit(position *config.Position, currentPrice float64) bool {
	if position.TakeProfit <= 0 || currentPrice <= 0 {
		return false
	}

	if position.Direction == "long" {
		// For longs: trigger if price rises above TP.
		return currentPrice >= position.TakeProfit
	}
	// For shorts: trigger if price drops below TP.
	return currentPrice <= position.TakeProfit
}

// LoadDailyState loads today's trade count and PnL from the database.
// Should be called on startup.
func (rm *RiskManager) LoadDailyState() error {
	count, err := db.GetTodayTradeCount(rm.db)
	if err != nil {
		return fmt.Errorf("load today trade count: %w", err)
	}

	pnl, err := db.GetTodayPnL(rm.db)
	if err != nil {
		return fmt.Errorf("load today pnl: %w", err)
	}

	rm.mu.Lock()
	defer rm.mu.Unlock()
	rm.todayTrades = count
	rm.dailyPnL = pnl

	return nil
}

// CalculateMaxDrawdownRemaining returns the remaining drawdown available before
// the circuit breaker trips, as a dollar value.
func (rm *RiskManager) CalculateMaxDrawdownRemaining() float64 {
	rm.mu.Lock()
	defer rm.mu.Unlock()

	accountState := rm.account.GetState()
	if accountState.TodayStartBalance <= 0 {
		return 0
	}

	currentDrawdown := accountState.TodayStartBalance - accountState.Balance
	if currentDrawdown < 0 {
		currentDrawdown = 0
	}

	maxDrawdownDollars := accountState.TodayStartBalance * rm.config.DailyDrawdownLimitPct / 100
	remaining := maxDrawdownDollars - currentDrawdown

	return math.Max(0, remaining)
}

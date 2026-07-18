package core

import (
	"context"
	"fmt"
	"strings"

	"hyperliquid-agent/internal/agents"
)

// RiskAgent is a rule-engine agent that uses the existing RiskManager
// to perform hard-defense checks. It does NOT call any AI/LLM provider.
// It implements the agents.Agent interface and is the only agent that can
// issue a binding veto.
type RiskAgent struct {
	riskManager *RiskManager
}

// NewRiskAgent creates a new RiskAgent backed by the core RiskManager.
func NewRiskAgent(rm *RiskManager) *RiskAgent {
	return &RiskAgent{riskManager: rm}
}

// Name returns the agent identifier.
func (a *RiskAgent) Name() string { return "risk" }

// Analyze runs all risk checks and returns a vote.
// This is a pure rule engine — no LLM involved.
// Veto=true if any hard limit is breached (Direction="flat").
// When no veto: returns Direction from funding-extreme fade signal, or "flat" if neutral.
func (a *RiskAgent) Analyze(_ context.Context, input *agents.AgentInput) (*agents.AgentVote, error) {
	var vetoReasons []string

	// 1. Circuit breaker check.
	if a.riskManager.IsCircuitBroken() {
		reason := a.riskManager.CircuitBreakReason()
		if reason == "" {
			reason = "circuit breaker tripped (no reason recorded)"
		}
		vetoReasons = append(vetoReasons, "circuit_breaker_tripped: "+reason)
	}

	// 2. Daily drawdown check.
	drawdownRemaining := a.riskManager.CalculateMaxDrawdownRemaining()
	if drawdownRemaining <= 0 {
		vetoReasons = append(vetoReasons, fmt.Sprintf(
			"daily_drawdown_exceeded: limit exhausted (%.2f%% limit)", input.DailyDrawdownPct))
	}

	// 3. PnL-based drawdown check.
	todayStart := input.Balance - input.TodayPnL
	if todayStart > 0 && input.Balance > 0 {
		drawdownPct := (todayStart - input.Balance) / todayStart * 100
		if drawdownPct >= input.DailyDrawdownPct {
			vetoReasons = append(vetoReasons, fmt.Sprintf(
				"daily_drawdown_exceeded: %.2f%% exceeds limit %.2f%%", drawdownPct, input.DailyDrawdownPct))
		}
	}

	// 4. Max concurrent positions check.
	if input.TotalPositions >= input.MaxConcurrentPos && input.MaxConcurrentPos > 0 && !input.HasPosition {
		vetoReasons = append(vetoReasons, fmt.Sprintf(
			"max_positions_reached: %d/%d", input.TotalPositions, input.MaxConcurrentPos))
	}

	// 5. Funding rate extreme check — directional signal, not a veto.
	// Extreme funding (>0.05% per 1h interval) suggests one side is overcrowded.
	// Fade the crowd by leaning toward the opposite direction on non-vetoed paths.
	var fundingWarning string
	var fundingDirection string
	var fundingConfidence float64
	absFunding := input.FundingRate
	if absFunding < 0 {
		absFunding = -absFunding
	}
	if absFunding > 0.0005 {
		if input.FundingRate > 0.0005 {
			fundingDirection = "short"
			fundingWarning = fmt.Sprintf(
				"funding_extreme_warning: funding at %.4f%% suggests long side is overcrowded",
				input.FundingRate*100)
		} else {
			fundingDirection = "long"
			fundingWarning = fmt.Sprintf(
				"funding_extreme_warning: funding at %.4f%% suggests short side is overcrowded",
				input.FundingRate*100)
		}
		fundingConfidence = 0.55
	}

	// 6. Data health: negative or zero values where impossible.
	if input.CurrentPrice <= 0 {
		vetoReasons = append(vetoReasons, "data_unhealthy: current price is zero or negative")
	}
	if input.MarkPrice <= 0 {
		vetoReasons = append(vetoReasons, "data_unhealthy: mark price is zero or negative")
	}
	if input.Volume24h < 0 {
		vetoReasons = append(vetoReasons, "data_unhealthy: volume is negative")
	}

	// 7. Kill switch: delisted or extremely new asset.
	if input.HoursSinceListed < 0.1 && input.HoursSinceListed > 0 {
		vetoReasons = append(vetoReasons, fmt.Sprintf(
			"data_unhealthy: insufficient history (%.1f hours listed)", input.HoursSinceListed))
	}

	// 8. Available margin check (must have at least 1% of balance available for new positions).
	if !input.HasPosition && input.Balance > 0 {
		minMargin := input.Balance * 0.01
		if input.AvailableMargin < minMargin {
			vetoReasons = append(vetoReasons, fmt.Sprintf(
				"insufficient_margin: available %.2f below 1%% of balance (%.2f)",
				input.AvailableMargin, minMargin))
		}
	}

	if len(vetoReasons) > 0 {
		return &agents.AgentVote{
			Agent:        a.Name(),
			Direction:    "flat",
			Confidence:   1.0,
			SizeFraction: 0,
			Veto:         true,
			VetoReason:   strings.Join(vetoReasons, "; "),
			Rationale:    fmt.Sprintf("Risk check failed: %s", strings.Join(vetoReasons, "; ")),
			EntryPrice:   input.CurrentPrice,
		}, nil
	}

	// All checks passed.
	direction := "flat"
	confidence := 1.0
	rationale := "All risk checks passed. Circuit breaker healthy, drawdown within limits, data integrity verified."

	if fundingDirection != "" {
		direction = fundingDirection
		confidence = fundingConfidence
		rationale = fundingWarning
	}

	return &agents.AgentVote{
		Agent:        a.Name(),
		Direction:    direction,
		Confidence:   confidence,
		SizeFraction: 0,
		Veto:         false,
		Rationale:    rationale,
		EntryPrice:   input.CurrentPrice,
	}, nil
}

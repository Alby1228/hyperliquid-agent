package core

import (
	"context"
	"log"
	"math"
	"strconv"
	"sync"

	"hyperliquid-agent/internal/config"
	"hyperliquid-agent/internal/exchange"
)

// AccountState holds the current account snapshot.
type AccountState struct {
	Address           string            `json:"address"`
	Balance           float64           `json:"balance"`
	AvailableMargin   float64           `json:"available_margin"`
	TotalPnl          float64           `json:"total_pnl"`
	TodayPnl          float64           `json:"today_pnl"`
	TodayStartBalance float64           `json:"today_start_balance"`
	Positions         []config.Position `json:"positions"`
}

// AccountService tracks and refreshes account state from the exchange.
type AccountService struct {
	client  *exchange.Client
	address string
	mu      sync.RWMutex
	state   *AccountState
}

// NewAccountService creates a new AccountService.
func NewAccountService(client *exchange.Client) *AccountService {
	return &AccountService{
		client: client,
		state: &AccountState{
			Positions: make([]config.Position, 0),
		},
	}
}

// SetAddress sets the tracked wallet address.
func (s *AccountService) SetAddress(address string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.address = address
	s.state.Address = address
}

// GetAddress returns the current tracked address.
func (s *AccountService) GetAddress() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.address
}

// Refresh fetches the latest clearinghouse state and updates the account state.
func (s *AccountService) Refresh(ctx context.Context) error {
	s.mu.RLock()
	addr := s.address
	s.mu.RUnlock()

	if addr == "" {
		return nil
	}

	state, err := s.client.GetAccountState(ctx, addr)
	if err != nil {
		log.Printf("[account] refresh error: %v", err)
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	accountValue, _ := strconv.ParseFloat(state.MarginSummary.AccountValue, 64)
	totalMarginUsed, _ := strconv.ParseFloat(state.MarginSummary.TotalMarginUsed, 64)
	availableMargin := math.Max(0, accountValue-totalMarginUsed)

	if s.state.TodayStartBalance == 0 && accountValue > 0 {
		s.state.TodayStartBalance = accountValue
	}

	positions := make([]config.Position, 0)
	for _, assetPos := range state.AssetPositions {
		pos := assetPos.Position
		szi, _ := strconv.ParseFloat(pos.Szi, 64)
		if szi == 0 {
			continue
		}

		entryPx := 0.0
		if pos.EntryPx != nil {
			entryPx, _ = strconv.ParseFloat(*pos.EntryPx, 64)
		}

		unrealizedPnl, _ := strconv.ParseFloat(pos.UnrealizedPnl, 64)
		returnOnEquity, _ := strconv.ParseFloat(pos.ReturnOnEquity, 64)

		direction := "long"
		if szi < 0 {
			direction = "short"
			szi = math.Abs(szi)
		}

		p := config.Position{
			Coin:         pos.Coin,
			Direction:    direction,
			Size:         szi,
			EntryPrice:   entryPx,
			CurrentPrice: 0,
			Leverage:     pos.Leverage.Value,
			PnL:          unrealizedPnl,
			PnLPct:       returnOnEquity * 100,
		}

		positions = append(positions, p)
	}

	s.state.Balance = accountValue
	s.state.AvailableMargin = availableMargin
	s.state.Positions = positions
	s.state.TodayPnl = s.state.Balance - s.state.TodayStartBalance

	return nil
}

// GetState returns a copy of the current account state.
func (s *AccountService) GetState() *AccountState {
	s.mu.RLock()
	defer s.mu.RUnlock()

	cp := &AccountState{
		Address:           s.state.Address,
		Balance:           s.state.Balance,
		AvailableMargin:   s.state.AvailableMargin,
		TotalPnl:          s.state.TotalPnl,
		TodayPnl:          s.state.TodayPnl,
		TodayStartBalance: s.state.TodayStartBalance,
		Positions:         make([]config.Position, len(s.state.Positions)),
	}
	copy(cp.Positions, s.state.Positions)
	return cp
}

// GetPositions returns a copy of current open positions.
func (s *AccountService) GetPositions() []config.Position {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cp := make([]config.Position, len(s.state.Positions))
	copy(cp, s.state.Positions)
	return cp
}

// HasPosition checks if the account has an open position on a coin.
func (s *AccountService) HasPosition(coin string) (bool, *config.Position) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for i := range s.state.Positions {
		if s.state.Positions[i].Coin == coin {
			cp := s.state.Positions[i]
			return true, &cp
		}
	}
	return false, nil
}

// GetBalance returns the current account balance.
func (s *AccountService) GetBalance() float64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state.Balance
}

// GetAvailableMargin returns the current available margin.
func (s *AccountService) GetAvailableMargin() float64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state.AvailableMargin
}

// CalculateTodayPnl returns today's PnL.
func (s *AccountService) CalculateTodayPnl() float64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state.Balance - s.state.TodayStartBalance
}

// CalculateDrawdown returns the drawdown as a percentage of today's start balance.
func (s *AccountService) CalculateDrawdown() float64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.state.TodayStartBalance <= 0 {
		return 0
	}
	drawdown := s.state.TodayStartBalance - s.state.Balance
	if drawdown <= 0 {
		return 0
	}
	return (drawdown / s.state.TodayStartBalance) * 100
}

// ResetDailyState resets the daily start balance and PnL tracking.
func (s *AccountService) ResetDailyState() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.TodayStartBalance = s.state.Balance
	s.state.TodayPnl = 0
}


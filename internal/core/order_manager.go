package core

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"sync"
	"time"

	hyperliquid "github.com/sonirico/go-hyperliquid"

	"hyperliquid-agent/internal/config"
	"hyperliquid-agent/internal/db"
	"hyperliquid-agent/internal/exchange"
)

// OrderManager manages the full order lifecycle: building, submitting, and tracking orders.
type OrderManager struct {
	client       *exchange.Client
	risk         *RiskManager
	account      *AccountService
	db           *sql.DB
	network      string
	mu           sync.Mutex
	activeOrders map[int64]*config.Order
	slippagePct  float64
}

// NewOrderManager creates a new OrderManager.
func NewOrderManager(
	client *exchange.Client,
	risk *RiskManager,
	account *AccountService,
	database *sql.DB,
	network string,
) *OrderManager {
	return &OrderManager{
		client:       client,
		risk:         risk,
		account:      account,
		db:           database,
		network:      network,
		activeOrders: make(map[int64]*config.Order),
		slippagePct:  0.05, // 5% default.
	}
}

// SetClient updates the exchange client (called when wallet connects).
func (om *OrderManager) SetClient(client *exchange.Client) {
	om.mu.Lock()
	defer om.mu.Unlock()
	om.client = client
}

// SetSlippage sets the default slippage percentage for market orders.
func (om *OrderManager) SetSlippage(pct float64) {
	om.mu.Lock()
	defer om.mu.Unlock()
	if pct > 0 {
		om.slippagePct = pct
	}
}

// ExecuteDecision processes a trade decision through the full lifecycle:
// validation -> order building -> submission -> recording.
func (om *OrderManager) ExecuteDecision(ctx context.Context, decision *config.TradeDecision) error {
	// Step 1: Validate through risk manager.
	if err := om.risk.ValidateDecision(decision); err != nil {
		_ = db.InsertLog(om.db, "WARN", fmt.Sprintf("decision rejected for %s: %v", decision.Coin, err))
		return fmt.Errorf("risk validation failed: %w", err)
	}

	switch decision.Action {
	case "hold":
		return nil

	case "close":
		return om.ClosePosition(ctx, decision.Coin)

	case "open_long", "open_short":
		return om.openPosition(ctx, decision)

	default:
		return fmt.Errorf("unknown action: %s", decision.Action)
	}
}

// openPosition builds and submits an open order for a long or short position.
func (om *OrderManager) openPosition(ctx context.Context, decision *config.TradeDecision) error {
	om.mu.Lock()
	client := om.client
	slippage := om.slippagePct
	om.mu.Unlock()

	if client == nil {
		return fmt.Errorf("exchange client not initialized")
	}
	if !client.IsExchangeReady() {
		return fmt.Errorf("exchange not ready: no signing key set")
	}

	// Set leverage first.
	if err := client.UpdateLeverage(ctx, decision.Coin, decision.Leverage, true); err != nil {
		_ = db.InsertLog(om.db, "WARN", fmt.Sprintf("failed to update leverage for %s: %v", decision.Coin, err))
	}

	isBuy := decision.Action == "open_long"

	if decision.EntryPrice > 0 {
		orderReq := om.buildLimitOrder(decision, isBuy)
		status, err := client.PlaceOrder(ctx, orderReq, nil)
		if err != nil {
			_ = db.InsertLog(om.db, "ERROR", fmt.Sprintf("limit order failed for %s: %v", decision.Coin, err))
			return fmt.Errorf("place limit order: %w", err)
		}
		om.recordNewTrade(decision, status)
		_ = db.InsertLog(om.db, "INFO", fmt.Sprintf("limit order placed: %s %s size=%.4f price=%.4f lev=%dx",
			decision.Action, decision.Coin, decision.Size, decision.EntryPrice, decision.Leverage))

		// Place exchange-native SL/TP trigger orders so the position is
		// protected even if the agent process stops.
		om.placeSLTP(ctx, decision, isBuy)

		return nil
	}

	status, err := client.PlaceMarketOpen(ctx, decision.Coin, isBuy, decision.Size, slippage, nil, nil)
	if err != nil {
		_ = db.InsertLog(om.db, "ERROR", fmt.Sprintf("market open failed for %s: %v", decision.Coin, err))
		return fmt.Errorf("place market open: %w", err)
	}

	om.recordNewTrade(decision, status)
	_ = db.InsertLog(om.db, "INFO", fmt.Sprintf("market order placed: %s %s size=%.4f lev=%dx slippage=%.2f%%",
		decision.Action, decision.Coin, decision.Size, decision.Leverage, slippage*100))

	// Place exchange-native SL/TP trigger orders.
	om.placeSLTP(ctx, decision, isBuy)

	return nil
}

func (om *OrderManager) buildLimitOrder(decision *config.TradeDecision, isBuy bool) hyperliquid.CreateOrderRequest {
	return hyperliquid.CreateOrderRequest{
		Coin:       decision.Coin,
		IsBuy:      isBuy,
		Price:      decision.EntryPrice,
		Size:       decision.Size,
		ReduceOnly: false,
		OrderType: hyperliquid.OrderType{
			Limit: &hyperliquid.LimitOrderType{
				Tif: hyperliquid.TifGtc,
			},
		},
	}
}

// placeSLTP places exchange-native stop-loss and take-profit trigger orders
// after a position is opened. The trigger orders are reduce-only and use the
// opposite direction (close direction) of the position.
func (om *OrderManager) placeSLTP(ctx context.Context, decision *config.TradeDecision, isBuy bool) {
	// closeDirBuy is the opposite of position direction.
	// For longs (isBuy=true), close is sell (isBuy=false).
	// For shorts (isBuy=false), close is buy (isBuy=true).
	closeDirBuy := !isBuy

	if decision.StopLoss > 0 {
		if err := om.placeTriggerOrder(ctx, decision.Coin, closeDirBuy, decision.Size, decision.StopLoss, string(hyperliquid.StopLoss), true); err != nil {
			_ = db.InsertLog(om.db, "ERROR", fmt.Sprintf("SL trigger order failed for %s: %v", decision.Coin, err))
		} else {
			_ = db.InsertLog(om.db, "INFO", fmt.Sprintf("SL trigger placed: %s stop_loss trigger=%.4f size=%.4f", decision.Coin, decision.StopLoss, decision.Size))
		}
	}

	if decision.TakeProfit > 0 {
		if err := om.placeTriggerOrder(ctx, decision.Coin, closeDirBuy, decision.Size, decision.TakeProfit, string(hyperliquid.TakeProfit), true); err != nil {
			_ = db.InsertLog(om.db, "ERROR", fmt.Sprintf("TP trigger order failed for %s: %v", decision.Coin, err))
		} else {
			_ = db.InsertLog(om.db, "INFO", fmt.Sprintf("TP trigger placed: %s take_profit trigger=%.4f size=%.4f", decision.Coin, decision.TakeProfit, decision.Size))
		}
	}
}

// placeTriggerOrder places a native exchange trigger order (SL or TP).
// This ensures positions are protected even if the agent process stops.
// isBuy determines the closing direction: for longs, isBuy=false (sell to close);
// for shorts, isBuy=true (buy to close).
func (om *OrderManager) placeTriggerOrder(ctx context.Context, coin string, isBuy bool, size float64, triggerPx float64, tpsl string, reduceOnly bool) error {
	om.mu.Lock()
	client := om.client
	om.mu.Unlock()

	if client == nil {
		return fmt.Errorf("exchange client not initialized")
	}
	if !client.IsExchangeReady() {
		return fmt.Errorf("exchange not ready: no signing key set")
	}

	orderReq := hyperliquid.CreateOrderRequest{
		Coin:       coin,
		IsBuy:      isBuy,
		Price:      0, // market order when triggered
		Size:       size,
		ReduceOnly: reduceOnly,
		OrderType: hyperliquid.OrderType{
			Trigger: &hyperliquid.TriggerOrderType{
				TriggerPx: triggerPx,
				IsMarket:  true,
				Tpsl:      hyperliquid.Tpsl(tpsl),
			},
		},
	}

	status, err := client.PlaceOrder(ctx, orderReq, nil)
	if err != nil {
		return fmt.Errorf("place trigger order: %w", err)
	}

	// Determine direction for tracking.
	direction := "short"
	if isBuy {
		direction = "long"
	}

	// Determine order type label.
	orderType := "stop_loss"
	if tpsl == "tp" {
		orderType = "take_profit"
	}

	// Track the trigger order.
	if status != nil && status.Resting != nil {
		om.mu.Lock()
		om.activeOrders[status.Resting.Oid] = &config.Order{
			ID:        status.Resting.Oid,
			Coin:      coin,
			Direction: direction,
			Type:      orderType,
			Size:      size,
			Price:     triggerPx,
			Status:    "open",
			CreatedAt: time.Now().UTC().Format(time.RFC3339),
		}
		om.mu.Unlock()
	}

	return nil
}

func (om *OrderManager) recordNewTrade(decision *config.TradeDecision, status *hyperliquid.OrderStatus) {
	direction := "long"
	if decision.Action == "open_short" {
		direction = "short"
	}

	trade := &config.Trade{
		Coin:      decision.Coin,
		Direction: direction,
		Size:      decision.Size,
		Price:     decision.EntryPrice,
		Leverage:  decision.Leverage,
		PnL:       0,
		Status:    "open",
		AIReason:  decision.Reasoning,
		OpenedAt:  time.Now().UTC().Format(time.RFC3339),
	}

	id, err := db.InsertTrade(om.db, trade)
	if err != nil {
		log.Printf("[order_mgr] failed to insert trade: %v", err)
		return
	}
	trade.ID = id
	om.risk.RecordTrade(trade)

	if status != nil && status.Resting != nil {
		order := &config.Order{
			ID:        status.Resting.Oid,
			Coin:      decision.Coin,
			Direction: direction,
			Type:      "limit",
			Size:      decision.Size,
			Price:     decision.EntryPrice,
			Status:    "open",
			CreatedAt: time.Now().UTC().Format(time.RFC3339),
		}
		om.mu.Lock()
		om.activeOrders[status.Resting.Oid] = order
		om.mu.Unlock()
	}
}

// ClosePosition closes an open position on a coin using a market order.
// Any open SL/TP trigger orders for the coin are cancelled first, though the
// exchange will also auto-cancel reduce-only orders when the position is closed.
func (om *OrderManager) ClosePosition(ctx context.Context, coin string) error {
	om.mu.Lock()
	client := om.client
	slippage := om.slippagePct
	om.mu.Unlock()

	if client == nil {
		return fmt.Errorf("exchange client not initialized")
	}
	if !client.IsExchangeReady() {
		return fmt.Errorf("exchange not ready: no signing key set")
	}

	hasPos, pos := om.account.HasPosition(coin)
	if !hasPos || pos == nil {
		return fmt.Errorf("no open position found for %s", coin)
	}

	// Cancel any open orders for this coin (including SL/TP trigger orders).
	om.mu.Lock()
	var ordersToCancel []int64
	for oid, order := range om.activeOrders {
		if order.Coin == coin {
			ordersToCancel = append(ordersToCancel, oid)
		}
	}
	om.mu.Unlock()

	for _, oid := range ordersToCancel {
		if err := om.CancelOrder(ctx, coin, oid); err != nil {
			log.Printf("[order_mgr] failed to cancel order %d for %s before close: %v", oid, coin, err)
		}
	}

	status, err := client.PlaceMarketClose(ctx, coin, nil, slippage, nil, nil)
	if err != nil {
		_ = db.InsertLog(om.db, "ERROR", fmt.Sprintf("market close failed for %s: %v", coin, err))
		return fmt.Errorf("place market close: %w", err)
	}

	_ = status
	_ = db.InsertLog(om.db, "INFO", fmt.Sprintf("position closed: %s direction=%s size=%.4f", coin, pos.Direction, pos.Size))
	return nil
}

// CancelOrder cancels a specific order by coin and order ID.
func (om *OrderManager) CancelOrder(ctx context.Context, coin string, orderID int64) error {
	om.mu.Lock()
	client := om.client
	om.mu.Unlock()

	if client == nil {
		return fmt.Errorf("exchange client not initialized")
	}

	if err := client.CancelOrder(ctx, coin, orderID); err != nil {
		return fmt.Errorf("cancel order %s/%d: %w", coin, orderID, err)
	}

	om.mu.Lock()
	delete(om.activeOrders, orderID)
	om.mu.Unlock()

	_ = db.InsertLog(om.db, "INFO", fmt.Sprintf("order cancelled: %s oid=%d", coin, orderID))
	return nil
}

// GetActiveOrders returns all tracked active orders.
func (om *OrderManager) GetActiveOrders() []*config.Order {
	om.mu.Lock()
	defer om.mu.Unlock()

	result := make([]*config.Order, 0, len(om.activeOrders))
	for _, o := range om.activeOrders {
		cp := *o
		result = append(result, &cp)
	}
	return result
}

// SyncOrders fetches open orders from the exchange and updates local tracking.
// Trigger orders (SL/TP) are preserved with their correct type if previously
// tracked by placeTriggerOrder; orders newly discovered from the exchange are
// recorded as "limit" since the OpenOrder response does not expose trigger type.
func (om *OrderManager) SyncOrders(ctx context.Context) error {
	om.mu.Lock()
	client := om.client
	om.mu.Unlock()

	if client == nil {
		return nil
	}

	addr := client.Address()
	if addr == "" {
		return nil
	}

	openOrders, err := client.GetOpenOrders(ctx, addr)
	if err != nil {
		return fmt.Errorf("sync open orders: %w", err)
	}

	om.mu.Lock()
	defer om.mu.Unlock()

	exchangeOIDs := make(map[int64]bool)
	newActiveOrders := make(map[int64]*config.Order)

	for _, oo := range openOrders {
		exchangeOIDs[oo.Oid] = true
		if existing, ok := om.activeOrders[oo.Oid]; ok {
			// Preserve existing order record (keeps correct Type, e.g. "stop_loss"/"take_profit").
			existing.Status = "open"
			newActiveOrders[oo.Oid] = existing
		} else {
			direction := "long"
			if oo.Side == "A" {
				direction = "short"
			}

			// Detect trigger orders by price=0 (market trigger orders have no limit price).
			// Regular limit orders will have a non-zero LimitPx.
			orderType := "limit"
			price := oo.LimitPx
			if oo.LimitPx == 0 {
				orderType = "trigger"
				price = 0
			}

			newActiveOrders[oo.Oid] = &config.Order{
				ID:        oo.Oid,
				Coin:      oo.Coin,
				Direction: direction,
				Type:      orderType,
				Size:      oo.Size,
				Price:     price,
				Status:    "open",
				CreatedAt: time.UnixMilli(oo.Timestamp).UTC().Format(time.RFC3339),
			}
		}
	}

	for oid := range om.activeOrders {
		if !exchangeOIDs[oid] {
			log.Printf("[order_mgr] order %d no longer on exchange, removing from tracking", oid)
		}
	}

	om.activeOrders = newActiveOrders
	return nil
}

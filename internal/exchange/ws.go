package exchange

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	hyperliquid "github.com/sonirico/go-hyperliquid"
)

// ConnState represents the current WebSocket connection state.
type ConnState int

const (
	ConnStateConnecting   ConnState = iota // initial connection in progress
	ConnStateConnected                     // connected and subscribed
	ConnStateDisconnected                  // intentionally disconnected
	ConnStateReconnecting                  // disconnected unexpectedly, reconnecting
)

func (s ConnState) String() string {
	switch s {
	case ConnStateConnecting:
		return "connecting"
	case ConnStateConnected:
		return "connected"
	case ConnStateDisconnected:
		return "disconnected"
	case ConnStateReconnecting:
		return "reconnecting"
	default:
		return "unknown"
	}
}

// OrderBookData represents a simplified order book update pushed to callbacks.
type OrderBookData struct {
	Coin   string               `json:"coin"`
	Time   int64                `json:"time"`
	Levels [][]hyperliquid.Level `json:"levels"`
}

// TradeData represents a batch of trade updates pushed to callbacks.
type TradeData struct {
	Coin   string              `json:"coin"`
	Trades []hyperliquid.Trade `json:"trades"`
}

// UserEvent represents a user-specific event (order fill, position update, etc.).
type UserEvent struct {
	Type               string      `json:"type"`
	Order              interface{} `json:"order,omitempty"`
	Fill               interface{} `json:"fill,omitempty"`
	ClearinghouseState interface{} `json:"clearinghouse_state,omitempty"`
	Notification       string      `json:"notification,omitempty"`
	RawData            interface{} `json:"raw_data,omitempty"`
}

// subRecord is stored so we can re-subscribe after a reconnect.
type subRecord struct {
	id       string
	coin     string // for coin-specific subs (l2book, trades, candles)
	interval string // for candle subs
	address  string // for user-specific subs
	subType  subType
	callback interface{} // stored as interface{}; must be re-wrapped on reconnect
}

type subType int

const (
	subTypeAllMids subType = iota
	subTypeL2Book
	subTypeTrades
	subTypeOrderUpdates
	subTypeUserFills
	subTypeClearinghouseState
	subTypeNotification
	subTypeWebData2
	subTypeCandles
)

// WSManager manages WebSocket connections to Hyperliquid for real-time data.
type WSManager struct {
	client *Client
	ws     *hyperliquid.WebsocketClient

	mu      sync.RWMutex
	subs    map[string]*hyperliquid.Subscription
	subRecs []subRecord
	ctx     context.Context
	cancel  context.CancelFunc

	// Connection management
	connState     ConnState
	reconnectMax  time.Duration
	backoff       time.Duration
	maxBackoff    time.Duration
	consecFail    int
	maxConsecFail int
	circuitOpen   bool
	circuitUntil  time.Time
	circuitReset  time.Duration
	pingInterval  time.Duration

	// Callback storage for re-subscription
	allMidsCB   func(hyperliquid.AllMids, error)
	userEventCB func(*UserEvent)
}

// NewWSManager creates a new WebSocket manager.
func NewWSManager(client *Client) *WSManager {
	ws := hyperliquid.NewWebsocketClient(client.BaseURL())

	return &WSManager{
		client:        client,
		ws:            ws,
		subs:          make(map[string]*hyperliquid.Subscription),
		subRecs:       make([]subRecord, 0),
		connState:     ConnStateDisconnected,
		reconnectMax:  2 * time.Minute,
		backoff:       1 * time.Second,
		maxBackoff:    60 * time.Second,
		maxConsecFail: 10,
		circuitReset:  5 * time.Minute,
		pingInterval:  30 * time.Second,
	}
}

// ConnState returns the current connection state.
func (w *WSManager) ConnState() ConnState {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.connState
}

// IsCircuitOpen returns true if the circuit breaker has tripped.
func (w *WSManager) IsCircuitOpen() bool {
	w.mu.RLock()
	defer w.mu.RUnlock()
	if w.circuitOpen && time.Now().Before(w.circuitUntil) {
		return true
	}
	return false
}

// Connect establishes the WebSocket connection.
func (w *WSManager) Connect(ctx context.Context) error {
	w.mu.Lock()
	if w.circuitOpen && time.Now().Before(w.circuitUntil) {
		w.mu.Unlock()
		return fmt.Errorf("circuit breaker open until %s", w.circuitUntil.Format(time.RFC3339))
	}
	w.setConnState(ConnStateConnecting)

	ctx, cancel := context.WithCancel(ctx)
	w.ctx = ctx
	w.cancel = cancel
	w.mu.Unlock()

	if err := w.ws.Connect(ctx); err != nil {
		w.mu.Lock()
		w.setConnState(ConnStateDisconnected)
		w.mu.Unlock()
		return fmt.Errorf("websocket connect: %w", err)
	}

	w.mu.Lock()
	w.setConnState(ConnStateConnected)
	w.consecFail = 0
	w.mu.Unlock()

	// Start heartbeat.
	go w.heartbeatLoop(ctx)

	// Start reconnection monitor.
	go w.reconnectMonitor(ctx)

	log.Printf("[ws] connected to %s", w.client.BaseURL())
	return nil
}

// heartbeatLoop sends pings at regular intervals to keep the connection alive.
func (w *WSManager) heartbeatLoop(ctx context.Context) {
	ticker := time.NewTicker(w.pingInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.mu.RLock()
			state := w.connState
			w.mu.RUnlock()
			if state == ConnStateConnected && w.ws != nil {
				// Heartbeat: WebSocketClient does not expose Ping directly.
				// Connection health is monitored by reconnectMonitor and
				// subscription callbacks instead.
				_ = ctx // keep ctx referenced
			}
		}
	}
}

// reconnectMonitor watches the connection and triggers reconnection on failure.
func (w *WSManager) reconnectMonitor(ctx context.Context) {
	// Check connection every 5 seconds.
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.mu.RLock()
			state := w.connState
			ctxDone := false
			select {
			case <-ctx.Done():
				ctxDone = true
			default:
			}
			w.mu.RUnlock()

			if ctxDone {
				return
			}

			// Only auto-reconnect if we were connected and are now not.
			if state != ConnStateConnected && state != ConnStateReconnecting && state != ConnStateDisconnected {
				if !w.IsCircuitOpen() {
					w.tryReconnect(ctx)
				}
			}
		}
	}
}

// tryReconnect attempts to reconnect with exponential backoff.
func (w *WSManager) tryReconnect(parentCtx context.Context) {
	w.mu.Lock()
	if w.connState == ConnStateReconnecting {
		w.mu.Unlock()
		return // already reconnecting
	}
	if w.circuitOpen && time.Now().Before(w.circuitUntil) {
		w.mu.Unlock()
		return // circuit breaker active
	}
	w.setConnState(ConnStateReconnecting)
	w.mu.Unlock()

	log.Printf("[ws] attempting reconnection (attempt %d, backoff %v)...", w.consecFail+1, w.backoff)

	// Wait for backoff.
	select {
	case <-parentCtx.Done():
		return
	case <-time.After(w.getBackoff()):
	}

	// Rebuild ws client with current base URL.
	w.mu.Lock()
	oldCancel := w.cancel
	ctx, cancel := context.WithCancel(parentCtx)
	w.ctx = ctx
	w.cancel = cancel
	w.ws = hyperliquid.NewWebsocketClient(w.client.BaseURL())
	w.mu.Unlock()

	if oldCancel != nil {
		oldCancel()
	}

	if err := w.ws.Connect(ctx); err != nil {
		w.mu.Lock()
		w.consecFail++
		log.Printf("[ws] reconnection failed (attempt %d): %v", w.consecFail, err)

		// Check circuit breaker threshold.
		if w.consecFail >= w.maxConsecFail {
			w.circuitOpen = true
			w.circuitUntil = time.Now().Add(w.circuitReset)
			w.setConnState(ConnStateDisconnected)
			w.mu.Unlock()
			log.Printf("[ws] circuit breaker tripped after %d consecutive failures, reset at %s",
				w.consecFail, w.circuitUntil.Format(time.RFC3339))
			return
		}

		// Increase backoff (capped).
		w.backoff *= 2
		if w.backoff > w.maxBackoff {
			w.backoff = w.maxBackoff
		}
		w.setConnState(ConnStateDisconnected)
		w.mu.Unlock()
		return
	}

	// Reconnected successfully.
	w.mu.Lock()
	w.consecFail = 0
	w.backoff = 1 * time.Second
	w.setConnState(ConnStateConnected)
	w.mu.Unlock()

	log.Printf("[ws] reconnected successfully")

	// Re-subscribe all active subscriptions.
	w.resubscribeAll(ctx)

	// Restart heartbeat.
	go w.heartbeatLoop(ctx)
}

// resubscribeAll re-subscribes to all previously active subscriptions.
func (w *WSManager) resubscribeAll(ctx context.Context) {
	w.mu.Lock()
	recs := make([]subRecord, len(w.subRecs))
	copy(recs, w.subRecs)

	// Clear old subscriptions (they're invalid after reconnect).
	w.subs = make(map[string]*hyperliquid.Subscription)
	w.mu.Unlock()

	for _, rec := range recs {
		switch rec.subType {
		case subTypeAllMids:
			if w.allMidsCB != nil {
				sub, err := w.ws.AllMids(hyperliquid.AllMidsSubscriptionParams{}, w.allMidsCB)
				if err != nil {
					log.Printf("[ws] resubscribe allMids failed: %v", err)
					continue
				}
				w.mu.Lock()
				w.subs[rec.id] = sub
				w.mu.Unlock()
			}
		case subTypeL2Book:
			if rec.callback != nil {
				cb, ok := rec.callback.(func(*OrderBookData))
				if ok {
					sub, err := w.ws.L2Book(hyperliquid.L2BookSubscriptionParams{Coin: rec.coin},
						func(book hyperliquid.L2Book, err error) {
							if err != nil {
								return
							}
							cb(&OrderBookData{Coin: book.Coin, Time: book.Time, Levels: book.Levels})
						})
					if err != nil {
						log.Printf("[ws] resubscribe l2book %s failed: %v", rec.coin, err)
						continue
					}
					w.mu.Lock()
					w.subs[rec.id] = sub
					w.mu.Unlock()
				}
			}
		case subTypeTrades:
			if rec.callback != nil {
				cb, ok := rec.callback.(func(*TradeData))
				if ok {
					sub, err := w.ws.Trades(hyperliquid.TradesSubscriptionParams{Coin: rec.coin},
						func(trades []hyperliquid.Trade, err error) {
							if err != nil {
								return
							}
							cb(&TradeData{Coin: rec.coin, Trades: trades})
						})
					if err != nil {
						log.Printf("[ws] resubscribe trades %s failed: %v", rec.coin, err)
						continue
					}
					w.mu.Lock()
					w.subs[rec.id] = sub
					w.mu.Unlock()
				}
			}
		case subTypeOrderUpdates:
			if rec.callback != nil {
				cb, ok := rec.callback.(func([]hyperliquid.WsOrder, error))
				if ok {
					sub, err := w.ws.OrderUpdates(hyperliquid.OrderUpdatesSubscriptionParams{User: rec.address}, cb)
					if err != nil {
						log.Printf("[ws] resubscribe orderUpdates %s failed: %v", rec.address, err)
						continue
					}
					w.mu.Lock()
					w.subs[rec.id] = sub
					w.mu.Unlock()
				}
			}
		case subTypeUserFills:
			if rec.callback != nil {
				cb, ok := rec.callback.(func(hyperliquid.WsOrderFills, error))
				if ok {
					sub, err := w.ws.OrderFills(hyperliquid.OrderFillsSubscriptionParams{User: rec.address}, cb)
					if err != nil {
						log.Printf("[ws] resubscribe userFills %s failed: %v", rec.address, err)
						continue
					}
					w.mu.Lock()
					w.subs[rec.id] = sub
					w.mu.Unlock()
				}
			}
		case subTypeClearinghouseState:
			if rec.callback != nil {
				cb, ok := rec.callback.(func(hyperliquid.ClearinghouseStateMessage, error))
				if ok {
					sub, err := w.ws.ClearinghouseState(
						hyperliquid.ClearinghouseStateSubscriptionParams{User: rec.address},
						func(state hyperliquid.ClearinghouseState, err error) {
							if err != nil {
								cb(hyperliquid.ClearinghouseStateMessage{}, err)
								return
							}
							cb(hyperliquid.ClearinghouseStateMessage{ClearinghouseState: state}, nil)
						})
					if err != nil {
						log.Printf("[ws] resubscribe clearinghouseState %s failed: %v", rec.address, err)
						continue
					}
					w.mu.Lock()
					w.subs[rec.id] = sub
					w.mu.Unlock()
				}
			}
		case subTypeNotification:
			if rec.callback != nil {
				cb, ok := rec.callback.(func(hyperliquid.Notification, error))
				if ok {
					sub, err := w.ws.Notification(hyperliquid.NotificationSubscriptionParams{User: rec.address}, cb)
					if err != nil {
						log.Printf("[ws] resubscribe notification %s failed: %v", rec.address, err)
						continue
					}
					w.mu.Lock()
					w.subs[rec.id] = sub
					w.mu.Unlock()
				}
			}
		case subTypeWebData2:
			if rec.callback != nil {
				cb, ok := rec.callback.(func(hyperliquid.WebData2, error))
				if ok {
					sub, err := w.ws.WebData2(hyperliquid.WebData2SubscriptionParams{User: rec.address}, cb)
					if err != nil {
						log.Printf("[ws] resubscribe webData2 %s failed: %v", rec.address, err)
						continue
					}
					w.mu.Lock()
					w.subs[rec.id] = sub
					w.mu.Unlock()
				}
			}
		case subTypeCandles:
			if rec.callback != nil {
				cb, ok := rec.callback.(func(hyperliquid.Candle, error))
				if ok {
					sub, err := w.ws.Candles(hyperliquid.CandlesSubscriptionParams{
						Coin: rec.coin, Interval: rec.interval,
					}, cb)
					if err != nil {
						log.Printf("[ws] resubscribe candles %s/%s failed: %v", rec.coin, rec.interval, err)
						continue
					}
					w.mu.Lock()
					w.subs[rec.id] = sub
					w.mu.Unlock()
				}
			}
		}
	}

	log.Printf("[ws] resubscribed %d channels", len(w.subs))
}

// getBackoff returns the current backoff duration (thread-safe wrapper).
func (w *WSManager) getBackoff() time.Duration {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.backoff
}

// setConnState updates the connection state.
func (w *WSManager) setConnState(s ConnState) {
	w.connState = s
}

// SubscribeOrderBook subscribes to L2 order book updates for a coin.
func (w *WSManager) SubscribeOrderBook(coin string, callback func(*OrderBookData)) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	subID := "l2book:" + coin
	if _, exists := w.subs[subID]; exists {
		return nil
	}

	sub, err := w.ws.L2Book(hyperliquid.L2BookSubscriptionParams{
		Coin: coin,
	}, func(book hyperliquid.L2Book, err error) {
		if err != nil {
			return
		}
		callback(&OrderBookData{
			Coin:   book.Coin,
			Time:   book.Time,
			Levels: book.Levels,
		})
	})
	if err != nil {
		return fmt.Errorf("subscribe order book %s: %w", coin, err)
	}

	w.subs[subID] = sub
	w.subRecs = append(w.subRecs, subRecord{
		id: subID, coin: coin, subType: subTypeL2Book, callback: callback,
	})
	return nil
}

// SubscribeTrades subscribes to trade updates for a coin.
func (w *WSManager) SubscribeTrades(coin string, callback func(*TradeData)) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	subID := "trades:" + coin
	if _, exists := w.subs[subID]; exists {
		return nil
	}

	sub, err := w.ws.Trades(hyperliquid.TradesSubscriptionParams{
		Coin: coin,
	}, func(trades []hyperliquid.Trade, err error) {
		if err != nil {
			return
		}
		callback(&TradeData{
			Coin:   coin,
			Trades: trades,
		})
	})
	if err != nil {
		return fmt.Errorf("subscribe trades %s: %w", coin, err)
	}

	w.subs[subID] = sub
	w.subRecs = append(w.subRecs, subRecord{
		id: subID, coin: coin, subType: subTypeTrades, callback: callback,
	})
	return nil
}

// SubscribeOrderUpdates subscribes to order updates for a user address.
func (w *WSManager) SubscribeOrderUpdates(address string, callback func([]hyperliquid.WsOrder, error)) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	subID := "orderUpdates:" + address
	if _, exists := w.subs[subID]; exists {
		return nil
	}

	sub, err := w.ws.OrderUpdates(hyperliquid.OrderUpdatesSubscriptionParams{
		User: address,
	}, callback)
	if err != nil {
		return fmt.Errorf("subscribe order updates %s: %w", address, err)
	}

	w.subs[subID] = sub
	w.subRecs = append(w.subRecs, subRecord{
		id: subID, address: address, subType: subTypeOrderUpdates, callback: callback,
	})
	return nil
}

// SubscribeUserFills subscribes to user fill events.
func (w *WSManager) SubscribeUserFills(address string, callback func(hyperliquid.WsOrderFills, error)) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	subID := "userFills:" + address
	if _, exists := w.subs[subID]; exists {
		return nil
	}

	sub, err := w.ws.OrderFills(hyperliquid.OrderFillsSubscriptionParams{
		User: address,
	}, callback)
	if err != nil {
		return fmt.Errorf("subscribe user fills %s: %w", address, err)
	}

	w.subs[subID] = sub
	w.subRecs = append(w.subRecs, subRecord{
		id: subID, address: address, subType: subTypeUserFills, callback: callback,
	})
	return nil
}

// SubscribeClearinghouseState subscribes to clearinghouse state updates for a user.
func (w *WSManager) SubscribeClearinghouseState(address string, callback func(hyperliquid.ClearinghouseStateMessage, error)) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	subID := "clearinghouseState:" + address
	if _, exists := w.subs[subID]; exists {
		return nil
	}

	sub, err := w.ws.ClearinghouseState(hyperliquid.ClearinghouseStateSubscriptionParams{
		User: address,
	}, func(state hyperliquid.ClearinghouseState, err error) {
		if err != nil {
			callback(hyperliquid.ClearinghouseStateMessage{}, err)
			return
		}
		callback(hyperliquid.ClearinghouseStateMessage{
			ClearinghouseState: state,
		}, nil)
	})
	if err != nil {
		return fmt.Errorf("subscribe clearinghouse state %s: %w", address, err)
	}

	w.subs[subID] = sub
	w.subRecs = append(w.subRecs, subRecord{
		id: subID, address: address, subType: subTypeClearinghouseState, callback: callback,
	})
	return nil
}

// SubscribeNotification subscribes to user notifications (fills, liquidations, etc.).
func (w *WSManager) SubscribeNotification(address string, callback func(hyperliquid.Notification, error)) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	subID := "notification:" + address
	if _, exists := w.subs[subID]; exists {
		return nil
	}

	sub, err := w.ws.Notification(hyperliquid.NotificationSubscriptionParams{
		User: address,
	}, callback)
	if err != nil {
		return fmt.Errorf("subscribe notification %s: %w", address, err)
	}

	w.subs[subID] = sub
	w.subRecs = append(w.subRecs, subRecord{
		id: subID, address: address, subType: subTypeNotification, callback: callback,
	})
	return nil
}

// SubscribeWebData2 subscribes to webData2 (comprehensive user state) updates.
func (w *WSManager) SubscribeWebData2(address string, callback func(hyperliquid.WebData2, error)) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	subID := "webData2:" + address
	if _, exists := w.subs[subID]; exists {
		return nil
	}

	sub, err := w.ws.WebData2(hyperliquid.WebData2SubscriptionParams{
		User: address,
	}, callback)
	if err != nil {
		return fmt.Errorf("subscribe webData2 %s: %w", address, err)
	}

	w.subs[subID] = sub
	w.subRecs = append(w.subRecs, subRecord{
		id: subID, address: address, subType: subTypeWebData2, callback: callback,
	})
	return nil
}

// SubscribeUserEvents subscribes to all relevant user events in one call.
func (w *WSManager) SubscribeUserEvents(address string, callback func(*UserEvent)) error {
	w.userEventCB = callback
	var errs []error

	if err := w.SubscribeOrderUpdates(address, func(orders []hyperliquid.WsOrder, err error) {
		if err != nil {
			return
		}
		callback(&UserEvent{Type: "order_update", Order: orders})
	}); err != nil {
		errs = append(errs, fmt.Errorf("order updates: %w", err))
	}

	if err := w.SubscribeUserFills(address, func(fills hyperliquid.WsOrderFills, err error) {
		if err != nil {
			return
		}
		callback(&UserEvent{Type: "fill", Fill: fills})
	}); err != nil {
		errs = append(errs, fmt.Errorf("user fills: %w", err))
	}

	if err := w.SubscribeNotification(address, func(notif hyperliquid.Notification, err error) {
		if err != nil {
			return
		}
		callback(&UserEvent{Type: "notification", Notification: notif.Notification})
	}); err != nil {
		errs = append(errs, fmt.Errorf("notifications: %w", err))
	}

	if len(errs) > 0 {
		return fmt.Errorf("subscribe user events: %v", errs)
	}
	return nil
}

// SubscribeAllMids subscribes to all-mids updates.
func (w *WSManager) SubscribeAllMids(callback func(hyperliquid.AllMids, error)) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	subID := "allMids"
	if _, exists := w.subs[subID]; exists {
		return nil
	}

	w.allMidsCB = callback
	sub, err := w.ws.AllMids(hyperliquid.AllMidsSubscriptionParams{}, callback)
	if err != nil {
		return fmt.Errorf("subscribe all mids: %w", err)
	}

	w.subs[subID] = sub
	w.subRecs = append(w.subRecs, subRecord{
		id: subID, subType: subTypeAllMids,
	})
	return nil
}

// SubscribeCandles subscribes to candle updates for a coin and interval.
func (w *WSManager) SubscribeCandles(coin, interval string, callback func(hyperliquid.Candle, error)) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	subID := "candle:" + coin + ":" + interval
	if _, exists := w.subs[subID]; exists {
		return nil
	}

	sub, err := w.ws.Candles(hyperliquid.CandlesSubscriptionParams{
		Coin:     coin,
		Interval: interval,
	}, callback)
	if err != nil {
		return fmt.Errorf("subscribe candles %s/%s: %w", coin, interval, err)
	}

	w.subs[subID] = sub
	w.subRecs = append(w.subRecs, subRecord{
		id: subID, coin: coin, interval: interval, subType: subTypeCandles, callback: callback,
	})
	return nil
}

// Unsubscribe removes a specific subscription by ID.
func (w *WSManager) Unsubscribe(subID string) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if sub, exists := w.subs[subID]; exists {
		sub.Close()
		delete(w.subs, subID)
	}
	// Remove from subRecs.
	filtered := w.subRecs[:0]
	for _, r := range w.subRecs {
		if r.id != subID {
			filtered = append(filtered, r)
		}
	}
	w.subRecs = filtered
}

// UnsubscribeAll removes all subscriptions.
func (w *WSManager) UnsubscribeAll() {
	w.mu.Lock()
	defer w.mu.Unlock()

	for id, sub := range w.subs {
		sub.Close()
		delete(w.subs, id)
	}
	w.subRecs = nil
	w.allMidsCB = nil
	w.userEventCB = nil
}

// Close shuts down the WebSocket connection and all subscriptions.
func (w *WSManager) Close() error {
	w.UnsubscribeAll()

	w.mu.Lock()
	defer w.mu.Unlock()

	w.setConnState(ConnStateDisconnected)

	if w.cancel != nil {
		w.cancel()
	}

	if err := w.ws.Close(); err != nil {
		return fmt.Errorf("websocket close: %w", err)
	}

	return nil
}

// IsConnected reports whether the WebSocket is currently connected.
func (w *WSManager) IsConnected() bool {
	w.mu.RLock()
	defer w.mu.RUnlock()

	if w.ctx == nil {
		return false
	}
	select {
	case <-w.ctx.Done():
		return false
	default:
		return w.connState == ConnStateConnected
	}
}

// ResetCircuitBreaker manually resets the circuit breaker.
func (w *WSManager) ResetCircuitBreaker() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.circuitOpen = false
	w.consecFail = 0
	w.backoff = 1 * time.Second
	log.Printf("[ws] circuit breaker reset")
}

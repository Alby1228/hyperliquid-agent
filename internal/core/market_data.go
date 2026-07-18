package core

import (
	"context"
	"database/sql"
	"log"
	"strconv"
	"sync"
	"time"

	hyperliquid "github.com/sonirico/go-hyperliquid"

	"hyperliquid-agent/internal/agents"
	"hyperliquid-agent/internal/config"
	"hyperliquid-agent/internal/db"
	"hyperliquid-agent/internal/exchange"
)

// CoinMeta holds per-coin metadata from the Hyperliquid meta endpoint
// enriched with local tracking data.
type CoinMeta struct {
	Name        string
	SzDecimals  int
	MaxLeverage int
	IsDelisted  bool
	FirstSeenAt int64 // unix timestamp, from DB coin_listing_history
}

// MarketDataService polls the Hyperliquid REST API and WebSocket and caches the latest market data.
type MarketDataService struct {
	client         *exchange.Client
	wsManager      *exchange.WSManager
	db             *sql.DB
	mu             sync.RWMutex
	latestSnapshot *config.MarketSnapshot
	allMids        map[string]string
	metaUniverse   []CoinMeta
	lastMetaUpdate time.Time
	stopCh         chan struct{}
	wsConnected    bool
	candles        map[string][]agents.CandleData
}

// NewMarketDataService creates a new MarketDataService.
func NewMarketDataService(client *exchange.Client, db *sql.DB) *MarketDataService {
	return &MarketDataService{
		client:  client,
		db:      db,
		allMids: make(map[string]string),
		candles: make(map[string][]agents.CandleData),
		stopCh:  make(chan struct{}),
	}
}

// SetWSManager sets the WebSocket manager for real-time updates.
func (s *MarketDataService) SetWSManager(ws *exchange.WSManager) {
	s.wsManager = ws
}

// Start begins polling market data and connects WebSocket for real-time updates.
// - WebSocket allMids provides real-time price updates.
// - REST polling is the fallback every 30s (instead of 10s since WS is primary).
// - Meta is refreshed every 5 minutes.
func (s *MarketDataService) Start(ctx context.Context, refreshInterval time.Duration) {
	if refreshInterval <= 0 {
		refreshInterval = 30 * time.Second // REST fallback interval
	}

	// Initial fetch immediately.
	s.refreshAll(ctx)

	// Connect WebSocket for real-time updates.
	s.connectWebSocket(ctx)

	midTicker := time.NewTicker(refreshInterval)
	metaTicker := time.NewTicker(5 * time.Minute)

	go func() {
		defer midTicker.Stop()
		defer metaTicker.Stop()

		for {
			select {
			case <-s.stopCh:
				return
			case <-midTicker.C:
				if err := s.refreshMids(ctx); err != nil {
					log.Printf("[market_data] refresh mids error: %v", err)
				}
			case <-metaTicker.C:
				if err := s.refreshMeta(ctx); err != nil {
					log.Printf("[market_data] refresh meta error: %v", err)
				}
				// After meta refresh, rebuild the snapshot.
				s.rebuildSnapshot(ctx)
			}
		}
	}()
}

// connectWebSocket establishes the WS connection and subscribes to allMids.
func (s *MarketDataService) connectWebSocket(ctx context.Context) {
	if s.wsManager == nil {
		log.Printf("[market_data] no WS manager configured, using REST-only")
		return
	}

	// Check circuit breaker before connecting.
	if s.wsManager.IsCircuitOpen() {
		log.Printf("[market_data] WS circuit breaker open, using REST-only")
		return
	}

	if err := s.wsManager.Connect(ctx); err != nil {
		log.Printf("[market_data] WS connect failed (non-fatal, using REST): %v", err)
		return
	}

	// Subscribe to allMids on WebSocket.
	if err := s.wsManager.SubscribeAllMids(func(mids hyperliquid.AllMids, err error) {
		if err != nil {
			log.Printf("[market_data] WS allMids error: %v", err)
			return
		}
		s.handleWSAllMidsUpdate(mids)
	}); err != nil {
		log.Printf("[market_data] WS subscribe allMids failed: %v", err)
		return
	}

	s.mu.Lock()
	s.wsConnected = true
	s.mu.Unlock()

	log.Printf("[market_data] WebSocket connected, receiving real-time updates")
}

// handleWSAllMidsUpdate processes an allMids WebSocket update.
func (s *MarketDataService) handleWSAllMidsUpdate(mids hyperliquid.AllMids) {
	s.mu.Lock()
	// allMids is a map[string]string in the hyperliquid package
	if midsMap, ok := interface{}(mids).(map[string]string); ok {
		s.allMids = midsMap
		s.updatePricesFromMids(midsMap)
	} else {
		s.mu.Unlock()
		return
	}
	s.mu.Unlock()
}

// WatchCoinOrderBook subscribes to order book updates for a coin via WebSocket.
func (s *MarketDataService) WatchCoinOrderBook(coin string) {
	if s.wsManager == nil || !s.wsConnected {
		return
	}

	if err := s.wsManager.SubscribeOrderBook(coin, func(data *exchange.OrderBookData) {
		// Order book updates are stored locally; they don't need snapshot update
		// but could trigger liquidity-based decisions in the future.
	}); err != nil {
		log.Printf("[market_data] subscribe order book %s: %v", coin, err)
	}
}

// WatchCoins subscribes to order book updates for a list of top-N coins.
func (s *MarketDataService) WatchCoins(coins []string) {
	if s.wsManager == nil || !s.wsConnected {
		return
	}
	for _, coin := range coins {
		s.WatchCoinOrderBook(coin)
	}
}

// SubscribeCoinCandles preloads historical 1h candles from the REST API
// and subscribes to live candle updates via WebSocket for the given coin.
func (s *MarketDataService) SubscribeCoinCandles(coin string) {
	// Preload up to 200 historical 1h candles from REST so indicators
	// have data immediately instead of waiting hours for WS to fill.
	ctx := context.Background()
	endTime := time.Now().Unix()
	startTime := endTime - 200*3600 // 200 hours back

	restCandles, err := s.client.GetCandles(ctx, coin, "1h", startTime, endTime)
	if err != nil {
		log.Printf("[market_data] preload candles %s: %v", coin, err)
	} else if len(restCandles) > 0 {
		cd := make([]agents.CandleData, 0, len(restCandles))
		for _, c := range restCandles {
			cd = append(cd, candleFromHyperliquid(c))
		}
		s.mu.Lock()
		s.candles[coin] = cd
		s.mu.Unlock()
		log.Printf("[market_data] preloaded %d candles for %s", len(cd), coin)
	}

	// Subscribe to live candle updates via WebSocket.
	if s.wsManager == nil || !s.wsConnected {
		return
	}

	if err := s.wsManager.SubscribeCandles(coin, "1h", func(c hyperliquid.Candle, err error) {
		if err != nil {
			log.Printf("[market_data] candle WS error for %s: %v", coin, err)
			return
		}
		s.handleCandleUpdate(coin, c)
	}); err != nil {
		log.Printf("[market_data] subscribe candles %s: %v", coin, err)
	}
}

// handleCandleUpdate appends a live candle from WebSocket to the cache.
func (s *MarketDataService) handleCandleUpdate(coin string, c hyperliquid.Candle) {
	cd := candleFromHyperliquid(c)

	s.mu.Lock()
	defer s.mu.Unlock()

	existing := s.candles[coin]

	// Replace the last candle if it has the same open time (live update
	// for the current forming candle), otherwise append a new one.
	if len(existing) > 0 && existing[len(existing)-1].Time == cd.Time {
		existing[len(existing)-1] = cd
	} else {
		existing = append(existing, cd)
	}

	// Prune to keep at most 200 candles per symbol.
	if len(existing) > 200 {
		existing = existing[len(existing)-200:]
	}

	s.candles[coin] = existing
}

// GetCandles returns a copy of the cached candles for a coin (thread-safe).
// Returns nil if no candles have been collected yet.
func (s *MarketDataService) GetCandles(coin string) []agents.CandleData {
	s.mu.RLock()
	defer s.mu.RUnlock()

	candles := s.candles[coin]
	if len(candles) == 0 {
		return nil
	}

	cp := make([]agents.CandleData, len(candles))
	copy(cp, candles)
	return cp
}

// WatchCoinCandles subscribes to candle updates for a list of coins.
// Coins that already have candle data are skipped.
func (s *MarketDataService) WatchCoinCandles(coins []string) {
	for _, coin := range coins {
		// Skip if we already have candles for this coin.
		if len(s.GetCandles(coin)) > 0 {
			continue
		}
		s.SubscribeCoinCandles(coin)
	}
}

// candleFromHyperliquid converts a hyperliquid.Candle (string OHLCV fields)
// to an agents.CandleData (float64 fields, Time in unix seconds).
func candleFromHyperliquid(c hyperliquid.Candle) agents.CandleData {
	open, _ := strconv.ParseFloat(c.Open, 64)
	high, _ := strconv.ParseFloat(c.High, 64)
	low, _ := strconv.ParseFloat(c.Low, 64)
	close, _ := strconv.ParseFloat(c.Close, 64)
	volume, _ := strconv.ParseFloat(c.Volume, 64)

	return agents.CandleData{
		Time:   c.TimeOpen / 1000, // millis -> unix seconds
		Open:   open,
		High:   high,
		Low:    low,
		Close:  close,
		Volume: volume,
	}
}

// SubscribeUserEvents subscribes to order/fill updates for a wallet address.
func (s *MarketDataService) SubscribeUserEvents(address string, callback func(*exchange.UserEvent)) error {
	if s.wsManager == nil {
		return nil
	}
	return s.wsManager.SubscribeUserEvents(address, callback)
}

// IsWSConnected returns whether the WebSocket is connected.
func (s *MarketDataService) IsWSConnected() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.wsConnected
}

// Stop signals the polling goroutine to stop and disconnects WS.
func (s *MarketDataService) Stop() {
	select {
	case <-s.stopCh:
		// Already closed.
	default:
		close(s.stopCh)
	}

	// Disconnect WebSocket.
	if s.wsManager != nil {
		s.wsManager.Close()
		s.mu.Lock()
		s.wsConnected = false
		s.mu.Unlock()
	}
}

// GetSnapshot returns the latest cached market snapshot.
func (s *MarketDataService) GetSnapshot() *config.MarketSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.latestSnapshot == nil {
		return &config.MarketSnapshot{Coins: make(map[string]config.CoinData)}
	}
	// Return a copy to avoid races.
	cp := &config.MarketSnapshot{Coins: make(map[string]config.CoinData, len(s.latestSnapshot.Coins))}
	for k, v := range s.latestSnapshot.Coins {
		cp.Coins[k] = v
	}
	return cp
}

// GetAllMids returns the latest cached mid prices.
func (s *MarketDataService) GetAllMids() map[string]string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cp := make(map[string]string, len(s.allMids))
	for k, v := range s.allMids {
		cp[k] = v
	}
	return cp
}

// GetCoinMeta returns metadata for a coin.
func (s *MarketDataService) GetCoinMeta(coin string) (CoinMeta, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, m := range s.metaUniverse {
		if m.Name == coin {
			return m, true
		}
	}
	return CoinMeta{}, false
}

// GetMetaUniverse returns a copy of the full meta universe.
func (s *MarketDataService) GetMetaUniverse() map[string]CoinMeta {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make(map[string]CoinMeta, len(s.metaUniverse))
	for _, m := range s.metaUniverse {
		result[m.Name] = m
	}
	return result
}

// refreshAll performs an initial fetch of all data.
func (s *MarketDataService) refreshAll(ctx context.Context) {
	if err := s.refreshMeta(ctx); err != nil {
		log.Printf("[market_data] initial meta refresh error: %v", err)
	}
	if err := s.refreshMids(ctx); err != nil {
		log.Printf("[market_data] initial mids refresh error: %v", err)
	}
	s.rebuildSnapshot(ctx)
}

// refreshMeta fetches meta, compares with the previous universe to detect newly listed
// coins, and records first_seen_at in the database.
func (s *MarketDataService) refreshMeta(ctx context.Context) error {
	meta, err := s.client.GetMeta(ctx)
	if err != nil {
		return err
	}

	// Also fetch asset contexts so we have full data.
	mac, err := s.client.GetMetaAndAssetCtxs(ctx)
	if err != nil {
		log.Printf("[market_data] get asset ctxs error (non-fatal): %v", err)
	}

	now := time.Now().Unix()

	newUniverse := make([]CoinMeta, 0, len(meta.Universe))

	for _, asset := range meta.Universe {
		cm := CoinMeta{
			Name:        asset.Name,
			SzDecimals:  asset.SzDecimals,
			MaxLeverage: asset.MaxLeverage,
			IsDelisted:  asset.IsDelisted,
		}

		// Try to get first_seen_at from DB.
		if ts, found, _ := db.GetCoinFirstSeenAt(s.db, asset.Name); found {
			cm.FirstSeenAt = ts
		} else {
			// Newly detected coin -- record it.
			cm.FirstSeenAt = now
			if err := db.RecordCoinListing(s.db, asset.Name, now); err != nil {
				log.Printf("[market_data] failed to record coin listing for %s: %v", asset.Name, err)
			}
		}

		newUniverse = append(newUniverse, cm)
	}

	s.mu.Lock()
	s.metaUniverse = newUniverse
	s.lastMetaUpdate = time.Now()
	s.mu.Unlock()

	// Build or update snapshot with meta+ctx data.
	if len(mac) > 0 {
		s.rebuildSnapshotFromData(meta, mac)
	}

	log.Printf("[market_data] meta refreshed: %d coins", len(newUniverse))
	return nil
}

// refreshMids fetches allMids and updates the cached snapshot with latest prices.
func (s *MarketDataService) refreshMids(ctx context.Context) error {
	mids, err := s.client.GetAllMids(ctx)
	if err != nil {
		return err
	}

	s.mu.Lock()
	s.allMids = mids
	s.mu.Unlock()

	// Update coin data with latest mids.
	s.updatePricesFromMids(mids)

	return nil
}

// rebuildSnapshot rebuilds the MarketSnapshot from meta + asset contexts + mids.
func (s *MarketDataService) rebuildSnapshot(ctx context.Context) {
	meta, err := s.client.GetMeta(ctx)
	if err != nil {
		log.Printf("[market_data] rebuild meta error: %v", err)
		return
	}

	mac, err := s.client.GetMetaAndAssetCtxs(ctx)
	if err != nil {
		log.Printf("[market_data] rebuild asset ctxs error: %v", err)
		return
	}

	s.rebuildSnapshotFromData(meta, mac)
}

// rebuildSnapshotFromData merges meta and asset contexts into the cached snapshot.
func (s *MarketDataService) rebuildSnapshotFromData(meta *hyperliquid.Meta, mac []hyperliquid.AssetCtx) {
	s.mu.Lock()
	defer s.mu.Unlock()

	snapshot := &config.MarketSnapshot{Coins: make(map[string]config.CoinData)}

	for i, asset := range meta.Universe {
		if i >= len(mac) {
			break
		}
		ctx := mac[i]

		midPrice, _ := strconv.ParseFloat(s.allMids[asset.Name], 64)
		markPrice, _ := strconv.ParseFloat(ctx.MarkPx, 64)
		oraclePrice, _ := strconv.ParseFloat(ctx.OraclePx, 64)
		fundingRate, _ := strconv.ParseFloat(ctx.Funding, 64)
		openInterest, _ := strconv.ParseFloat(ctx.OpenInterest, 64)
		dayNtlVlm, _ := strconv.ParseFloat(ctx.DayNtlVlm, 64)
		prevDayPx, _ := strconv.ParseFloat(ctx.PrevDayPx, 64)

		var change24h float64
		if prevDayPx > 0 {
			change24h = (markPrice - prevDayPx) / prevDayPx * 100
		}

		var high24h, low24h float64
		if len(ctx.ImpactPxs) >= 2 {
			low24h, _ = strconv.ParseFloat(ctx.ImpactPxs[0], 64)
			high24h, _ = strconv.ParseFloat(ctx.ImpactPxs[1], 64)
		}

		// Get first_seen_at from meta universe cache.
		var firstSeenAt int64
		for _, cm := range s.metaUniverse {
			if cm.Name == asset.Name {
				firstSeenAt = cm.FirstSeenAt
				break
			}
		}

		cd := config.CoinData{
			Name:            asset.Name,
			MidPrice:        midPrice,
			MarkPrice:       markPrice,
			OraclePrice:     oraclePrice,
			Change24h:       change24h,
			High24h:         high24h,
			Low24h:          low24h,
			Volume24h:       dayNtlVlm,
			OpenInterest:    openInterest,
			FundingRate:     fundingRate,
			SzDecimals:      asset.SzDecimals,
			MaxLeverage:     asset.MaxLeverage,
			IsDelisted:      asset.IsDelisted,
			LastListingTime: firstSeenAt,
		}

		snapshot.Coins[asset.Name] = cd
	}

	s.latestSnapshot = snapshot
}

// updatePricesFromMids updates only the price fields from the latest mid prices.
func (s *MarketDataService) updatePricesFromMids(mids map[string]string) {
	// Caller must hold s.mu.Lock().
	if s.latestSnapshot == nil || s.latestSnapshot.Coins == nil {
		return
	}

	for coin, priceStr := range mids {
		price, err := strconv.ParseFloat(priceStr, 64)
		if err != nil {
			continue
		}

		data, ok := s.latestSnapshot.Coins[coin]
		if !ok {
			// Coin not in our snapshot yet -- add a minimal entry.
			s.latestSnapshot.Coins[coin] = config.CoinData{
				Name:     coin,
				MidPrice: price,
			}
			continue
		}

		data.MidPrice = price
		s.latestSnapshot.Coins[coin] = data
	}
}

// NewCoinMetaFromAssetInfo converts a hyperliquid AssetInfo to a CoinMeta.
func NewCoinMetaFromAssetInfo(info hyperliquid.AssetInfo) CoinMeta {
	return CoinMeta{
		Name:        info.Name,
		SzDecimals:  info.SzDecimals,
		MaxLeverage: info.MaxLeverage,
		IsDelisted:  info.IsDelisted,
	}
}

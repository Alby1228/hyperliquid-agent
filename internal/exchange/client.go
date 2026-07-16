package exchange

import (
	"context"
	"crypto/ecdsa"
	"fmt"
	"strconv"
	"sync"

	"github.com/ethereum/go-ethereum/crypto"
	hyperliquid "github.com/sonirico/go-hyperliquid"

	"hyperliquid-agent/internal/config"
)

const (
	TestnetURL = hyperliquid.TestnetAPIURL
	MainnetURL = hyperliquid.MainnetAPIURL
)

// Client wraps the go-hyperliquid SDK for both read-only info queries
// and signed exchange actions (orders, cancel, leverage).
type Client struct {
	mu      sync.RWMutex
	network string
	baseURL string

	info     *hyperliquid.Info
	exchange *hyperliquid.Exchange

	accountAddr string
	vaultAddr   string
	privateKey  *ecdsa.PrivateKey
}

// NewInfoOnlyClient creates a Client that can only perform read-only info queries.
// Use this when no wallet/private key is available yet. Call UpdateSigningKey later
// to enable trading operations.
func NewInfoOnlyClient(ctx context.Context, network string) (*Client, error) {
	baseURL := TestnetURL
	if network == "mainnet" {
		baseURL = MainnetURL
	}

	info := hyperliquid.NewInfo(ctx, baseURL, false, nil, nil, nil)

	return &Client{
		network: network,
		baseURL: baseURL,
		info:    info,
	}, nil
}

// NewClientWithKey creates a fully-capable Client with a private key for signing.
func NewClientWithKey(ctx context.Context, network string, privateKey *ecdsa.PrivateKey, accountAddr string) (*Client, error) {
	baseURL := TestnetURL
	if network == "mainnet" {
		baseURL = MainnetURL
	}

	exchange := hyperliquid.NewExchange(
		ctx,
		privateKey,
		baseURL,
		nil,        // meta - will be fetched
		"",         // vaultAddr
		accountAddr, // accountAddr
		nil,         // spotMeta - will be fetched
		nil,         // perpDexs - will be fetched
	)

	c := &Client{
		network:     network,
		baseURL:     baseURL,
		info:        exchange.Info(),
		exchange:    exchange,
		accountAddr: accountAddr,
		privateKey:  privateKey,
	}

	return c, nil
}

// NewClientWithPrivateKeyHex creates a Client from a hex-encoded private key string.
func NewClientWithPrivateKeyHex(ctx context.Context, network, privateKeyHex string) (*Client, error) {
	privateKey, err := crypto.HexToECDSA(privateKeyHex)
	if err != nil {
		return nil, fmt.Errorf("invalid private key hex: %w", err)
	}

	address := crypto.PubkeyToAddress(privateKey.PublicKey).Hex()

	return NewClientWithKey(ctx, network, privateKey, address)
}

// UpdateSigningKey replaces the current signing key and recreates the exchange client.
// This enables trading after a wallet session is connected or when the session changes.
func (c *Client) UpdateSigningKey(ctx context.Context, privateKey *ecdsa.PrivateKey) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	accountAddr := crypto.PubkeyToAddress(privateKey.PublicKey).Hex()

	// Rebuild the exchange with the new key, reusing the existing info.
	exchange := hyperliquid.NewExchange(
		ctx,
		privateKey,
		c.baseURL,
		nil,
		"",
		accountAddr,
		nil,
		nil,
	)

	c.exchange = exchange
	c.info = exchange.Info()
	c.privateKey = privateKey
	c.accountAddr = accountAddr

	return nil
}

// IsExchangeReady reports whether the exchange client is ready for trading operations.
func (c *Client) IsExchangeReady() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.exchange != nil && c.privateKey != nil
}

// Address returns the derived account address, or empty string if no key is set.
func (c *Client) Address() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.accountAddr
}

// Network returns the configured network name.
func (c *Client) Network() string {
	return c.network
}

// BaseURL returns the API base URL.
func (c *Client) BaseURL() string {
	return c.baseURL
}

// UpdateNetwork hot-swaps the network configuration. This reinitializes the
// info client with the new base URL. If a signing key is set, the exchange
// client is also rebuilt. Any WebSocket connections must be re-established
// separately by the caller.
func (c *Client) UpdateNetwork(ctx context.Context, network string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	newURL := TestnetURL
	if network == "mainnet" {
		newURL = MainnetURL
	}

	if newURL == c.baseURL && network == c.network {
		return nil // Already on this network.
	}

	c.baseURL = newURL
	c.network = network

	// Rebuild info client with new URL.
	c.info = hyperliquid.NewInfo(ctx, newURL, false, nil, nil, nil)

	// Rebuild exchange if we had a private key.
	if c.privateKey != nil {
		c.exchange = hyperliquid.NewExchange(
			ctx,
			c.privateKey,
			newURL,
			nil,
			c.vaultAddr,
			c.accountAddr,
			nil,
			nil,
		)
	}

	return nil
}

// Info returns the underlying Info client for read-only queries.
func (c *Client) Info() *hyperliquid.Info {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.info
}

// GetExchange returns the underlying Exchange client. Returns nil if no key is set.
func (c *Client) GetExchange() *hyperliquid.Exchange {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.exchange
}

// -- Read-only Info methods --

// GetAllMids retrieves mid prices for all perpetual markets.
func (c *Client) GetAllMids(ctx context.Context) (map[string]string, error) {
	c.mu.RLock()
	info := c.info
	c.mu.RUnlock()

	mids, err := info.AllMids(ctx)
	if err != nil {
		return nil, fmt.Errorf("get all mids: %w", err)
	}
	return mids, nil
}

// GetMeta retrieves perpetuals metadata (universe and margin tables).
func (c *Client) GetMeta(ctx context.Context) (*hyperliquid.Meta, error) {
	c.mu.RLock()
	info := c.info
	c.mu.RUnlock()

	meta, err := info.Meta(ctx)
	if err != nil {
		return nil, fmt.Errorf("get meta: %w", err)
	}
	return meta, nil
}

// GetMetaAndAssetCtxs retrieves meta and asset contexts (funding, OI, prices).
func (c *Client) GetMetaAndAssetCtxs(ctx context.Context) ([]hyperliquid.AssetCtx, error) {
	c.mu.RLock()
	info := c.info
	c.mu.RUnlock()

	result, err := info.MetaAndAssetCtxs(ctx, hyperliquid.MetaAndAssetCtxsParams{})
	if err != nil {
		return nil, fmt.Errorf("get meta and asset ctxs: %w", err)
	}
	return result.Ctxs, nil
}

// GetCandles retrieves OHLCV candle data for a coin.
func (c *Client) GetCandles(ctx context.Context, coin, interval string, startTime, endTime int64) ([]hyperliquid.Candle, error) {
	c.mu.RLock()
	info := c.info
	c.mu.RUnlock()

	candles, err := info.CandlesSnapshot(ctx, coin, interval, startTime, endTime)
	if err != nil {
		return nil, fmt.Errorf("get candles for %s: %w", coin, err)
	}
	return candles, nil
}

// GetAccountState retrieves the user's clearinghouse state (margin, positions).
func (c *Client) GetAccountState(ctx context.Context, address string) (*hyperliquid.UserState, error) {
	c.mu.RLock()
	info := c.info
	c.mu.RUnlock()

	state, err := info.UserState(ctx, address)
	if err != nil {
		return nil, fmt.Errorf("get account state for %s: %w", address, err)
	}
	return state, nil
}

// GetOpenOrders retrieves all open orders for an address.
func (c *Client) GetOpenOrders(ctx context.Context, address string) ([]hyperliquid.OpenOrder, error) {
	c.mu.RLock()
	info := c.info
	c.mu.RUnlock()

	orders, err := info.OpenOrders(ctx, address)
	if err != nil {
		return nil, fmt.Errorf("get open orders for %s: %w", address, err)
	}
	return orders, nil
}

// GetL2Snapshot retrieves the L2 order book snapshot for a coin.
func (c *Client) GetL2Snapshot(ctx context.Context, coin string) (*hyperliquid.L2Book, error) {
	c.mu.RLock()
	info := c.info
	c.mu.RUnlock()

	book, err := info.L2Snapshot(ctx, coin)
	if err != nil {
		return nil, fmt.Errorf("get L2 snapshot for %s: %w", coin, err)
	}
	return book, nil
}

// GetAllMidsAsFloat parses all mid prices into float64 values.
func (c *Client) GetAllMidsAsFloat(ctx context.Context) (map[string]float64, error) {
	mids, err := c.GetAllMids(ctx)
	if err != nil {
		return nil, err
	}

	result := make(map[string]float64, len(mids))
	for coin, priceStr := range mids {
		price, err := strconv.ParseFloat(priceStr, 64)
		if err != nil {
			continue
		}
		result[coin] = price
	}
	return result, nil
}

// BuildMarketSnapshot builds a MarketSnapshot from meta and asset contexts.
func (c *Client) BuildMarketSnapshot(ctx context.Context) (*config.MarketSnapshot, error) {
	c.mu.RLock()
	info := c.info
	c.mu.RUnlock()

	meta, err := info.Meta(ctx)
	if err != nil {
		return nil, fmt.Errorf("get meta: %w", err)
	}

	mac, err := info.MetaAndAssetCtxs(ctx, hyperliquid.MetaAndAssetCtxsParams{})
	if err != nil {
		return nil, fmt.Errorf("get meta and asset ctxs: %w", err)
	}

	mids, err := info.AllMids(ctx)
	if err != nil {
		return nil, fmt.Errorf("get all mids: %w", err)
	}

	snapshot := &config.MarketSnapshot{
		Coins: make(map[string]config.CoinData),
	}

	for i, asset := range meta.Universe {
		if i >= len(mac.Ctxs) {
			break
		}
		ctx := mac.Ctxs[i]

		midPrice, _ := strconv.ParseFloat(mids[asset.Name], 64)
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

		cd := config.CoinData{
			Name:         asset.Name,
			MidPrice:     midPrice,
			MarkPrice:    markPrice,
			OraclePrice:  oraclePrice,
			Change24h:    change24h,
			Volume24h:    dayNtlVlm,
			OpenInterest: openInterest,
			FundingRate:  fundingRate,
			SzDecimals:   asset.SzDecimals,
			MaxLeverage:  asset.MaxLeverage,
			IsDelisted:   asset.IsDelisted,
		}

		snapshot.Coins[asset.Name] = cd
	}

	return snapshot, nil
}

// -- Exchange (trading) methods --

// PlaceOrder places a single order. The client must have a signing key set.
func (c *Client) PlaceOrder(ctx context.Context, order hyperliquid.CreateOrderRequest, builder *hyperliquid.BuilderInfo) (*hyperliquid.OrderStatus, error) {
	c.mu.RLock()
	exchange := c.exchange
	c.mu.RUnlock()

	if exchange == nil {
		return nil, fmt.Errorf("exchange not initialized: no signing key available")
	}

	status, err := exchange.Order(ctx, order, builder)
	if err != nil {
		return nil, fmt.Errorf("place order: %w", err)
	}
	return &status, nil
}

// PlaceMarketOpen opens a market position with slippage protection.
func (c *Client) PlaceMarketOpen(ctx context.Context, coin string, isBuy bool, size float64, slippage float64, cloid *string, builder *hyperliquid.BuilderInfo) (*hyperliquid.OrderStatus, error) {
	c.mu.RLock()
	exchange := c.exchange
	c.mu.RUnlock()

	if exchange == nil {
		return nil, fmt.Errorf("exchange not initialized: no signing key available")
	}

	status, err := exchange.MarketOpen(ctx, coin, isBuy, size, nil, slippage, cloid, builder)
	if err != nil {
		return nil, fmt.Errorf("market open %s: %w", coin, err)
	}
	return &status, nil
}

// PlaceMarketClose closes a position with slippage protection.
func (c *Client) PlaceMarketClose(ctx context.Context, coin string, size *float64, slippage float64, cloid *string, builder *hyperliquid.BuilderInfo) (*hyperliquid.OrderStatus, error) {
	c.mu.RLock()
	exchange := c.exchange
	c.mu.RUnlock()

	if exchange == nil {
		return nil, fmt.Errorf("exchange not initialized: no signing key available")
	}

	status, err := exchange.MarketClose(ctx, coin, size, nil, slippage, cloid, builder)
	if err != nil {
		return nil, fmt.Errorf("market close %s: %w", coin, err)
	}
	return &status, nil
}

// CancelOrder cancels an order by coin and order ID.
func (c *Client) CancelOrder(ctx context.Context, coin string, orderID int64) error {
	c.mu.RLock()
	exchange := c.exchange
	c.mu.RUnlock()

	if exchange == nil {
		return fmt.Errorf("exchange not initialized: no signing key available")
	}

	_, err := exchange.Cancel(ctx, coin, orderID)
	if err != nil {
		return fmt.Errorf("cancel order %s/%d: %w", coin, orderID, err)
	}
	return nil
}

// CancelOrderByCloid cancels an order by coin and client order ID.
func (c *Client) CancelOrderByCloid(ctx context.Context, coin, cloid string) error {
	c.mu.RLock()
	exchange := c.exchange
	c.mu.RUnlock()

	if exchange == nil {
		return fmt.Errorf("exchange not initialized: no signing key available")
	}

	_, err := exchange.CancelByCloid(ctx, coin, cloid)
	if err != nil {
		return fmt.Errorf("cancel order by cloid %s/%s: %w", coin, cloid, err)
	}
	return nil
}

// UpdateLeverage updates the leverage for a coin.
func (c *Client) UpdateLeverage(ctx context.Context, coin string, leverage int, isCross bool) error {
	c.mu.RLock()
	exchange := c.exchange
	c.mu.RUnlock()

	if exchange == nil {
		return fmt.Errorf("exchange not initialized: no signing key available")
	}

	_, err := exchange.UpdateLeverage(ctx, leverage, coin, isCross)
	if err != nil {
		return fmt.Errorf("update leverage %s -> %d: %w", coin, leverage, err)
	}
	return nil
}

// SlippagePrice calculates the limit price adjusted for slippage.
func (c *Client) SlippagePrice(ctx context.Context, coin string, isBuy bool, slippage float64) (float64, error) {
	c.mu.RLock()
	exchange := c.exchange
	c.mu.RUnlock()

	if exchange == nil {
		return 0, fmt.Errorf("exchange not initialized: no signing key available")
	}

	price, err := exchange.SlippagePrice(ctx, coin, isBuy, slippage, nil)
	if err != nil {
		return 0, fmt.Errorf("slippage price %s: %w", coin, err)
	}
	return price, nil
}

package datafeeds

import "time"

// FearGreedData holds the latest Fear & Greed Index reading.
type FearGreedData struct {
	Value     int    `json:"value"`      // 0–100
	Label     string `json:"label"`      // "Extreme Fear", "Fear", "Neutral", "Greed", "Extreme Greed"
	Timestamp int64  `json:"timestamp"`  // unix seconds when fetched
}

// NewsHeadline from CryptoPanic or similar news aggregator.
type NewsHeadline struct {
	Title       string `json:"title"`
	Source      string `json:"source"`
	PublishedAt int64  `json:"published_at"` // unix seconds
}

// DeFiLlamaData holds aggregated on-chain metrics.
type DeFiLlamaData struct {
	TVL              float64   `json:"tvl"`                // aggregate market-wide TVL (USD)
	TVLChange24h      float64   `json:"tvl_change_24h"`     // 24h % change
	StablecoinFlow   float64   `json:"stablecoin_flow"`    // net stablecoin flow 24h (USD, positive=inflow)
	Timestamp        time.Time `json:"timestamp"`
}

// DataFeedConfig holds optional configuration for external data feeds.
type DataFeedConfig struct {
	CryptoPanicToken string `json:"crypto_panic_token"` // optional; leave empty to skip
}

package scanner

import (
	"math"
	"time"

	"hyperliquid-agent/internal/config"
)

// CoinMeta contains per-coin metadata needed for factor calculations.
type CoinMeta struct {
	Name        string
	SzDecimals  int
	MaxLeverage int
	IsDelisted  bool
	FirstSeenAt int64
}

// FactorFunc is a function that calculates a score (0-100) for a given coin.
// Higher scores indicate stronger trading signals.
type FactorFunc func(coin config.CoinData, meta CoinMeta, avgVolume float64) float64

// NewListingFactor scores coins higher if they were listed recently.
// more recent = higher score. If hours since listing >= maxHours, score = 0.
func NewListingFactor(coin config.CoinData, meta CoinMeta, _ float64) float64 {
	return listingFactor(meta.FirstSeenAt, 168.0) // default 7 days = 168 hours.
}

// NewListingFactorWithMaxHours creates a listing factor with a custom max hours window.
func NewListingFactorWithMaxHours(maxHours float64) FactorFunc {
	return func(coin config.CoinData, meta CoinMeta, _ float64) float64 {
		return listingFactor(meta.FirstSeenAt, maxHours)
	}
}

func listingFactor(firstSeenAt int64, maxHours float64) float64 {
	if firstSeenAt <= 0 || maxHours <= 0 {
		return 0
	}

	hours := float64(time.Now().Unix()-firstSeenAt) / 3600.0
	if hours < 0 {
		hours = 0
	}
	if hours >= maxHours {
		return 0
	}

	return (1.0 - hours/maxHours) * 100.0
}

// VolatilityFactor scores coins based on their absolute 24h price change.
// A 50% change = score of 100. Normalized linearly.
func VolatilityFactor(coin config.CoinData, _ CoinMeta, _ float64) float64 {
	absChange := math.Abs(coin.Change24h)
	score := (absChange / 50.0) * 100.0
	return math.Min(score, 100.0)
}

// VolumeSurgeFactor scores coins based on how much their current volume
// exceeds the average volume. Higher surge = higher score.
func VolumeSurgeFactor(coin config.CoinData, _ CoinMeta, avgVolume float64) float64 {
	return volumeSurgeFactor(coin.Volume24h, avgVolume, 3.0)
}

// VolumeSurgeFactorWithMultiplier creates a volume surge factor with a custom multiplier.
func VolumeSurgeFactorWithMultiplier(multiplier float64) FactorFunc {
	return func(coin config.CoinData, _ CoinMeta, avgVolume float64) float64 {
		return volumeSurgeFactor(coin.Volume24h, avgVolume, multiplier)
	}
}

func volumeSurgeFactor(currentVolume, avgVolume, surgeMultiplier float64) float64 {
	if avgVolume <= 0 || surgeMultiplier <= 0 {
		// No volume history yet — use a moderate score.
		if currentVolume > 0 {
			return 50.0
		}
		return 0
	}

	ratio := currentVolume / avgVolume
	score := (ratio / surgeMultiplier) * 100.0
	return math.Min(score, 100.0)
}

// FundingExtremeFactor scores coins with extreme funding rates higher.
// Higher absolute funding rate = higher score. Caps at 100 when abs(funding) >= threshold.
func FundingExtremeFactor(coin config.CoinData, _ CoinMeta, _ float64) float64 {
	return fundingExtremeFactor(coin.FundingRate, 0.01) // 1% threshold.
}

// FundingExtremeFactorWithThreshold creates a funding extreme factor with a custom threshold.
func FundingExtremeFactorWithThreshold(threshold float64) FactorFunc {
	return func(coin config.CoinData, _ CoinMeta, _ float64) float64 {
		return fundingExtremeFactor(coin.FundingRate, threshold)
	}
}

func fundingExtremeFactor(fundingRate, threshold float64) float64 {
	if threshold <= 0 {
		return 0
	}

	absFunding := math.Abs(fundingRate)
	if absFunding >= threshold {
		return 100.0
	}

	return (absFunding / threshold) * 100.0
}

// MinDailyVolumeUSD is the default minimum 24h volume in USD for the liquidity filter.
// Coins with volume below this are hard-excluded (score 0).
const MinDailyVolumeUSD = 100_000.0

// MinListingHours is the minimum number of hours a coin must be listed before
// it is eligible for trading (14 days = 336 hours).
const MinListingHours = 336.0

// LiquidityFactor scores coins based on 24h volume as a proxy for order-book depth.
// Returns 0 (hard exclude) if volume24h < MinDailyVolumeUSD.
func LiquidityFactor(coin config.CoinData, _ CoinMeta, _ float64) float64 {
	return liquidityFactor(coin.Volume24h, MinDailyVolumeUSD)
}

// LiquidityFactorWithMinVolume creates a liquidity factor with a custom minimum daily volume.
func LiquidityFactorWithMinVolume(minVolumeUSD float64) FactorFunc {
	return func(coin config.CoinData, _ CoinMeta, _ float64) float64 {
		return liquidityFactor(coin.Volume24h, minVolumeUSD)
	}
}

func liquidityFactor(volume24h, minVolumeUSD float64) float64 {
	if minVolumeUSD <= 0 {
		return 100
	}
	if volume24h < minVolumeUSD {
		return 0
	}
	score := (volume24h / minVolumeUSD) * 100.0
	return math.Min(score, 100.0)
}

// ListingAgeFilter is a hard gate that returns 0 if the coin has been listed
// for fewer than MinListingHours (14 days). Returns 50 (neutral) when passed.
// Coins with unknown listing time (FirstSeenAt == 0) are allowed through.
func ListingAgeFilter(_ config.CoinData, meta CoinMeta, _ float64) float64 {
	if meta.FirstSeenAt == 0 {
		return 50 // Unknown listing time — allow through.
	}
	hours := float64(time.Now().Unix()-meta.FirstSeenAt) / 3600.0
	if hours < 0 {
		hours = 0
	}
	if hours < MinListingHours {
		return 0 // Hard exclude — listed too recently.
	}
	return 50 // Passed the filter.
}

// MarketCapFactor scores coins with lower open interest higher.
// Lower OI = higher score (more room to grow).
func MarketCapFactor(coin config.CoinData, _ CoinMeta, _ float64) float64 {
	return marketCapFactor(coin.OpenInterest, 50_000_000.0) // $50M default max.
}

// MarketCapFactorWithMax creates a market cap factor with a custom max OI cap.
func MarketCapFactorWithMax(maxMarketCap float64) FactorFunc {
	return func(coin config.CoinData, _ CoinMeta, _ float64) float64 {
		return marketCapFactor(coin.OpenInterest, maxMarketCap)
	}
}

func marketCapFactor(openInterest, maxMarketCap float64) float64 {
	if maxMarketCap <= 0 {
		return 0
	}
	if openInterest >= maxMarketCap {
		return 0
	}
	return math.Max(0, (1.0-openInterest/maxMarketCap)*100.0)
}

package scanner

import (
	"log"
	"sort"
	"sync"
	"time"

	"hyperliquid-agent/internal/config"
)

// Scanner is a multi-factor coin scanner that scores coins and returns
// the top N candidates for AI evaluation.
type Scanner struct {
	config        *config.ScannerConfig
	factors       map[string]FactorFunc
	coinMeta      map[string]CoinMeta
	volumeHistory map[string][]float64 // last 20 periods for avg volume calc.
	maxVolHistory int
	mu            sync.RWMutex
}

// NewScanner creates a new Scanner with configuration-based factor weights.
func NewScanner(cfg *config.ScannerConfig) *Scanner {
	s := &Scanner{
		config:        cfg,
		factors:       make(map[string]FactorFunc),
		coinMeta:      make(map[string]CoinMeta),
		volumeHistory: make(map[string][]float64),
		maxVolHistory: 20,
	}

	// Register factor functions using config parameters.
	s.factors["new_listing"] = NewListingFactorWithMaxHours(float64(cfg.NewListingMaxHours))
	s.factors["volatility"] = VolatilityFactor
	s.factors["volume_surge"] = VolumeSurgeFactorWithMultiplier(cfg.VolumeSurgeMultiplier)
	s.factors["funding_extreme"] = FundingExtremeFactorWithThreshold(cfg.FundingRateThreshold)
	s.factors["market_cap"] = MarketCapFactorWithMax(cfg.MaxMarketCapUSD)
	s.factors["liquidity"] = LiquidityFactorWithMinVolume(cfg.MinDailyVolumeUSD)
	s.factors["listing_age"] = ListingAgeFilter

	return s
}

// UpdateConfig updates the scanner configuration at runtime.
func (s *Scanner) UpdateConfig(cfg *config.ScannerConfig) {
	s.mu.Lock()
	defer s.mu.Unlock()

	oldCfg := s.config
	s.config = cfg

	// Rebuild factor functions if params changed.
	if cfg.NewListingMaxHours != oldCfg.NewListingMaxHours {
		s.factors["new_listing"] = NewListingFactorWithMaxHours(float64(cfg.NewListingMaxHours))
	}
	if cfg.VolumeSurgeMultiplier != oldCfg.VolumeSurgeMultiplier {
		s.factors["volume_surge"] = VolumeSurgeFactorWithMultiplier(cfg.VolumeSurgeMultiplier)
	}
	if cfg.FundingRateThreshold != oldCfg.FundingRateThreshold {
		s.factors["funding_extreme"] = FundingExtremeFactorWithThreshold(cfg.FundingRateThreshold)
	}
	if cfg.MaxMarketCapUSD != oldCfg.MaxMarketCapUSD {
		s.factors["market_cap"] = MarketCapFactorWithMax(cfg.MaxMarketCapUSD)
	}
	if cfg.MinDailyVolumeUSD != oldCfg.MinDailyVolumeUSD {
		s.factors["liquidity"] = LiquidityFactorWithMinVolume(cfg.MinDailyVolumeUSD)
	}
}

// UpdateCoinMeta updates the cached coin metadata (called by market data service).
func (s *Scanner) UpdateCoinMeta(meta map[string]CoinMeta) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for k, v := range meta {
		s.coinMeta[k] = v
	}
}

// Scan evaluates all coins in the market snapshot, computes weighted factor scores,
// and returns the top N candidates sorted by total score descending.
func (s *Scanner) Scan(snapshot *config.MarketSnapshot, accountState interface{}) []config.ScannedCoin {
	s.mu.RLock()
	cfg := s.config
	s.mu.RUnlock()

	if snapshot == nil || len(snapshot.Coins) == 0 {
		return nil
	}

	// Build blocked/allowed lookup sets.
	blockedSet := make(map[string]bool, len(cfg.BlockedCoins))
	for _, c := range cfg.BlockedCoins {
		blockedSet[c] = true
	}
	allowedSet := make(map[string]bool, len(cfg.AllowedCoins))
	for _, c := range cfg.AllowedCoins {
		allowedSet[c] = true
	}
	hasAllowedList := len(cfg.AllowedCoins) > 0

	type candidate struct {
		coin   string
		score  float64
		scores map[string]float64
		cd     config.CoinData
	}

	candidates := make([]candidate, 0, len(snapshot.Coins))

	for coinName, cd := range snapshot.Coins {
		// Skip blocked coins.
		if blockedSet[coinName] {
			continue
		}

		// If allowed list is set, only process those coins.
		if hasAllowedList && !allowedSet[coinName] {
			continue
		}

		// Skip delisted coins.
		if cd.IsDelisted {
			continue
		}

		// Calculate each factor score.
		s.mu.RLock()
		meta := s.coinMeta[coinName]
		avgVol := s.averageVolume(coinName)
		s.mu.RUnlock()

		// Hard gate: listing age filter — skip coins listed too recently.
		if laFn, ok := s.factors["listing_age"]; ok {
			if laFn(cd, meta, avgVol) == 0 {
				continue
			}
		}

		factorScores := make(map[string]float64, len(s.factors))
		var totalScore float64

		for name, fn := range s.factors {
			score := fn(cd, meta, avgVol)
			factorScores[name] = score

			// listing_age is a hard gate, not a weighted scoring factor.
			if name == "listing_age" {
				continue
			}

			// Apply weight.
			weight := s.getFactorWeight(name)
			totalScore += score * weight
		}

		// Skip if total score is below minimum threshold.
		if totalScore < cfg.MinScoreThreshold {
			continue
		}

		candidates = append(candidates, candidate{
			coin:   coinName,
			score:  totalScore,
			scores: factorScores,
			cd:     cd,
		})
	}

	// Sort by score descending.
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].score > candidates[j].score
	})

	// Take top N.
	topN := cfg.TopNCandidates
	if topN <= 0 {
		topN = 10
	}
	if len(candidates) > topN {
		candidates = candidates[:topN]
	}

	// Build result and update volume history.
	result := make([]config.ScannedCoin, len(candidates))
	for i, c := range candidates {
		result[i] = config.ScannedCoin{
			Coin:             c.coin,
			Score:            c.score,
			FactorScores:     c.scores,
			Price:            c.cd.MidPrice,
			Change24h:        c.cd.Change24h,
			Volume24h:        c.cd.Volume24h,
			OpenInterest:     c.cd.OpenInterest,
			FundingRate:      c.cd.FundingRate,
			MarketCap:        c.cd.OpenInterest, // Use OI as market cap proxy.
			HoursSinceListed: hoursSince(c.cd.LastListingTime),
		}
	}

	// Update volume history for volume surge factor.
	s.mu.Lock()
	for _, c := range candidates {
		s.appendVolume(c.coin, c.cd.Volume24h)
	}
	s.mu.Unlock()

	return result
}

// getFactorWeight returns the configured weight for a factor.
func (s *Scanner) getFactorWeight(name string) float64 {
	switch name {
	case "new_listing":
		return s.config.WeightNewListing
	case "volatility":
		return s.config.WeightVolatility
	case "volume_surge":
		return s.config.WeightVolumeSurge
	case "funding_extreme":
		return s.config.WeightFundingExtreme
	case "market_cap":
		return s.config.WeightMarketCap
	case "liquidity":
		return s.config.WeightLiquidity
	case "listing_age":
		return s.config.WeightListingAge
	default:
		return 0.1
	}
}

// averageVolume computes the average volume over the stored history for a coin.
func (s *Scanner) averageVolume(coin string) float64 {
	history := s.volumeHistory[coin]
	if len(history) == 0 {
		return 0
	}

	var sum float64
	for _, v := range history {
		sum += v
	}
	return sum / float64(len(history))
}

// appendVolume adds a volume data point and maintains the rolling window.
func (s *Scanner) appendVolume(coin string, volume float64) {
	history := s.volumeHistory[coin]
	history = append(history, volume)
	if len(history) > s.maxVolHistory {
		history = history[len(history)-s.maxVolHistory:]
	}
	s.volumeHistory[coin] = history
}

// hoursSince returns the number of hours since the given unix timestamp.
func hoursSince(ts int64) float64 {
	if ts <= 0 {
		return 999999 // Very old / unknown.
	}
	return float64(time.Now().Unix()-ts) / 3600.0
}

// LogFactors logs the factor scores for debugging.
func (s *Scanner) LogFactors(coin string, scores map[string]float64) {
	log.Printf("[scanner] %s factors: listing=%.1f vol=%.1f surge=%.1f funding=%.1f cap=%.1f liquidity=%.1f listing_age=%.1f",
		coin,
		scores["new_listing"],
		scores["volatility"],
		scores["volume_surge"],
		scores["funding_extreme"],
		scores["market_cap"],
		scores["liquidity"],
		scores["listing_age"],
	)
}

package datafeeds

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"sync"
	"time"
)

// Service polls external data sources and caches results in memory.
// Following the same lifecycle pattern as MarketDataService.
type Service struct {
	mu     sync.RWMutex
	client *http.Client

	fearGreed *FearGreedData
	news      []NewsHeadline
	defiLlama *DeFiLlamaData

	cryptoPanicToken string

	stopCh chan struct{}
}

// NewService creates a new data feed service.
func NewService(cfg *DataFeedConfig) *Service {
	transport := &http.Transport{
		MaxIdleConns:    10,
		IdleConnTimeout: 90 * time.Second,
	}
	return &Service{
		client: &http.Client{
			Timeout:   30 * time.Second,
			Transport: transport,
		},
		cryptoPanicToken: cfg.CryptoPanicToken,
		stopCh:           make(chan struct{}),
	}
}

// Start begins polling all external data feeds.
// - Fear & Greed: every 1 hour (plan: 1x/h)
// - CryptoPanic: every 15 minutes (plan: 1x/15m)
// - DeFiLlama: every 1 hour (plan: 1x/h)
func (s *Service) Start(ctx context.Context) {
	// Initial fetch immediately.
	s.fetchAll(ctx)

	fgTicker := time.NewTicker(1 * time.Hour)
	cpTicker := time.NewTicker(15 * time.Minute)
	dlTicker := time.NewTicker(1 * time.Hour)

	go func() {
		defer fgTicker.Stop()
		defer cpTicker.Stop()
		defer dlTicker.Stop()

		for {
			select {
			case <-s.stopCh:
				return
			case <-fgTicker.C:
				s.fetchFearGreed(ctx)
			case <-cpTicker.C:
				s.fetchCryptoPanic(ctx)
			case <-dlTicker.C:
				s.fetchDeFiLlama(ctx)
			}
		}
	}()

	log.Println("[datafeeds] started polling (FG:1h CP:15m DL:1h)")
}

// Stop signals the polling goroutine to stop.
func (s *Service) Stop() {
	select {
	case <-s.stopCh:
	default:
		close(s.stopCh)
	}
	log.Println("[datafeeds] stopped")
}

// fetchAll performs an initial fetch of all sources.
func (s *Service) fetchAll(ctx context.Context) {
	s.fetchFearGreed(ctx)
	s.fetchCryptoPanic(ctx)
	s.fetchDeFiLlama(ctx)
}

// GetFearGreed returns the latest Fear & Greed data (thread-safe copy).
func (s *Service) GetFearGreed() *FearGreedData {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.fearGreed == nil {
		return nil
	}
	cp := *s.fearGreed
	return &cp
}

// GetNews returns the latest news headlines (thread-safe copy).
func (s *Service) GetNews() []NewsHeadline {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cp := make([]NewsHeadline, len(s.news))
	copy(cp, s.news)
	return cp
}

// GetDeFiLlama returns the latest DeFiLlama data (thread-safe copy).
func (s *Service) GetDeFiLlama() *DeFiLlamaData {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.defiLlama == nil {
		return nil
	}
	cp := *s.defiLlama
	return &cp
}

// ---------------------------------------------------------------------------
// Fear & Greed Index (alternative.me — free, no key)
// ---------------------------------------------------------------------------

type fgDataPoint struct {
	Value          string `json:"value"`
	Classification string `json:"value_classification"`
	Timestamp      string `json:"timestamp"`
}

type fearGreedResponse struct {
	Data []fgDataPoint `json:"data"`
}

func (s *Service) fetchFearGreed(ctx context.Context) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"https://api.alternative.me/fng/?limit=1", nil)
	if err != nil {
		log.Printf("[datafeeds] fear&greed request error: %v", err)
		return
	}

	resp, err := s.client.Do(req)
	if err != nil {
		log.Printf("[datafeeds] fear&greed fetch error: %v", err)
		return
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Printf("[datafeeds] fear&greed read error: %v", err)
		return
	}

	if resp.StatusCode >= 400 {
		log.Printf("[datafeeds] fear&greed HTTP %d: %s", resp.StatusCode, string(body))
		return
	}

	var fgResp fearGreedResponse
	if err := json.Unmarshal(body, &fgResp); err != nil {
		log.Printf("[datafeeds] fear&greed parse error: %v", err)
		return
	}

	if len(fgResp.Data) == 0 {
		log.Printf("[datafeeds] fear&greed: empty response")
		return
	}

	d := fgResp.Data[0]
	value := 0
	fmt.Sscanf(d.Value, "%d", &value)

	fg := &FearGreedData{
		Value:     value,
		Label:     d.Classification,
		Timestamp: time.Now().Unix(),
	}

	s.mu.Lock()
	s.fearGreed = fg
	s.mu.Unlock()

	log.Printf("[datafeeds] fear&greed updated: %d (%s)", fg.Value, fg.Label)
}

// ---------------------------------------------------------------------------
// CryptoPanic News (free tier, optional auth token)
// ---------------------------------------------------------------------------

type cpSource struct {
	Title string `json:"title"`
}

type cpResult struct {
	Title       string   `json:"title"`
	Source      cpSource `json:"source"`
	PublishedAt string   `json:"published_at"`
}

type cryptoPanicResponse struct {
	Results []cpResult `json:"results"`
}

func (s *Service) fetchCryptoPanic(ctx context.Context) {
	if s.cryptoPanicToken == "" {
		return // Token not configured — skip silently, per plan.
	}

	url := fmt.Sprintf("https://cryptopanic.com/api/v1/posts/?auth_token=%s&public=true&kind=news",
		s.cryptoPanicToken)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		log.Printf("[datafeeds] cryptopanic request error: %v", err)
		return
	}

	resp, err := s.client.Do(req)
	if err != nil {
		log.Printf("[datafeeds] cryptopanic fetch error: %v", err)
		return
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Printf("[datafeeds] cryptopanic read error: %v", err)
		return
	}

	if resp.StatusCode >= 400 {
		log.Printf("[datafeeds] cryptopanic HTTP %d: %s", resp.StatusCode, string(body))
		return
	}

	var cpResp cryptoPanicResponse
	if err := json.Unmarshal(body, &cpResp); err != nil {
		log.Printf("[datafeeds] cryptopanic parse error: %v", err)
		return
	}

	headlines := make([]NewsHeadline, 0, len(cpResp.Results))
	for _, r := range cpResp.Results {
		publishedAt := time.Now().Unix()
		if t, err := time.Parse(time.RFC3339, r.PublishedAt); err == nil {
			publishedAt = t.Unix()
		}

		source := r.Source.Title
		if source == "" {
			source = "CryptoPanic"
		}

		headlines = append(headlines, NewsHeadline{
			Title:       r.Title,
			Source:      source,
			PublishedAt: publishedAt,
		})
	}

	s.mu.Lock()
	s.news = headlines
	s.mu.Unlock()

	log.Printf("[datafeeds] cryptopanic updated: %d headlines", len(headlines))
}

// ---------------------------------------------------------------------------
// DeFiLlama (free, no key)
// ---------------------------------------------------------------------------

type dlChain struct {
	Name     string  `json:"name"`
	TVL      float64 `json:"tvl"`
	Change1h float64 `json:"change_1h"`
	Change1d float64 `json:"change_1d"`
	Change7d float64 `json:"change_7d"`
}

type dlStablecoinData struct {
	PeggedUSD float64 `json:"peggedUSD"`
}

// fetchDeFiLlama pulls aggregate TVL from the chains endpoint and
// stablecoin data from the stablecoin endpoint.
func (s *Service) fetchDeFiLlama(ctx context.Context) {
	var tvlTotal float64
	var tvlChange24h float64
	var stableFlow float64

	// --- TVL from /v2/chains ---
	tvlReq, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"https://api.llama.fi/v2/chains", nil)
	if err != nil {
		log.Printf("[datafeeds] defillama chains request error: %v", err)
		return
	}

	tvlResp, err := s.client.Do(tvlReq)
	if err != nil {
		log.Printf("[datafeeds] defillama chains fetch error: %v", err)
		return
	}
	defer tvlResp.Body.Close()

	tvlBody, err := io.ReadAll(tvlResp.Body)
	if err != nil {
		log.Printf("[datafeeds] defillama chains read error: %v", err)
		return
	}

	if tvlResp.StatusCode >= 400 {
		log.Printf("[datafeeds] defillama chains HTTP %d", tvlResp.StatusCode)
		return
	}

	var chains []dlChain
	if err := json.Unmarshal(tvlBody, &chains); err != nil {
		log.Printf("[datafeeds] defillama chains parse error: %v", err)
		return
	}

	// Aggregate TVL and weighted 24h change across all chains.
	var totalTVL float64
	for _, c := range chains {
		totalTVL += c.TVL
	}
	if totalTVL > 0 {
		var weightedChange float64
		for _, c := range chains {
			weight := c.TVL / totalTVL
			weightedChange += weight * c.Change1d
		}
		tvlTotal = totalTVL
		tvlChange24h = weightedChange
	}

	// --- Stablecoin total supply from /stablecoins ---
	stableReq, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"https://stablecoins.llama.fi/stablecoins?includePrices=false", nil)
	if err != nil {
		log.Printf("[datafeeds] defillama stablecoin request error: %v", err)
	} else {
		stableResp, err := s.client.Do(stableReq)
		if err != nil {
			log.Printf("[datafeeds] defillama stablecoin fetch error: %v", err)
		} else {
			defer stableResp.Body.Close()
			stableBody, err := io.ReadAll(stableResp.Body)
			if err != nil {
				log.Printf("[datafeeds] defillama stablecoin read error: %v", err)
			} else if stableResp.StatusCode < 400 {
				stableFlow = parseStablecoinTotal(stableBody)
			}
		}
	}

	dl := &DeFiLlamaData{
		TVL:            tvlTotal,
		TVLChange24h:    tvlChange24h,
		StablecoinFlow: stableFlow,
		Timestamp:      time.Now(),
	}

	s.mu.Lock()
	s.defiLlama = dl
	s.mu.Unlock()

	log.Printf("[datafeeds] defillama updated: TVL=$%.0fB (%.1f%% 24h) stable=$%.0fM",
		dl.TVL/1e9, dl.TVLChange24h, dl.StablecoinFlow/1e6)
}

// parseStablecoinTotal sums peggedUSD across all stablecoins from the
// /stablecoins endpoint. The response is an array of per-stablecoin objects.
func parseStablecoinTotal(body []byte) float64 {
	var raw []struct {
		PeggedUSD float64 `json:"peggedUSD"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return 0
	}
	var total float64
	for _, d := range raw {
		total += d.PeggedUSD
	}
	return total
}

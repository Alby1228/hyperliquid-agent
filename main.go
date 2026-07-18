package main

import (
	"context"
	"database/sql"
	"embed"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/wailsapp/wails/v3/pkg/application"
	_ "modernc.org/sqlite"

	"hyperliquid-agent/internal/agents"
	"hyperliquid-agent/internal/ai"
	"hyperliquid-agent/internal/app"
	"hyperliquid-agent/internal/config"
	"hyperliquid-agent/internal/core"
	"hyperliquid-agent/internal/datafeeds"
	"hyperliquid-agent/internal/db"
	"hyperliquid-agent/internal/exchange"
	"hyperliquid-agent/internal/scanner"
	"hyperliquid-agent/internal/wallet"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	// ---------------------------------------------------------------
	// 1. Open SQLite database.
	// ---------------------------------------------------------------
	database, err := sql.Open("sqlite", "./agent.db")
	if err != nil {
		log.Fatal("failed to open database:", err)
	}
	defer database.Close()

	// ---------------------------------------------------------------
	// 2. Run schema migrations.
	// ---------------------------------------------------------------
	if err := db.RunMigrations(database); err != nil {
		log.Fatal("failed to run migrations:", err)
	}

	// ---------------------------------------------------------------
	// 3. Load configs from DB, falling back to defaults on first run.
	// ---------------------------------------------------------------
	defaultAI, defaultScanner, defaultRisk, defaultNetwork := config.LoadDefaults()

	aiCfg := loadOrDefault(database, db.ConfigKeyAIConfig, defaultAI)
	scannerCfg := loadOrDefault(database, db.ConfigKeyScannerConfig, defaultScanner)
	riskCfg := loadOrDefault(database, db.ConfigKeyRiskConfig, defaultRisk)
	netCfg := loadOrDefault(database, db.ConfigKeyNetworkConfig, defaultNetwork)

	saveIfNew(database, db.ConfigKeyAIConfig, aiCfg)
	saveIfNew(database, db.ConfigKeyScannerConfig, scannerCfg)
	saveIfNew(database, db.ConfigKeyRiskConfig, riskCfg)
	saveIfNew(database, db.ConfigKeyNetworkConfig, netCfg)

	log.Printf("[main] network=%s | scanner interval=%ds | top-N=%d",
		netCfg.Network, scannerCfg.ScanIntervalSeconds, scannerCfg.TopNCandidates)

	// ---------------------------------------------------------------
	// 4. Create exchange client (info-only initially; signing key
	//    is injected after WalletConnect session is established).
	// ---------------------------------------------------------------
	ctx := context.Background()
	infoClient, err := exchange.NewInfoOnlyClient(ctx, netCfg.Network)
	if err != nil {
		log.Printf("[main] WARNING: could not create info-only exchange client: %v", err)
		log.Println("[main] market data and account queries will be unavailable until wallet connects")
	}

	// ---------------------------------------------------------------
	// 5. Create core services.
	// ---------------------------------------------------------------
	marketData := core.NewMarketDataService(infoClient, database)
	accountSvc := core.NewAccountService(infoClient)
	riskMgr := core.NewRiskManager(riskCfg, accountSvc, database)
	orderMgr := core.NewOrderManager(infoClient, riskMgr, accountSvc, database, netCfg.Network)

	// Start market data polling (10s interval).
	marketData.Start(ctx, 10)

	// ---------------------------------------------------------------
	// 6. Create scanner.
	// ---------------------------------------------------------------
	scannerInst := scanner.NewScanner(scannerCfg)

	// ---------------------------------------------------------------
	// 7. Create AI provider (shared across all LLM agents).
	// ---------------------------------------------------------------
	aiProvider := ai.NewOpenAIProvider(aiCfg)

	// ---------------------------------------------------------------
	// 8. Create multi-agent orchestrator (6 agents).
	//    5 voting agents (tech/derivatives/sentiment/onchain/risk) +
	//    1 chief decision agent.
	// ---------------------------------------------------------------
	techAgent := agents.NewTechAgent(aiProvider)
	derivAgent := agents.NewDerivativesAgent(aiProvider)
	sentAgent := agents.NewSentimentAgent(aiProvider)
	onchainAgent := agents.NewOnchainAgent(aiProvider)
	riskAgent := core.NewRiskAgent(riskMgr)
	chiefAgent := agents.NewChiefAgent(aiProvider)

	orchestrator := agents.NewOrchestrator(
		techAgent, derivAgent, sentAgent, onchainAgent, riskAgent,
		chiefAgent,
	)
	// Seed agent models from config (heavy model for tech/derivatives/chief,
	// light model for sentiment/onchain per plan).
	orchestrator.UpdateModels(aiCfg)

	// ---------------------------------------------------------------
	// 9. Create external data feed service (F&G, CryptoPanic, DeFiLlama).
	// ---------------------------------------------------------------
	dataFeedCfg := &datafeeds.DataFeedConfig{
		CryptoPanicToken: "", // set via env or hardcode for free tier
	}
	dataFeedSvc := datafeeds.NewService(dataFeedCfg)
	dataFeedSvc.Start(ctx)

	// ---------------------------------------------------------------
	// 10. Create the trading engine (now with multi-agent pipeline).
	// ---------------------------------------------------------------
	// Legacy components kept for backward-compatible single-AI path.
	promptBuilder := ai.NewPromptBuilder(aiCfg.SystemPrompt)
	decisionParser := ai.NewDecisionParser()

	engine := core.NewEngine(
		marketData,
		accountSvc,
		riskMgr,
		orderMgr,
		scannerInst,
		aiProvider,
		promptBuilder,
		decisionParser,
		orchestrator,
		dataFeedSvc,
		database,
		scannerCfg,
		riskCfg,
		aiCfg,
	)

	// ---------------------------------------------------------------
	// 11. Create wallet session manager.
	// ---------------------------------------------------------------
	sessionMgr := wallet.NewSessionManager(database)
	if sess, err := sessionMgr.LoadSession(); err == nil && sess != nil && sess.IsConnected {
		log.Printf("[main] restored wallet session: address=%s", sess.Address)
		accountSvc.SetAddress(sess.Address)
	} else if err != nil {
		log.Printf("[main] no saved wallet session: %v", err)
	}

	// ---------------------------------------------------------------
	// 11. Create the App Wails service (bridges Go ↔ frontend).
	// ---------------------------------------------------------------
	appService := app.NewApp(
		database,
		infoClient,
		engineAdapter{engine},
		marketDataAdapter{marketData},
		accountAdapter{accountSvc},
		riskAdapter{riskMgr},
		orderAdapter{orderMgr},
		scannerAdapter{scannerInst},
		sessionAdapter{sm: sessionMgr, account: accountSvc, db: database},
	)

	// Wire up the EIP-712 signer for WalletConnect/MetaMask signing bridge.
	signer := wallet.NewSigner(netCfg.Network)
	appService.SetSigner(signer)
	log.Printf("[main] signer initialized for network=%s", netCfg.Network)

	// ---------------------------------------------------------------
	// 12. Create Wails application.
	// ---------------------------------------------------------------
	wailsApp := application.New(application.Options{
		Name:        "Hyperliquid Trading Agent",
		Description: "AI-powered trading agent for Hyperliquid",
		Services: []application.Service{
			application.NewService(appService),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	// ---------------------------------------------------------------
	// 13. Create main window.
	// ---------------------------------------------------------------
	wailsApp.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  "Hyperliquid Trading Agent",
		Width:  1280,
		Height: 800,
		BackgroundColour: application.NewRGB(10, 12, 20),
		URL:              "/",
	})

	// ---------------------------------------------------------------
	// 14. Graceful shutdown on SIGINT / SIGTERM.
	// ---------------------------------------------------------------
	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh
		log.Println("[main] shutting down...")
		engine.Stop()
		marketData.Stop()
		dataFeedSvc.Stop()
	}()

	// ---------------------------------------------------------------
	// 15. Run the application.
	// ---------------------------------------------------------------
	if err := wailsApp.Run(); err != nil {
		log.Fatal(err)
	}
}

// =========================================================================
// Interface adapters — satisfy app's service interfaces with real types.
// =========================================================================

// ---- EngineAdapter ----

type engineAdapter struct{ e *core.Engine }

func (a engineAdapter) Start(ctx context.Context) error            { return a.e.Start(ctx) }
func (a engineAdapter) Stop()                                       { a.e.Stop() }
func (a engineAdapter) Pause() error                                { return a.e.Pause() }
func (a engineAdapter) Resume() error                               { return a.e.Resume() }
func (a engineAdapter) SetManualMode(enabled bool)                  { a.e.SetManualMode(enabled) }
func (a engineAdapter) IsRunning() bool                             { return a.e.IsRunning() }
func (a engineAdapter) GetStatus() *config.AgentStatus              { return a.e.GetStatus() }
func (a engineAdapter) UpdateScannerConfig(c *config.ScannerConfig) { a.e.UpdateScannerConfig(c) }
func (a engineAdapter) UpdateRiskConfig(c *config.RiskConfig)       { a.e.UpdateRiskConfig(c) }
func (a engineAdapter) UpdateAIConfig(c *config.AIConfig)           { a.e.UpdateAIConfig(c) }
func (a engineAdapter) TestAIConnection(ctx context.Context) error   { return a.e.TestAIConnection(ctx) }
func (a engineAdapter) GetLastError() string                        { return a.e.GetLastError() }

// ---- MarketDataAdapter ----

type marketDataAdapter struct{ s *core.MarketDataService }

func (a marketDataAdapter) GetSnapshot() *config.MarketSnapshot { return a.s.GetSnapshot() }

// ---- AccountAdapter ----

type accountAdapter struct{ s *core.AccountService }

func (a accountAdapter) GetPositions() []config.Position           { return a.s.GetPositions() }
func (a accountAdapter) SetAddress(addr string)                    { a.s.SetAddress(addr) }
func (a accountAdapter) GetAddress() string                        { return a.s.GetAddress() }
func (a accountAdapter) GetState() *app.AccountStateSnapshot {
	state := a.s.GetState()
	return &app.AccountStateSnapshot{
		Balance:         state.Balance,
		AvailableMargin: state.AvailableMargin,
		TotalPnL:        state.TotalPnl,
		TodayPnL:        state.TodayPnl,
	}
}

// ---- RiskAdapter ----

type riskAdapter struct{ r *core.RiskManager }

func (a riskAdapter) GetConfig() *config.RiskConfig     { return a.r.GetConfig() }
func (a riskAdapter) UpdateConfig(c *config.RiskConfig)  { a.r.UpdateConfig(c) }
func (a riskAdapter) ResetCircuitBreaker()               { a.r.ResetCircuitBreaker() }
func (a riskAdapter) ResetDaily()                        { a.r.ResetDaily() }

// ---- OrderAdapter ----

type orderAdapter struct{ o *core.OrderManager }

func (a orderAdapter) CancelOrder(ctx context.Context, coin string, id int64) error {
	return a.o.CancelOrder(ctx, coin, id)
}
func (a orderAdapter) ClosePosition(ctx context.Context, coin string) error {
	return a.o.ClosePosition(ctx, coin)
}

// ---- ScannerAdapter ----

type scannerAdapter struct{ s *scanner.Scanner }

func (a scannerAdapter) UpdateConfig(c *config.ScannerConfig) { a.s.UpdateConfig(c) }

// ---- SessionAdapter ----

type sessionAdapter struct {
	sm      *wallet.SessionManager
	account *core.AccountService
	db      *sql.DB
}

func (a sessionAdapter) IsConnected() bool { return a.sm.IsConnected() }
func (a sessionAdapter) GetAddress() string { return a.sm.GetAddress() }

func (a sessionAdapter) SaveSessionByAddress(address string) error {
	if err := a.sm.SaveSessionByAddress(address); err != nil {
		return err
	}
	a.account.SetAddress(address)
	db.InsertLog(a.db, "INFO", "Wallet session saved: "+address)
	return nil
}

func (a sessionAdapter) DeleteSession() error {
	db.InsertLog(a.db, "INFO", "Wallet disconnected")
	return a.sm.DeleteSession()
}

// =========================================================================
// Config helpers.
// =========================================================================

func loadOrDefault[T any](database *sql.DB, key string, defaultVal T) *T {
	cfg := new(T)
	if err := db.LoadConfig(database, key, cfg); err != nil {
		log.Printf("[main] using defaults for config %s (%v)", key, err)
		copy := defaultVal
		return &copy
	}
	return cfg
}

func saveIfNew(database *sql.DB, key string, cfg interface{}) {
	var exists int
	_ = database.QueryRow("SELECT COUNT(*) FROM config WHERE key = ?", key).Scan(&exists)
	if exists > 0 {
		return
	}
	if err := db.SaveConfig(database, key, cfg); err != nil {
		log.Printf("[main] failed to persist initial config %s: %v", key, err)
	}
}

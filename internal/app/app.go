package app

import (
	"context"
	"database/sql"
	"encoding/hex"
	"fmt"
	"sync"
	"time"

	"hyperliquid-agent/internal/config"
	"hyperliquid-agent/internal/db"
	"hyperliquid-agent/internal/exchange"
	"hyperliquid-agent/internal/wallet"
)

// ---------------------------------------------------------------------------
// Service interfaces — decouple the app layer from concrete implementations.
// Real implementations are wired in main.go.
// ---------------------------------------------------------------------------

// EngineService wraps the core trading engine.
type EngineService interface {
	Start(ctx context.Context) error
	Stop()
	Pause() error
	Resume() error
	SetManualMode(enabled bool)
	IsRunning() bool
	GetStatus() *config.AgentStatus
	UpdateScannerConfig(cfg *config.ScannerConfig)
	UpdateRiskConfig(cfg *config.RiskConfig)
	UpdateAIConfig(cfg *config.AIConfig)
	TestAIConnection(ctx context.Context) error
	GetLastError() string
}

// MarketDataService wraps market data operations.
type MarketDataService interface {
	GetSnapshot() *config.MarketSnapshot
}

// AccountService wraps account state operations.
type AccountService interface {
	GetPositions() []config.Position
	SetAddress(address string)
	GetAddress() string
	GetState() *AccountStateSnapshot
}

// AccountStateSnapshot is a simplified view of account state for the frontend.
type AccountStateSnapshot struct {
	Balance         float64
	AvailableMargin float64
	TotalPnL        float64
	TodayPnL        float64
}

// RiskService wraps risk management.
type RiskService interface {
	GetConfig() *config.RiskConfig
	UpdateConfig(cfg *config.RiskConfig)
	ResetCircuitBreaker()
	ResetDaily()
}

// OrderService wraps order management.
type OrderService interface {
	CancelOrder(ctx context.Context, coin string, orderID int64) error
	ClosePosition(ctx context.Context, coin string) error
}

// ScannerService wraps the market scanner.
type ScannerService interface {
	UpdateConfig(cfg *config.ScannerConfig)
}

// SessionManager wraps wallet session operations.
type SessionManager interface {
	IsConnected() bool
	GetAddress() string
	SaveSessionByAddress(address string) error
	DeleteSession() error
}

// ---------------------------------------------------------------------------
// App — the Wails v3 service bridging frontend and backend.
// ---------------------------------------------------------------------------

type App struct {
	mu       sync.Mutex
	db       *sql.DB
	logs     []config.LogEntry
	exClient *exchange.Client

	engine     EngineService
	market     MarketDataService
	account    AccountService
	risk       RiskService
	orderMgr   OrderService
	scanner    ScannerService
	sessionMgr SessionManager
}

// NewApp creates a new App service instance.
func NewApp(
	database *sql.DB,
	client *exchange.Client,
	engine EngineService,
	market MarketDataService,
	account AccountService,
	risk RiskService,
	orderMgr OrderService,
	scanner ScannerService,
	sessionMgr SessionManager,
) *App {
	return &App{
		db:         database,
		exClient:   client,
		engine:     engine,
		market:     market,
		account:    account,
		risk:       risk,
		orderMgr:   orderMgr,
		scanner:    scanner,
		sessionMgr: sessionMgr,
		logs:       make([]config.LogEntry, 0),
	}
}

// =========================================================================
// Agent Control
// =========================================================================

// StartAgent starts the trading engine.
func (a *App) StartAgent() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.engine == nil {
		return fmt.Errorf("engine not initialized")
	}
	if err := a.engine.Start(context.Background()); err != nil {
		a.addLog("ERROR", "Failed to start agent: "+err.Error())
		return err
	}
	a.addLog("INFO", "Agent started successfully")
	return nil
}

// StopAgent stops the trading engine.
func (a *App) StopAgent() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.engine == nil {
		return fmt.Errorf("engine not initialized")
	}
	a.engine.Stop()
	a.addLog("INFO", "Agent stopped")
	return nil
}

// GetAgentStatus returns the current agent status from the engine.
func (a *App) GetAgentStatus() *config.AgentStatus {
	if a.engine == nil {
		return &config.AgentStatus{Running: false, State: config.EngineStateStopped}
	}
	return a.engine.GetStatus()
}

// PauseAgent pauses the trading engine. Market data collection continues.
func (a *App) PauseAgent() error {
	if a.engine == nil {
		return fmt.Errorf("engine not initialized")
	}
	if err := a.engine.Pause(); err != nil {
		a.addLog("ERROR", "Failed to pause agent: "+err.Error())
		return err
	}
	a.addLog("INFO", "Agent paused")
	return nil
}

// ResumeAgent resumes a paused engine.
func (a *App) ResumeAgent() error {
	if a.engine == nil {
		return fmt.Errorf("engine not initialized")
	}
	if err := a.engine.Resume(); err != nil {
		a.addLog("ERROR", "Failed to resume agent: "+err.Error())
		return err
	}
	a.addLog("INFO", "Agent resumed")
	return nil
}

// SetManualMode enables or disables manual mode where trades require user approval.
func (a *App) SetManualMode(enabled bool) error {
	if a.engine == nil {
		return fmt.Errorf("engine not initialized")
	}
	a.engine.SetManualMode(enabled)
	if enabled {
		a.addLog("INFO", "Manual mode enabled: trades require user approval")
	} else {
		a.addLog("INFO", "Manual mode disabled: auto-execution active")
	}
	return nil
}

// =========================================================================
// Wallet
// =========================================================================

// GetWalletStatus returns the current wallet connection state.
func (a *App) GetWalletStatus() map[string]interface{} {
	connected := false
	address := ""
	if a.sessionMgr != nil {
		connected = a.sessionMgr.IsConnected()
		address = a.sessionMgr.GetAddress()
	}

	network := "testnet"
	netCfg := a.GetNetworkConfig()
	if netCfg.Network != "" {
		network = netCfg.Network
	}

	return map[string]interface{}{
		"connected": connected,
		"address":   address,
		"network":   network,
	}
}

// SaveWalletSession persists the wallet address after a successful connection.
// This is called by the frontend after MetaMask / WalletConnect / manual entry.
func (a *App) SaveWalletSession(address string) error {
	if address == "" {
		return fmt.Errorf("address cannot be empty")
	}
	if a.sessionMgr != nil {
		if err := a.sessionMgr.SaveSessionByAddress(address); err != nil {
			return fmt.Errorf("failed to save wallet session: %w", err)
		}
	}
	if a.account != nil {
		a.account.SetAddress(address)
	}
	a.addLog("INFO", "Wallet connected: "+address)
	return nil
}

// DisconnectWallet clears the stored wallet session.
func (a *App) DisconnectWallet() error {
	if a.sessionMgr != nil {
		if err := a.sessionMgr.DeleteSession(); err != nil {
			return fmt.Errorf("failed to disconnect wallet: %w", err)
		}
	}
	a.addLog("INFO", "Wallet disconnected")
	return nil
}

// =========================================================================
// Signing Bridge — Go requests signatures from the frontend wallet
// =========================================================================

// SignerService wraps EIP-712 typed data construction for Hyperliquid actions.
type SignerService interface {
	BuildOrderTypedData(actionHash []byte) (*wallet.TypedDataPayload, error)
	BuildAgentApprovalTypedData(agentAddress, agentName string, nonce int64) (*wallet.TypedDataPayload, error)
	BuildUsdTransferTypedData(destination string, amount string, nonce int64) (*wallet.TypedDataPayload, error)
	IsMainnet() bool
}

// signingRequest holds state for an in-flight signing request.
type signingRequest struct {
	typedDataJSON string
	resultCh      chan string // receives the signature JSON
	errCh         chan error
}

// App signing bridge fields.
type signingBridge struct {
	mu       sync.Mutex
	signer   SignerService
	pending  *signingRequest
}

var signing = &signingBridge{}

// SetSigner sets the signer service for the signing bridge.
// Called during app initialization in main.go.
func (a *App) SetSigner(s SignerService) {
	signing.mu.Lock()
	defer signing.mu.Unlock()
	signing.signer = s
}

// BuildOrderActionHash computes the action hash and builds the EIP-712 typed data
// for an order. The frontend calls this to get the payload for MetaMask signing.
//
// Parameters:
//   - msgpackDataHex: hex-encoded msgpack-serialized order action bytes
//   - vaultAddress: vault address or empty string
//   - nonce: timestamp-based nonce
//
// Returns JSON string of the TypedDataPayload, ready for eth_signTypedData_v4.
func (a *App) BuildOrderActionHash(msgpackDataHex string, vaultAddress string, nonce int64) (string, error) {
	signing.mu.Lock()
	defer signing.mu.Unlock()

	if signing.signer == nil {
		return "", fmt.Errorf("signer not initialized — call SetSigner first")
	}

	msgpackBytes, err := hex.DecodeString(msgpackDataHex)
	if err != nil {
		return "", fmt.Errorf("decode msgpack data hex: %w", err)
	}

	actionHash := wallet.ComputeActionHash(msgpackBytes, vaultAddress, nonce)

	payload, err := signing.signer.BuildOrderTypedData(actionHash)
	if err != nil {
		return "", fmt.Errorf("build order typed data: %w", err)
	}

	return payload.ToJSON()
}

// BuildApproveAgentTypedData builds typed data for agent approval.
// Returns JSON string for the frontend to pass to eth_signTypedData_v4.
func (a *App) BuildApproveAgentTypedData(agentAddress string, agentName string, nonce int64) (string, error) {
	signing.mu.Lock()
	defer signing.mu.Unlock()

	if signing.signer == nil {
		return "", fmt.Errorf("signer not initialized")
	}

	payload, err := signing.signer.BuildAgentApprovalTypedData(agentAddress, agentName, nonce)
	if err != nil {
		return "", fmt.Errorf("build agent approval typed data: %w", err)
	}

	return payload.ToJSON()
}

// BuildUsdTransferTypedData builds typed data for USD transfers.
// Returns JSON string for the frontend to pass to eth_signTypedData_v4.
func (a *App) BuildUsdTransferTypedData(destination string, amount string, nonce int64) (string, error) {
	signing.mu.Lock()
	defer signing.mu.Unlock()

	if signing.signer == nil {
		return "", fmt.Errorf("signer not initialized")
	}

	payload, err := signing.signer.BuildUsdTransferTypedData(destination, amount, nonce)
	if err != nil {
		return "", fmt.Errorf("build usd transfer typed data: %w", err)
	}

	return payload.ToJSON()
}

// SubmitSignature receives a signed result from the frontend and completes
// a pending signing request. This is called asynchronously after the user
// approves the signature in MetaMask.
//
// Parameters:
//   - signatureJSON: JSON with {r, s, v} fields (hex-encoded)
func (a *App) SubmitSignature(signatureJSON string) error {
	signing.mu.Lock()
	defer signing.mu.Unlock()

	if signing.pending == nil {
		return fmt.Errorf("no pending signing request")
	}

	// Validate signature format
	_, err := wallet.ParseSignature(signatureJSON)
	if err != nil {
		// Send error to the waiting goroutine
		signing.pending.errCh <- fmt.Errorf("invalid signature: %w", err)
		signing.pending = nil
		return err
	}

	signing.pending.resultCh <- signatureJSON
	signing.pending = nil
	return nil
}

// CancelSigning cancels a pending signing request (e.g. user rejected).
func (a *App) CancelSigning() error {
	signing.mu.Lock()
	defer signing.mu.Unlock()

	if signing.pending == nil {
		return fmt.Errorf("no pending signing request")
	}

	signing.pending.errCh <- fmt.Errorf("signing cancelled by user")
	signing.pending = nil
	return nil
}

// RequestSignature initiates a signing request from the Go backend.
// This is called internally (not from frontend) when the engine needs
// a signature for an order/cancel/transfer action.
//
// The method blocks until the frontend calls SubmitSignature or CancelSigning,
// or until the timeout expires.
//
// Parameters:
//   - typedDataJSON: JSON of the TypedDataPayload to sign
//   - timeoutSeconds: max seconds to wait for the signature
//
// Returns the raw signature hex string (0x-prefixed, 65 bytes).
func (a *App) RequestSignature(typedDataJSON string, timeoutSeconds int) (string, error) {
	signing.mu.Lock()
	if signing.pending != nil {
		signing.mu.Unlock()
		return "", fmt.Errorf("another signing request is already in progress")
	}

	req := &signingRequest{
		typedDataJSON: typedDataJSON,
		resultCh:      make(chan string, 1),
		errCh:         make(chan error, 1),
	}
	signing.pending = req
	signing.mu.Unlock()

	// The caller (engine or other Go code) should also emit a Wails event
	// to notify the frontend. But since Wails v3 event emission requires
	// the application context, this is a best-effort internal method.
	// The frontend polls or gets notified via the typedDataJSON.

	timeout := time.Duration(timeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 60 * time.Second
	}

	select {
	case sig := <-req.resultCh:
		return sig, nil
	case err := <-req.errCh:
		return "", err
	case <-time.After(timeout):
		signing.mu.Lock()
		signing.pending = nil
		signing.mu.Unlock()
		return "", fmt.Errorf("signing request timed out after %v", timeout)
	}
}

// GetPendingSignRequest returns the typed data JSON for the current
// pending signing request, or empty string if none is pending.
// The frontend calls this to detect if a signature is needed.
func (a *App) GetPendingSignRequest() (string, error) {
	signing.mu.Lock()
	defer signing.mu.Unlock()

	if signing.pending == nil {
		return "", nil
	}

	return signing.pending.typedDataJSON, nil
}

// =========================================================================
// Config CRUD
// =========================================================================

// GetAIConfig loads the AI configuration from the database.
func (a *App) GetAIConfig() config.AIConfig {
	cfg := config.AIConfig{}
	if a.db != nil {
		_ = db.LoadConfig(a.db, db.ConfigKeyAIConfig, &cfg)
	}
	return cfg
}

// SaveAIConfig persists the AI configuration to the database and
// propagates changes to the AI provider and agent models at runtime.
func (a *App) SaveAIConfig(cfg *config.AIConfig) error {
	if cfg == nil {
		return fmt.Errorf("config is nil")
	}
	if err := db.SaveConfig(a.db, db.ConfigKeyAIConfig, cfg); err != nil {
		return fmt.Errorf("failed to save AI config: %w", err)
	}
	// Propagate to engine → provider + agent models (hot reload).
	if a.engine != nil {
		a.engine.UpdateAIConfig(cfg)
	}
	a.addLog("INFO", fmt.Sprintf("AI configuration saved (model=%s)", cfg.Model))
	return nil
}

// TestAIConnection validates the AI configuration and performs a real
// API probe (a minimal chat request) via the engine's provider.
func (a *App) TestAIConnection(cfg *config.AIConfig) error {
	if cfg == nil {
		return fmt.Errorf("config is nil")
	}
	if cfg.Provider == "" {
		return fmt.Errorf("provider is required")
	}
	if cfg.BaseURL == "" {
		return fmt.Errorf("base URL is required")
	}
	if cfg.APIKey == "" {
		return fmt.Errorf("API key is required")
	}
	if cfg.Model == "" {
		return fmt.Errorf("model is required")
	}

	// Propagate config to engine so the provider picks up the new API key
	// before testing.
	if a.engine != nil {
		a.engine.UpdateAIConfig(cfg)
		if err := a.engine.TestAIConnection(context.Background()); err != nil {
			return fmt.Errorf("API probe failed: %w", err)
		}
	}
	return nil
}

// GetScannerConfig loads the scanner configuration.
func (a *App) GetScannerConfig() config.ScannerConfig {
	cfg := config.ScannerConfig{}
	if a.db != nil {
		_ = db.LoadConfig(a.db, db.ConfigKeyScannerConfig, &cfg)
	}
	return cfg
}

// SaveScannerConfig persists the scanner configuration.
func (a *App) SaveScannerConfig(cfg *config.ScannerConfig) error {
	if cfg == nil {
		return fmt.Errorf("config is nil")
	}
	if err := db.SaveConfig(a.db, db.ConfigKeyScannerConfig, cfg); err != nil {
		return fmt.Errorf("failed to save scanner config: %w", err)
	}
	if a.scanner != nil {
		a.scanner.UpdateConfig(cfg)
	}
	if a.engine != nil {
		a.engine.UpdateScannerConfig(cfg)
	}
	a.addLog("INFO", "Scanner configuration saved")
	return nil
}

// GetRiskConfig loads the risk configuration.
func (a *App) GetRiskConfig() config.RiskConfig {
	cfg := config.RiskConfig{}
	if a.db != nil {
		_ = db.LoadConfig(a.db, db.ConfigKeyRiskConfig, &cfg)
	}
	return cfg
}

// SaveRiskConfig persists the risk configuration.
func (a *App) SaveRiskConfig(cfg *config.RiskConfig) error {
	if cfg == nil {
		return fmt.Errorf("config is nil")
	}
	if err := db.SaveConfig(a.db, db.ConfigKeyRiskConfig, cfg); err != nil {
		return fmt.Errorf("failed to save risk config: %w", err)
	}
	if a.risk != nil {
		a.risk.UpdateConfig(cfg)
	}
	if a.engine != nil {
		a.engine.UpdateRiskConfig(cfg)
	}
	a.addLog("INFO", "Risk configuration saved")
	return nil
}

// GetNetworkConfig loads the network configuration.
func (a *App) GetNetworkConfig() config.NetworkConfig {
	cfg := config.NetworkConfig{}
	if a.db != nil {
		_ = db.LoadConfig(a.db, db.ConfigKeyNetworkConfig, &cfg)
	}
	return cfg
}

// SaveNetworkConfig persists the network configuration and reinitializes
// the exchange client if the network has changed.
func (a *App) SaveNetworkConfig(cfg *config.NetworkConfig) error {
	if cfg == nil {
		return fmt.Errorf("config is nil")
	}

	existing := a.GetNetworkConfig()
	if existing.Network != "" && existing.Network != cfg.Network {
		// Network changed — reinitialize exchange client.
		if a.exClient != nil {
			if err := a.exClient.UpdateNetwork(context.Background(), cfg.Network); err != nil {
				a.addLog("ERROR", fmt.Sprintf("Failed to switch network to %s: %v", cfg.Network, err))
				return fmt.Errorf("failed to switch network to %s: %w", cfg.Network, err)
			}
		}
		a.addLog("WARN", "Network switched to "+cfg.Network+" — WebSocket connections must be re-established")
	}

	if err := db.SaveConfig(a.db, db.ConfigKeyNetworkConfig, cfg); err != nil {
		return fmt.Errorf("failed to save network config: %w", err)
	}
	a.addLog("INFO", "Network configuration saved to "+cfg.Network)
	return nil
}

// =========================================================================
// Scanner & Market Data
// =========================================================================

// GetScannerResults returns the latest scan results from the engine status.
func (a *App) GetScannerResults() []config.ScannedCoin {
	if a.engine == nil {
		return nil
	}
	status := a.engine.GetStatus()
	if status == nil {
		return nil
	}
	return status.ScannerResults
}

// GetCandles fetches OHLCV candles. Returns empty until real market data
// integration is complete.
func (a *App) GetCandles(coin string, interval string, limit int) []config.Candle {
	// TODO: implement candle fetching from exchange or local cache.
	return nil
}

// =========================================================================
// Orders & Positions
// =========================================================================

// GetOpenPositions returns the currently open positions.
func (a *App) GetOpenPositions() []config.Position {
	if a.account == nil {
		return nil
	}
	return a.account.GetPositions()
}

// GetTradeHistory returns paginated trade history.
func (a *App) GetTradeHistory(page int, limit int) []config.Trade {
	if a.db == nil {
		return nil
	}
	if limit <= 0 {
		limit = 50
	}
	offset := page * limit
	trades, err := db.QueryTrades(a.db, db.QueryTradesParams{
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		a.addLog("ERROR", fmt.Sprintf("Failed to fetch trade history: %v", err))
		return nil
	}
	return trades
}

// GetOrderHistory returns paginated order history.
func (a *App) GetOrderHistory(page int, limit int) []config.Order {
	if a.db == nil {
		return nil
	}
	if limit <= 0 {
		limit = 50
	}
	orders, err := db.GetOpenOrders(a.db)
	if err != nil {
		a.addLog("ERROR", fmt.Sprintf("Failed to fetch order history: %v", err))
		return nil
	}
	_ = page // db.GetOpenOrders doesn't support pagination yet.
	return orders
}

// CancelOrder cancels an open order by coin and order ID.
func (a *App) CancelOrder(coin string, orderID int64) error {
	if a.orderMgr == nil {
		return fmt.Errorf("order manager not available")
	}
	if err := a.orderMgr.CancelOrder(context.Background(), coin, orderID); err != nil {
		return fmt.Errorf("failed to cancel order %d for %s: %w", orderID, coin, err)
	}
	a.addLog("INFO", fmt.Sprintf("Cancelled order %d for %s", orderID, coin))
	return nil
}

// ClosePosition closes an open position for the given coin.
func (a *App) ClosePosition(coin string) error {
	if a.orderMgr == nil {
		return fmt.Errorf("order manager not available")
	}
	if err := a.orderMgr.ClosePosition(context.Background(), coin); err != nil {
		return fmt.Errorf("failed to close position for %s: %w", coin, err)
	}
	a.addLog("INFO", "Closed position for "+coin)
	return nil
}

// =========================================================================
// Logs
// =========================================================================

// GetLogs returns log entries filtered by level. An empty level means all.
func (a *App) GetLogs(level string, limit int) []config.LogEntry {
	if a.db != nil {
		entries, err := db.QueryLogs(a.db, level, limit)
		if err == nil {
			// Reverse to chronological order.
			for i, j := 0, len(entries)-1; i < j; i, j = i+1, j-1 {
				entries[i], entries[j] = entries[j], entries[i]
			}
			return entries
		}
	}

	// Fallback to in-memory logs.
	a.mu.Lock()
	defer a.mu.Unlock()

	var filtered []config.LogEntry
	for i := len(a.logs) - 1; i >= 0; i-- {
		entry := a.logs[i]
		if level == "" || level == "All" || entry.Level == level {
			filtered = append(filtered, entry)
		}
		if len(filtered) >= limit && limit > 0 {
			break
		}
	}
	for i, j := 0, len(filtered)-1; i < j; i, j = i+1, j-1 {
		filtered[i], filtered[j] = filtered[j], filtered[i]
	}
	return filtered
}

// ClearLogs removes all log entries from memory and database.
func (a *App) ClearLogs() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.logs = nil
	if a.db != nil {
		return db.ClearLogs(a.db)
	}
	return nil
}

// =========================================================================
// Multi-Agent Decision Ledger (Agents / Weights / Ledger pages)
// =========================================================================

// AgentStatusInfo aggregates one voting agent's dashboard card data.
type AgentStatusInfo struct {
	Agent         string              `json:"agent"`
	LastVote      *db.AgentVoteRecord `json:"last_vote"`
	TotalVotes    int                 `json:"total_votes"`
	VetoCount     int                 `json:"veto_count"`
	CurrentWeight float64             `json:"current_weight"`
	CurrentSharpe float64             `json:"current_sharpe"`
}

// GetDecisionCycles returns paginated decision cycles, newest first.
func (a *App) GetDecisionCycles(page int, limit int) []db.DecisionCycle {
	if a.db == nil {
		return nil
	}
	if limit <= 0 {
		limit = 50
	}
	cycles, err := db.QueryDecisionCycles(a.db, limit, page*limit)
	if err != nil {
		a.addLog("ERROR", fmt.Sprintf("Failed to fetch decision cycles: %v", err))
		return nil
	}
	return cycles
}

// GetAgentVotesForCycle returns all agent votes for one decision cycle.
func (a *App) GetAgentVotesForCycle(cycleID string) []db.AgentVoteRecord {
	if a.db == nil || cycleID == "" {
		return nil
	}
	votes, err := db.GetAgentVotesForCycle(a.db, cycleID)
	if err != nil {
		a.addLog("ERROR", fmt.Sprintf("Failed to fetch votes for cycle %s: %v", cycleID, err))
		return nil
	}
	return votes
}

// GetLatestCycleVotes returns the votes of the most recent decision cycle,
// used by the Agents page "current round" table.
func (a *App) GetLatestCycleVotes() []db.AgentVoteRecord {
	if a.db == nil {
		return nil
	}
	cycles, err := db.QueryDecisionCycles(a.db, 1, 0)
	if err != nil || len(cycles) == 0 {
		return nil
	}
	return a.GetAgentVotesForCycle(cycles[0].CycleID)
}

// GetVetoedCycles returns decision cycles that were vetoed, newest first.
func (a *App) GetVetoedCycles(limit int) []db.DecisionCycle {
	if a.db == nil {
		return nil
	}
	cycles, err := db.GetVetoedCycles(a.db, limit)
	if err != nil {
		a.addLog("ERROR", fmt.Sprintf("Failed to fetch vetoed cycles: %v", err))
		return nil
	}
	return cycles
}

// GetWeightHistory returns all weekly Sharpe/weight snapshots, newest week first.
func (a *App) GetWeightHistory() []db.WeightSnapshot {
	if a.db == nil {
		return nil
	}
	history, err := db.GetAllWeightsHistory(a.db)
	if err != nil {
		a.addLog("ERROR", fmt.Sprintf("Failed to fetch weight history: %v", err))
		return nil
	}
	return history
}

// GetAgentStatuses returns per-agent aggregates (last vote, totals, current
// weight and Sharpe) for the Agents page status cards. Always returns all
// five voting agents; agents without data yet get zero values and the
// cold-start equal weight.
func (a *App) GetAgentStatuses() []AgentStatusInfo {
	if a.db == nil {
		return nil
	}

	statsByAgent := make(map[string]db.AgentVoteStats)
	if stats, err := db.GetAgentVoteStats(a.db); err == nil {
		for _, s := range stats {
			statsByAgent[s.Agent] = s
		}
	}

	// Latest weights; equal weights on cold start (plan §6).
	weightByAgent := make(map[string]db.WeightSnapshot)
	if weights, err := db.GetLatestWeights(a.db); err == nil {
		for _, w := range weights {
			weightByAgent[w.Agent] = w
		}
	}

	result := make([]AgentStatusInfo, 0, len(db.VotingAgents))
	for _, agent := range db.VotingAgents {
		info := AgentStatusInfo{
			Agent:         agent,
			TotalVotes:    statsByAgent[agent].TotalVotes,
			VetoCount:     statsByAgent[agent].VetoCount,
			CurrentWeight: 1.0 / float64(len(db.VotingAgents)),
		}
		if w, ok := weightByAgent[agent]; ok {
			info.CurrentWeight = w.Weight
			info.CurrentSharpe = w.SharpeRatio
		}
		if votes, err := db.GetRecentVotesByAgent(a.db, agent, 1); err == nil && len(votes) > 0 {
			v := votes[0]
			info.LastVote = &v
		}
		result = append(result, info)
	}
	return result
}

// =========================================================================
// Internal helpers
// =========================================================================

func (a *App) addLog(level, message string) {
	entry := config.LogEntry{
		Timestamp: time.Now().Format(time.RFC3339),
		Level:     level,
		Message:   message,
	}
	a.logs = append(a.logs, entry)
	if len(a.logs) > 5000 {
		a.logs = a.logs[len(a.logs)-1000:]
	}
	// Also persist to DB.
	if a.db != nil {
		_ = db.InsertLog(a.db, level, message)
	}
}

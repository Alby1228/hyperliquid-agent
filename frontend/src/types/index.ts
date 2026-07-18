// TypeScript interfaces matching the Go config types in internal/config/types.go.

export interface AIConfig {
  provider: string;
  base_url: string;
  api_key: string;
  model: string;
  light_model: string;
  system_prompt: string;
  temperature: number;
  max_tokens: number;
}

export interface ScannerConfig {
  weight_new_listing: number;
  weight_volatility: number;
  weight_volume_surge: number;
  weight_funding_extreme: number;
  weight_market_cap: number;
  weight_liquidity: number;
  weight_listing_age: number;
  min_daily_volume_usd: number;
  new_listing_max_hours: number;
  volume_surge_multiplier: number;
  funding_rate_threshold: number;
  max_market_cap_usd: number;
  top_n_candidates: number;
  scan_interval_seconds: number;
  decision_interval_minutes: number;
  allowed_coins: string[];
  blocked_coins: string[];
  min_score_threshold: number;
}

export interface RiskConfig {
  position_size_usd: number;
  max_position_pct: number;
  max_total_exposure_pct: number;
  max_concurrent_positions: number;
  default_leverage: number;
  max_leverage: number;
  stop_loss_pct: number;
  take_profit_pct: number;
  trailing_stop_pct: number;
  daily_drawdown_limit_pct: number;
  weekly_drawdown_limit_pct: number;
  max_slippage_pct: number;
  cooldown_minutes: number;
  max_daily_trades: number;
}

export interface NetworkConfig {
  network: string; // "testnet" | "mainnet"
}

export type EngineState = 'stopped' | 'running' | 'paused' | 'error';

export interface AgentStatus {
  running: boolean;
  state: EngineState;
  address: string;
  balance: number;
  available_margin: number;
  total_pnl: number;
  today_pnl: number;
  today_drawdown: number;
  drawdown_limit: number;
  is_circuit_breaker: boolean;
  open_positions: Position[];
  scanner_results: ScannedCoin[];
  last_tick_time: string;
  today_trade_count: number;
  uptime: string;
  total_ticks: number;
  successful_ticks: number;
  failed_ticks: number;
  manual_mode: boolean;
}

export interface Position {
  coin: string;
  direction: string; // "long" | "short"
  size: number;
  entry_price: number;
  current_price: number;
  leverage: number;
  pnl: number;
  pnl_pct: number;
  stop_loss: number;
  take_profit: number;
}

export interface ScannedCoin {
  coin: string;
  score: number;
  factor_scores: Record<string, number>;
  price: number;
  change_24h: number;
  volume_24h: number;
  open_interest: number;
  funding_rate: number;
  market_cap: number;
  hours_since_listed: number;
  ai_reasoning?: string;
}

export interface TradeDecision {
  action: string; // "open_long" | "open_short" | "close" | "hold"
  coin: string;
  size: number;
  leverage: number;
  entry_price: number;
  stop_loss: number;
  take_profit: number;
  confidence: number;
  reasoning: string;
}

export interface Trade {
  id: number;
  coin: string;
  direction: string;
  size: number;
  price: number;
  leverage: number;
  pnl: number;
  status: string; // "open" | "closed"
  ai_reason: string;
  opened_at: string;
  closed_at?: string;
}

export interface Order {
  id: number;
  coin: string;
  direction: string;
  type: string; // "limit" | "market" | "stop_loss" | "take_profit"
  size: number;
  price: number;
  status: string; // "open" | "filled" | "cancelled"
  created_at: string;
}

export interface LogEntry {
  timestamp: string;
  level: string; // "INFO" | "WARN" | "ERROR"
  message: string;
  data?: string;
}

export interface Candle {
  time: number;
  open: number;
  high: number;
  low: number;
  close: number;
  volume: number;
}

export interface CoinData {
  name: string;
  mid_price: number;
  mark_price: number;
  oracle_price: number;
  change_24h: number;
  high_24h: number;
  low_24h: number;
  volume_24h: number;
  open_interest: number;
  funding_rate: number;
  sz_decimals: number;
  max_leverage: number;
  is_delisted: boolean;
  last_listing_time: number;
}

export interface MarketSnapshot {
  coins: Record<string, CoinData>;
}

// === Multi-Agent Types ===

export interface AgentVote {
  agent: string;           // "tech"|"derivatives"|"sentiment"|"onchain"|"risk"
  direction: string;       // "long"|"short"|"flat"
  confidence: number;      // 0-1
  size_fraction: number;   // 0-1
  veto: boolean;
  veto_reason: string;
  rationale: string;
  entry_price: number;
}

export interface ChiefDecision {
  action: string;          // "open_long"|"open_short"|"close"|"hold"
  size_fraction: number;
  rationale: string;
}

export interface DecisionCycle {
  cycle_id: string;
  symbol: string;
  timestamp: number;
  trigger: string;
  consensus_met: boolean;
  consensus_direction: string;
  vetoed: boolean;
  weighted_score: number;
  chief_action: string;
  chief_size_fraction: number;
  chief_rationale: string;
  order_result: string;
  created_at: number;
}

export interface AgentVoteRecord {
  id: number;
  cycle_id: string;
  agent: string;
  direction: string;
  confidence: number;
  size_fraction: number;
  veto: boolean;
  veto_reason: string;
  rationale: string;
  virtual_pnl: number;
  entry_price: number;
  exit_price: number;
  created_at: number;
}

export interface WeightSnapshot {
  id: number;
  week_start: string;
  agent: string;
  sharpe_ratio: number;
  weight: number;
  non_flat_count: number;
  mean_return: number;
  std_return: number;
  created_at: number;
}

export interface AgentStatusInfo {
  agent: string;
  last_vote: AgentVote | null;
  total_votes: number;
  veto_count: number;
  current_weight: number;
  current_sharpe: number;
}

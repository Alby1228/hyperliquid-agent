import { create } from 'zustand';
import type {
  AgentStatus,
  ScannedCoin,
  Position,
  LogEntry,
  AIConfig,
  ScannerConfig,
  RiskConfig,
  NetworkConfig,
  Order,
  Trade,
} from '../types';

interface AppState {
  // Agent
  agentRunning: boolean;
  agentStatus: AgentStatus | null;

  // Wallet
  walletConnected: boolean;
  walletAddress: string;
  walletNetwork: string;

  // Scanner
  scannerResults: ScannedCoin[];

  // Positions & Orders
  openPositions: Position[];
  activeOrders: Order[];
  tradeHistory: Trade[];

  // Configs (cached locally)
  aiConfig: AIConfig | null;
  scannerConfig: ScannerConfig | null;
  riskConfig: RiskConfig | null;
  networkConfig: NetworkConfig | null;

  // Logs
  logs: LogEntry[];

  // Actions
  setAgentRunning: (running: boolean) => void;
  setAgentStatus: (status: AgentStatus) => void;
  setWalletConnected: (connected: boolean, address?: string, network?: string) => void;
  setScannerResults: (results: ScannedCoin[]) => void;
  setOpenPositions: (positions: Position[]) => void;
  setActiveOrders: (orders: Order[]) => void;
  setTradeHistory: (trades: Trade[]) => void;
  setAIConfig: (cfg: AIConfig) => void;
  setScannerConfig: (cfg: ScannerConfig) => void;
  setRiskConfig: (cfg: RiskConfig) => void;
  setNetworkConfig: (cfg: NetworkConfig) => void;
  addLog: (log: LogEntry) => void;
  setLogs: (logs: LogEntry[]) => void;
}

export const useAppStore = create<AppState>((set, get) => ({
  agentRunning: false,
  agentStatus: null,
  walletConnected: false,
  walletAddress: '',
  walletNetwork: 'testnet',
  scannerResults: [],
  openPositions: [],
  activeOrders: [],
  tradeHistory: [],
  aiConfig: null,
  scannerConfig: null,
  riskConfig: null,
  networkConfig: null,
  logs: [],

  setAgentRunning: (running: boolean) => set({ agentRunning: running }),

  setAgentStatus: (status: AgentStatus) =>
    set({
      agentRunning: status.running,
      agentStatus: status,
      scannerResults: status.scanner_results || [],
      openPositions: status.open_positions || [],
    }),

  setWalletConnected: (connected: boolean, address?: string, network?: string) =>
    set({
      walletConnected: connected,
      walletAddress: address || '',
      walletNetwork: network || 'testnet',
    }),

  setScannerResults: (results: ScannedCoin[]) => set({ scannerResults: results }),
  setOpenPositions: (positions: Position[]) => set({ openPositions: positions }),
  setActiveOrders: (orders: Order[]) => set({ activeOrders: orders }),
  setTradeHistory: (trades: Trade[]) => set({ tradeHistory: trades }),

  setAIConfig: (cfg: AIConfig) => set({ aiConfig: cfg }),
  setScannerConfig: (cfg: ScannerConfig) => set({ scannerConfig: cfg }),
  setRiskConfig: (cfg: RiskConfig) => set({ riskConfig: cfg }),
  setNetworkConfig: (cfg: NetworkConfig) => set({ networkConfig: cfg }),

  addLog: (log: LogEntry) => set((state) => ({ logs: [...state.logs, log] })),
  setLogs: (logs: LogEntry[]) => set({ logs }),
}));

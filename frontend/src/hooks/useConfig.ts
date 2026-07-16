import { useCallback } from 'react';
import { App } from '../../bindings/hyperliquid-agent/internal/app';
import { useAppStore } from '../store';
import type {
  AIConfig,
  ScannerConfig,
  RiskConfig,
  NetworkConfig,
} from '../types';

/**
 * Hook for loading and saving configuration via the App RPC service.
 * Use the typed variants for each config kind.
 */
export function useConfig() {
  const setAIConfig = useAppStore((s) => s.setAIConfig);
  const setScannerConfig = useAppStore((s) => s.setScannerConfig);
  const setRiskConfig = useAppStore((s) => s.setRiskConfig);
  const setNetworkConfig = useAppStore((s) => s.setNetworkConfig);

  // ---- AI Config ----
  const loadAIConfig = useCallback(async () => {
    try {
      const cfg = (await App.GetAIConfig()) as AIConfig;
      setAIConfig(cfg);
      return cfg;
    } catch (err) {
      console.error('loadAIConfig failed:', err);
      return null;
    }
  }, [setAIConfig]);

  const saveAIConfig = useCallback(async (cfg: AIConfig): Promise<string | null> => {
    try {
      await App.SaveAIConfig(cfg);
      setAIConfig(cfg);
      return null;
    } catch (err: any) {
      return err?.message || 'Failed to save AI config';
    }
  }, [setAIConfig]);

  const testAIConnection = useCallback(async (cfg: AIConfig): Promise<string | null> => {
    try {
      await App.TestAIConnection(cfg);
      return null; // success
    } catch (err: any) {
      return err?.message || 'Connection test failed';
    }
  }, []);

  // ---- Scanner Config ----
  const loadScannerConfig = useCallback(async () => {
    try {
      const cfg = (await App.GetScannerConfig()) as ScannerConfig;
      setScannerConfig(cfg);
      return cfg;
    } catch (err) {
      console.error('loadScannerConfig failed:', err);
      return null;
    }
  }, [setScannerConfig]);

  const saveScannerConfig = useCallback(async (cfg: ScannerConfig): Promise<string | null> => {
    try {
      await App.SaveScannerConfig(cfg);
      setScannerConfig(cfg);
      return null;
    } catch (err: any) {
      return err?.message || 'Failed to save scanner config';
    }
  }, [setScannerConfig]);

  // ---- Risk Config ----
  const loadRiskConfig = useCallback(async () => {
    try {
      const cfg = (await App.GetRiskConfig()) as RiskConfig;
      setRiskConfig(cfg);
      return cfg;
    } catch (err) {
      console.error('loadRiskConfig failed:', err);
      return null;
    }
  }, [setRiskConfig]);

  const saveRiskConfig = useCallback(async (cfg: RiskConfig): Promise<string | null> => {
    try {
      await App.SaveRiskConfig(cfg);
      setRiskConfig(cfg);
      return null;
    } catch (err: any) {
      return err?.message || 'Failed to save risk config';
    }
  }, [setRiskConfig]);

  // ---- Network Config ----
  const loadNetworkConfig = useCallback(async () => {
    try {
      const cfg = (await App.GetNetworkConfig()) as NetworkConfig;
      setNetworkConfig(cfg);
      return cfg;
    } catch (err) {
      console.error('loadNetworkConfig failed:', err);
      return null;
    }
  }, [setNetworkConfig]);

  const saveNetworkConfig = useCallback(async (cfg: NetworkConfig): Promise<string | null> => {
    try {
      await App.SaveNetworkConfig(cfg);
      setNetworkConfig(cfg);
      return null;
    } catch (err: any) {
      return err?.message || 'Failed to save network config';
    }
  }, [setNetworkConfig]);

  return {
    loadAIConfig,
    saveAIConfig,
    testAIConnection,
    loadScannerConfig,
    saveScannerConfig,
    loadRiskConfig,
    saveRiskConfig,
    loadNetworkConfig,
    saveNetworkConfig,
  };
}

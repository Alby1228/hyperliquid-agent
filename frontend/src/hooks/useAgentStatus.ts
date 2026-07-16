import { useEffect, useRef } from 'react';
import { App } from '../../bindings/hyperliquid-agent/internal/app';
import { useAppStore } from '../store';
import type { AgentStatus } from '../types';

/**
 * Polls App.GetAgentStatus() and updates the Zustand store.
 * Polls every 1 second when the agent is running, every 2 seconds when stopped/paused.
 */
export function useAgentStatus() {
  const setAgentStatus = useAppStore((s) => s.setAgentStatus);
  const agentRunning = useAppStore((s) => s.agentRunning);
  const intervalRef = useRef<ReturnType<typeof setInterval> | null>(null);

  useEffect(() => {
    const pollInterval = agentRunning ? 1000 : 2000;

    const fetchStatus = async () => {
      try {
        const status = (await App.GetAgentStatus()) as AgentStatus;
        setAgentStatus(status);
      } catch (err) {
        console.error('useAgentStatus: failed to fetch status', err);
      }
    };

    // Fetch immediately, then poll.
    fetchStatus();

    // Clear existing interval.
    if (intervalRef.current) {
      clearInterval(intervalRef.current);
    }

    intervalRef.current = setInterval(fetchStatus, pollInterval);

    return () => {
      if (intervalRef.current) {
        clearInterval(intervalRef.current);
      }
    };
  }, [setAgentStatus, agentRunning]);
}

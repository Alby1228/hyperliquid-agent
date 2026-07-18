import { useEffect, useRef } from 'react';
import { App } from '../../bindings/hyperliquid-agent/internal/app';
import { useAppStore } from '../store';
import type {
  AgentVote,
  AgentStatusInfo,
  DecisionCycle,
  WeightSnapshot,
} from '../types';

/**
 * Polls the multi-agent ledger RPCs (latest votes / per-agent statuses /
 * vetoed cycles / weight history / decision cycles) and updates the Zustand
 * store. Used by the Agents, Weights and Ledger pages.
 *
 * Decision cycles only change once per decision interval (default 60m),
 * so a relaxed 10s poll is plenty.
 */
export function useAgentData(pollMs = 10000) {
  const setAgentVotes = useAppStore((s) => s.setAgentVotes);
  const setAgentStatuses = useAppStore((s) => s.setAgentStatuses);
  const setVetoedCycles = useAppStore((s) => s.setVetoedCycles);
  const setWeightHistory = useAppStore((s) => s.setWeightHistory);
  const setDecisionCycles = useAppStore((s) => s.setDecisionCycles);
  const intervalRef = useRef<ReturnType<typeof setInterval> | null>(null);

  useEffect(() => {
    const fetchAll = async () => {
      try {
        const [votes, statuses, vetoed, weights, cycles] = await Promise.all([
          App.GetLatestCycleVotes(),
          App.GetAgentStatuses(),
          App.GetVetoedCycles(50),
          App.GetWeightHistory(),
          App.GetDecisionCycles(0, 100),
        ]);
        setAgentVotes((votes ?? []) as AgentVote[]);
        setAgentStatuses((statuses ?? []) as unknown as AgentStatusInfo[]);
        setVetoedCycles((vetoed ?? []) as DecisionCycle[]);
        setWeightHistory((weights ?? []) as WeightSnapshot[]);
        setDecisionCycles((cycles ?? []) as DecisionCycle[]);
      } catch (err) {
        console.error('useAgentData: failed to fetch agent data', err);
      }
    };

    fetchAll();

    if (intervalRef.current) {
      clearInterval(intervalRef.current);
    }
    intervalRef.current = setInterval(fetchAll, pollMs);

    return () => {
      if (intervalRef.current) {
        clearInterval(intervalRef.current);
      }
    };
  }, [pollMs, setAgentVotes, setAgentStatuses, setVetoedCycles, setWeightHistory, setDecisionCycles]);
}

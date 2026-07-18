import { useState } from 'react';
import { App } from '../../../bindings/hyperliquid-agent/internal/app';
import { useAppStore } from '../../store';
import { useAgentData } from '../../hooks/useAgentData';
import type { AgentVoteRecord } from '../../types';

const AGENT_ICONS: Record<string, string> = {
  tech: '📈', derivatives: '💹', sentiment: '😊', onchain: '⛓️', risk: '🛡️',
};
const AGENT_ZH: Record<string, string> = {
  tech: '技术分析', derivatives: '衍生品', sentiment: '情绪', onchain: '链上', risk: '风控',
};

function Badge({ label, color, bg }: { label: string; color: string; bg: string }) {
  return (
    <span style={{ backgroundColor: bg, color, padding: '2px 8px', borderRadius: 4, fontSize: 11, fontWeight: 600 }}>
      {label}
    </span>
  );
}

function DirectionBadge({ direction }: { direction: string }) {
  if (!direction) return <Badge label="N/A" color="#9ca3af" bg="rgba(156,163,175,0.15)" />;
  const map: Record<string, { label: string; color: string; bg: string }> = {
    long: { label: '做多', color: '#22c55e', bg: 'rgba(34,197,94,0.15)' },
    short: { label: '做空', color: '#ef4444', bg: 'rgba(239,68,68,0.15)' },
    flat: { label: '观望', color: '#9ca3af', bg: 'rgba(156,163,175,0.15)' },
  };
  const m = map[direction] || map.flat;
  return <Badge label={m.label} color={m.color} bg={m.bg} />;
}

function ActionBadge({ action }: { action: string }) {
  const map: Record<string, { label: string; color: string; bg: string }> = {
    open_long: { label: '开多', color: '#22c55e', bg: 'rgba(34,197,94,0.15)' },
    open_short: { label: '开空', color: '#ef4444', bg: 'rgba(239,68,68,0.15)' },
    close: { label: '平仓', color: '#f59e0b', bg: 'rgba(245,158,11,0.15)' },
    hold: { label: '观望', color: '#9ca3af', bg: 'rgba(156,163,175,0.1)' },
  };
  const m = map[action] || { label: action, color: '#9ca3af', bg: 'rgba(156,163,175,0.1)' };
  return <Badge label={m.label} color={m.color} bg={m.bg} />;
}

export default function LedgerPage() {
  useAgentData();
  const cycles = useAppStore((s) => s.decisionCycles);
  const [expandedCycle, setExpandedCycle] = useState<string | null>(null);
  const [cycleVotes, setCycleVotes] = useState<Record<string, AgentVoteRecord[]>>({});
  const [page, setPage] = useState(0);
  const perPage = 10;

  const paged = cycles.slice(0, (page + 1) * perPage);

  // Toggle a row; fetch its votes from the backend on first expansion.
  const toggleCycle = async (cycleID: string) => {
    if (expandedCycle === cycleID) {
      setExpandedCycle(null);
      return;
    }
    setExpandedCycle(cycleID);
    if (!cycleVotes[cycleID]) {
      try {
        const votes = await App.GetAgentVotesForCycle(cycleID);
        setCycleVotes((prev) => ({ ...prev, [cycleID]: (votes ?? []) as AgentVoteRecord[] }));
      } catch (err) {
        console.error('Ledger: failed to fetch votes for cycle', cycleID, err);
      }
    }
  };

  const cardStyle: React.CSSProperties = {
    backgroundColor: '#111827',
    borderRadius: 12,
    border: '1px solid #1f2937',
    padding: 20,
    marginBottom: 16,
  };

  return (
    <div>
      <h1 style={{ color: '#f9fafb', fontSize: 24, fontWeight: 700, marginBottom: 24 }}>
        📋 决策台账
      </h1>

      <p style={{ color: '#6b7280', fontSize: 13, marginBottom: 16 }}>
        共 {cycles.length} 条决策周期记录。每轮记录包含 5 个 Agent 的投票、否决状态、终审决策和订单结果。
      </p>

      {cycles.length === 0 && (
        <div style={{ backgroundColor: '#111827', borderRadius: 12, border: '1px solid #1f2937', padding: 32, marginBottom: 16, textAlign: 'center', color: '#6b7280' }}>
          暂无台账记录 — 启动引擎后，每个决策周期（含 HOLD、无共识与被否决的轮次）都会在这里留痕
        </div>
      )}

      <div style={cardStyle}>
        <div style={{ overflowX: 'auto' }}>
          <table style={{ width: '100%', borderCollapse: 'collapse' }}>
            <thead>
              <tr style={{ borderBottom: '1px solid #1f2937' }}>
                {['', '周期', '标的', '时间', '共识', '方向', '否决', '终审', '详情'].map(h => (
                  <th key={h} style={{ color: '#9ca3af', fontSize: 12, fontWeight: 500, textAlign: 'left', padding: '8px 12px' }}>{h}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {paged.map((cycle) => (
                <>
                  <tr
                    key={cycle.cycle_id}
                    onClick={() => toggleCycle(cycle.cycle_id)}
                    style={{
                      borderBottom: '1px solid #1f2937',
                      cursor: 'pointer',
                      backgroundColor: expandedCycle === cycle.cycle_id ? 'rgba(99,102,241,0.05)' : 'transparent',
                      transition: 'background-color 0.15s',
                    }}
                    onMouseEnter={(e) => { if (expandedCycle !== cycle.cycle_id) (e.currentTarget as HTMLElement).style.backgroundColor = 'rgba(255,255,255,0.02)'; }}
                    onMouseLeave={(e) => { if (expandedCycle !== cycle.cycle_id) (e.currentTarget as HTMLElement).style.backgroundColor = 'transparent'; }}
                  >
                    <td style={{ padding: '8px 12px', color: '#6b7280', fontSize: 14 }}>
                      {expandedCycle === cycle.cycle_id ? '▼' : '▶'}
                    </td>
                    <td style={{ padding: '8px 12px', color: '#d1d5db', fontSize: 12, fontFamily: 'monospace' }}>
                      {cycle.cycle_id.length > 22 ? cycle.cycle_id.slice(0, 22) + '...' : cycle.cycle_id}
                    </td>
                    <td style={{ padding: '8px 12px', color: '#f9fafb', fontSize: 13, fontWeight: 600 }}>{cycle.symbol}</td>
                    <td style={{ padding: '8px 12px', color: '#9ca3af', fontSize: 12 }}>
                      {new Date(cycle.timestamp * 1000).toLocaleString('zh-CN')}
                    </td>
                    <td style={{ padding: '8px 12px' }}>
                      {cycle.consensus_met ? <span style={{ color: '#22c55e' }}>✅</span> : <span style={{ color: '#ef4444' }}>❌</span>}
                    </td>
                    <td style={{ padding: '8px 12px' }}><DirectionBadge direction={cycle.consensus_direction} /></td>
                    <td style={{ padding: '8px 12px' }}>
                      {cycle.vetoed ? <span style={{ color: '#ef4444', fontSize: 13 }}>🔴 否决</span> : <span style={{ color: '#22c55e', fontSize: 13 }}>✅</span>}
                    </td>
                    <td style={{ padding: '8px 12px' }}><ActionBadge action={cycle.chief_action} /></td>
                    <td style={{ padding: '8px 12px', color: '#9ca3af', fontSize: 12 }}>
                      {cycle.vetoed ? cycle.chief_rationale : cycle.chief_action === 'hold' ? '无共识' : '已执行'}
                    </td>
                  </tr>
                  {/* Expandable row */}
                  {expandedCycle === cycle.cycle_id && (
                    <tr key={`${cycle.cycle_id}-expanded`}>
                      <td colSpan={9} style={{ padding: '16px 24px', backgroundColor: '#0a0c14' }}>
                        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(2, 1fr)', gap: 12, marginBottom: 16 }}>
                          <div>
                            <span style={{ color: '#6b7280', fontSize: 11 }}>加权得分</span>
                            <div style={{ color: '#f9fafb', fontSize: 14, fontWeight: 600 }}>{cycle.weighted_score.toFixed(3)}</div>
                          </div>
                          <div>
                            <span style={{ color: '#6b7280', fontSize: 11 }}>终审判由</span>
                            <div style={{ color: '#d1d5db', fontSize: 13 }}>{cycle.chief_rationale || '—'}</div>
                          </div>
                          {cycle.order_result && (
                            <div style={{ gridColumn: '1 / -1' }}>
                              <span style={{ color: '#6b7280', fontSize: 11 }}>订单结果</span>
                              <div style={{ color: '#22c55e', fontSize: 12, fontFamily: 'monospace', wordBreak: 'break-all' }}>{cycle.order_result}</div>
                            </div>
                          )}
                        </div>

                        {/* Agent votes */}
                        <h4 style={{ color: '#9ca3af', fontSize: 12, fontWeight: 500, marginBottom: 8 }}>Agent 投票明细</h4>
                        <table style={{ width: '100%', borderCollapse: 'collapse' }}>
                          <thead>
                            <tr style={{ borderBottom: '1px solid #1f2937' }}>
                              {['Agent', '方向', '置信度', '仓位%', '否决', '理由'].map(h => (
                                <th key={h} style={{ color: '#4b5563', fontSize: 11, fontWeight: 500, textAlign: 'left', padding: '6px 10px' }}>{h}</th>
                              ))}
                            </tr>
                          </thead>
                          <tbody>
                            {(cycleVotes[cycle.cycle_id] || []).map((v: AgentVoteRecord) => (
                              <tr key={v.agent} style={{ borderBottom: '1px solid #1f2937' }}>
                                <td style={{ padding: '6px 10px' }}>
                                  <span style={{ marginRight: 6 }}>{AGENT_ICONS[v.agent] || '🤖'}</span>
                                  <span style={{ color: '#d1d5db', fontSize: 12 }}>{AGENT_ZH[v.agent] || v.agent}</span>
                                </td>
                                <td style={{ padding: '6px 10px' }}><DirectionBadge direction={v.direction} /></td>
                                <td style={{ padding: '6px 10px', color: '#d1d5db', fontSize: 12 }}>{(v.confidence * 100).toFixed(0)}%</td>
                                <td style={{ padding: '6px 10px', color: '#d1d5db', fontSize: 12 }}>{(v.size_fraction * 100).toFixed(0)}%</td>
                                <td style={{ padding: '6px 10px' }}>
                                  {v.veto ? <span style={{ color: '#ef4444', fontSize: 12 }}>🔴 {v.veto_reason}</span> : <span style={{ color: '#22c55e' }}>✅</span>}
                                </td>
                                <td style={{ padding: '6px 10px', color: '#9ca3af', fontSize: 11 }}>{v.rationale}</td>
                              </tr>
                            ))}
                          </tbody>
                        </table>
                      </td>
                    </tr>
                  )}
                </>
              ))}
            </tbody>
          </table>
        </div>

        {/* Load more */}
        {paged.length < cycles.length && (
          <div style={{ textAlign: 'center', marginTop: 16 }}>
            <button
              onClick={() => setPage(p => p + 1)}
              style={{
                backgroundColor: '#6366f1',
                color: '#fff',
                border: 'none',
                borderRadius: 8,
                padding: '8px 24px',
                fontSize: 13,
                fontWeight: 500,
                cursor: 'pointer',
              }}
            >
              加载更多 ({cycles.length - paged.length} 条剩余)
            </button>
          </div>
        )}
      </div>
    </div>
  );
}

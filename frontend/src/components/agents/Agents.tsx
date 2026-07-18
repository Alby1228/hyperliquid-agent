import { useAppStore } from '../../store';
import { useAgentData } from '../../hooks/useAgentData';
import type { AgentStatusInfo } from '../../types';

const AGENT_NAMES: Record<string, { zh: string; icon: string; type: string }> = {
  tech: { zh: '技术分析', icon: '📈', type: 'LLM' },
  derivatives: { zh: '衍生品分析', icon: '💹', type: 'LLM' },
  sentiment: { zh: '情绪分析', icon: '😊', type: 'LLM' },
  onchain: { zh: '链上分析', icon: '⛓️', type: 'LLM' },
  risk: { zh: '风控', icon: '🛡️', type: '规则引擎' },
};

function DirectionBadge({ direction }: { direction: string }) {
  const colors: Record<string, { bg: string; text: string; label: string }> = {
    long: { bg: 'rgba(34,197,94,0.15)', text: '#22c55e', label: '做多 📈' },
    short: { bg: 'rgba(239,68,68,0.15)', text: '#ef4444', label: '做空 📉' },
    flat: { bg: 'rgba(156,163,175,0.15)', text: '#9ca3af', label: '观望' },
  };
  const c = colors[direction] || colors.flat;
  return (
    <span style={{ backgroundColor: c.bg, color: c.text, padding: '2px 8px', borderRadius: 6, fontSize: 12, fontWeight: 600 }}>
      {c.label}
    </span>
  );
}

function ConfidenceBar({ confidence }: { confidence: number }) {
  const pct = Math.round(confidence * 100);
  return (
    <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
      <div style={{ flex: 1, height: 6, backgroundColor: '#1f2937', borderRadius: 3, overflow: 'hidden' }}>
        <div style={{ width: `${pct}%`, height: '100%', backgroundColor: pct > 60 ? '#22c55e' : pct > 30 ? '#f59e0b' : '#ef4444', borderRadius: 3, transition: 'width 0.3s' }} />
      </div>
      <span style={{ fontSize: 11, color: '#9ca3af', minWidth: 28 }}>{pct}%</span>
    </div>
  );
}

function AgentCard({ status }: { status: AgentStatusInfo }) {
  const info = AGENT_NAMES[status.agent] || { zh: status.agent, icon: '🤖', type: 'LLM' };
  const vote = status.last_vote;

  return (
    <div style={{ backgroundColor: '#111827', borderRadius: 12, border: '1px solid #1f2937', padding: 16 }}>
      {/* Header */}
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 12 }}>
        <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
          <span style={{ fontSize: 22 }}>{info.icon}</span>
          <div>
            <div style={{ color: '#e5e7eb', fontWeight: 600, fontSize: 14 }}>{info.zh}</div>
            <div style={{ color: '#6b7280', fontSize: 11 }}>{status.agent}</div>
          </div>
        </div>
        <span style={{
          backgroundColor: info.type === '规则引擎' ? 'rgba(99,102,241,0.15)' : 'rgba(34,197,94,0.1)',
          color: info.type === '规则引擎' ? '#c7d2fe' : '#22c55e',
          padding: '2px 8px', borderRadius: 4, fontSize: 10, fontWeight: 600,
        }}>
          {info.type}
        </span>
      </div>

      {/* Weight bar */}
      <div style={{ marginBottom: 10 }}>
        <div style={{ display: 'flex', justifyContent: 'space-between', fontSize: 11, color: '#9ca3af', marginBottom: 3 }}>
          <span>权重</span>
          <span>{(status.current_weight * 100).toFixed(1)}%</span>
        </div>
        <div style={{ height: 4, backgroundColor: '#1f2937', borderRadius: 2, overflow: 'hidden' }}>
          <div style={{ width: `${status.current_weight * 100}%`, height: '100%', backgroundColor: '#6366f1', borderRadius: 2 }} />
        </div>
      </div>

      {/* Last vote */}
      {vote && (
        <div style={{ marginBottom: 10 }}>
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 4 }}>
            <span style={{ fontSize: 11, color: '#9ca3af' }}>最近投票</span>
            <DirectionBadge direction={vote.direction} />
          </div>
          <ConfidenceBar confidence={vote.confidence} />
          {vote.veto && (
            <div style={{ marginTop: 6, backgroundColor: 'rgba(239,68,68,0.1)', border: '1px solid rgba(239,68,68,0.3)', borderRadius: 6, padding: '6px 8px' }}>
              <span style={{ color: '#ef4444', fontSize: 11, fontWeight: 600 }}>🔴 否决</span>
              <span style={{ color: '#fca5a5', fontSize: 10, marginLeft: 6 }}>{vote.veto_reason}</span>
            </div>
          )}
        </div>
      )}

      {/* Stats row */}
      <div style={{ display: 'flex', justifyContent: 'space-between', fontSize: 11, color: '#6b7280', borderTop: '1px solid #1f2937', paddingTop: 10 }}>
        <div>总投票: <span style={{ color: '#d1d5db' }}>{status.total_votes}</span></div>
        <div>否决: <span style={{ color: status.veto_count > 0 ? '#ef4444' : '#d1d5db' }}>{status.veto_count}</span></div>
        <div>Sharpe: <span style={{ color: status.current_sharpe >= 0 ? '#22c55e' : '#ef4444' }}>{status.current_sharpe.toFixed(2)}</span></div>
      </div>
    </div>
  );
}

export default function AgentsPage() {
  useAgentData();
  const votes = useAppStore((s) => s.agentVotes);
  const statuses = useAppStore((s) => s.agentStatuses);
  const vetoedCycles = useAppStore((s) => s.vetoedCycles);

  const cardStyle: React.CSSProperties = {
    backgroundColor: '#111827',
    borderRadius: 12,
    border: '1px solid #1f2937',
    padding: 20,
  };

  const sectionTitle: React.CSSProperties = {
    color: '#e5e7eb', fontSize: 16, fontWeight: 600, marginBottom: 16,
  };

  return (
    <div>
      <h1 style={{ color: '#f9fafb', fontSize: 24, fontWeight: 700, marginBottom: 24 }}>
        🤖 Agent 决策仪表板
      </h1>

      {/* Agent Cards Grid */}
      {statuses.length === 0 ? (
        <div style={{ ...cardStyle, marginBottom: 24, textAlign: 'center', color: '#6b7280', padding: 32 }}>
          暂无 Agent 数据 — 启动引擎并等待第一个决策周期后，这里会显示 5 个投票 Agent 的状态卡片
        </div>
      ) : (
        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(3, 1fr)', gap: 16, marginBottom: 24 }}>
          {statuses.map((s: AgentStatusInfo) => (
            <AgentCard key={s.agent} status={s} />
          ))}
        </div>
      )}

      {/* Current Cycle Vote Details */}
      <div style={{ ...cardStyle, marginBottom: 24 }}>
        <h2 style={sectionTitle}>📋 当前轮投票详情</h2>
        {votes.length === 0 ? (
          <p style={{ color: '#6b7280', textAlign: 'center', padding: 24 }}>暂无投票数据</p>
        ) : (
          <div style={{ overflowX: 'auto' }}>
            <table style={{ width: '100%', borderCollapse: 'collapse' }}>
              <thead>
                <tr style={{ borderBottom: '1px solid #1f2937' }}>
                  {['Agent', '方向', '置信度', '仓位%', '否决', '理由'].map((h) => (
                    <th key={h} style={{ color: '#9ca3af', fontSize: 12, fontWeight: 500, textAlign: 'left', padding: '8px 12px' }}>{h}</th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {votes.map((v) => {
                  const info = AGENT_NAMES[v.agent] || { zh: v.agent, icon: '🤖', type: '' };
                  return (
                    <tr key={v.agent} style={{ borderBottom: '1px solid #1f2937' }}>
                      <td style={{ padding: '10px 12px' }}>
                        <span style={{ fontSize: 16, marginRight: 6 }}>{info.icon}</span>
                        <span style={{ color: '#e5e7eb', fontSize: 13, fontWeight: 500 }}>{info.zh}</span>
                      </td>
                      <td style={{ padding: '10px 12px' }}><DirectionBadge direction={v.direction} /></td>
                      <td style={{ padding: '10px 12px', minWidth: 120 }}><ConfidenceBar confidence={v.confidence} /></td>
                      <td style={{ padding: '10px 12px', color: '#d1d5db', fontSize: 13 }}>{(v.size_fraction * 100).toFixed(0)}%</td>
                      <td style={{ padding: '10px 12px' }}>
                        {v.veto ? (
                          <span style={{ color: '#ef4444', fontWeight: 600, fontSize: 13 }}>🔴 否决</span>
                        ) : (
                          <span style={{ color: '#22c55e', fontSize: 13 }}>✅</span>
                        )}
                      </td>
                      <td style={{ padding: '10px 12px', color: '#9ca3af', fontSize: 12, maxWidth: 250 }}>{v.rationale}</td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}

        {/* Consensus summary */}
        <div style={{ marginTop: 16, padding: '12px 16px', backgroundColor: '#0a0c14', borderRadius: 8, display: 'flex', gap: 24 }}>
          <div>
            <span style={{ color: '#6b7280', fontSize: 12 }}>一致方向</span>
            <div style={{ color: '#f9fafb', fontSize: 14, fontWeight: 600 }}>
              {votes.filter(v => v.direction === 'long').length >= 3 ? '📈 做多共识' :
               votes.filter(v => v.direction === 'short').length >= 3 ? '📉 做空共识' :
               '❌ 无共识'}
            </div>
          </div>
          <div>
            <span style={{ color: '#6b7280', fontSize: 12 }}>否决状态</span>
            <div style={{ color: votes.some(v => v.veto) ? '#ef4444' : '#22c55e', fontSize: 14, fontWeight: 600 }}>
              {votes.some(v => v.veto) ? '🔴 已被否决' : '✅ 无否决'}
            </div>
          </div>
          <div>
            <span style={{ color: '#6b7280', fontSize: 12 }}>做多/做空/观望</span>
            <div style={{ color: '#f9fafb', fontSize: 14, fontWeight: 600 }}>
              {votes.filter(v => v.direction === 'long').length} / {votes.filter(v => v.direction === 'short').length} / {votes.filter(v => v.direction === 'flat').length}
            </div>
          </div>
        </div>
      </div>

      {/* Veto Event Log */}
      <div style={cardStyle}>
        <h2 style={sectionTitle}>🚫 否决事件日志</h2>
        {vetoedCycles.length === 0 ? (
          <p style={{ color: '#6b7280', textAlign: 'center', padding: 24 }}>暂无否决事件</p>
        ) : (
          <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
            {vetoedCycles.slice(0, 10).map((cycle) => (
              <div key={cycle.cycle_id} style={{ backgroundColor: '#0a0c14', borderRadius: 8, padding: '12px 16px', borderLeft: '3px solid #ef4444' }}>
                <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 4 }}>
                  <span style={{ color: '#e5e7eb', fontSize: 13, fontWeight: 500 }}>{cycle.cycle_id}</span>
                  <span style={{ color: '#6b7280', fontSize: 11 }}>{new Date(cycle.timestamp * 1000).toLocaleString('zh-CN')}</span>
                </div>
                <p style={{ color: '#fca5a5', fontSize: 12, margin: 0 }}>
                  否决原因: {cycle.chief_rationale || '风控规则触发'}
                </p>
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}

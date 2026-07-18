import { useAppStore } from '../../store';
import { useAgentData } from '../../hooks/useAgentData';
import type { WeightSnapshot } from '../../types';
import {
  BarChart, Bar, XAxis, YAxis, CartesianGrid, Tooltip, Legend,
  LineChart, Line, ResponsiveContainer,
} from 'recharts';

const AGENT_COLORS: Record<string, string> = {
  tech: '#6366f1',
  derivatives: '#22c55e',
  sentiment: '#f59e0b',
  onchain: '#06b6d4',
  risk: '#ef4444',
};

const AGENT_LABELS: Record<string, string> = {
  tech: '技术分析',
  derivatives: '衍生品',
  sentiment: '情绪',
  onchain: '链上',
  risk: '风控',
};

// Transform flat list into grouped-by-week for bar chart
function toBarData(history: WeightSnapshot[]) {
  const weeks = [...new Set(history.map(h => h.week_start))].sort();
  return weeks.map(week => {
    const row: Record<string, string | number> = { week };
    history.filter(h => h.week_start === week).forEach(h => {
      row[h.agent] = parseFloat(h.sharpe_ratio.toFixed(3));
    });
    return row;
  });
}

// Transform for line chart: group by agent
function toLineData(history: WeightSnapshot[]) {
  const weeks = [...new Set(history.map(h => h.week_start))].sort();
  return weeks.map(week => {
    const row: Record<string, string | number> = { week };
    history.filter(h => h.week_start === week).forEach(h => {
      row[h.agent] = parseFloat(h.weight.toFixed(4));
    });
    return row;
  });
}

function StatCard({ label, value, color }: { label: string; value: string; color: string }) {
  return (
    <div style={{ backgroundColor: '#111827', borderRadius: 10, border: `1px solid ${color}20`, padding: '14px 16px', textAlign: 'center' }}>
      <div style={{ color: '#9ca3af', fontSize: 11, marginBottom: 4 }}>{label}</div>
      <div style={{ color, fontSize: 20, fontWeight: 700 }}>{value}</div>
    </div>
  );
}

export default function WeightsPage() {
  useAgentData();
  const history = useAppStore((s) => s.weightHistory);

  // Latest week weights for stat cards
  const latestWeek = [...new Set(history.map(h => h.week_start))].sort().pop() || '';
  const latestWeights = history.filter(h => h.week_start === latestWeek);

  const barData = toBarData(history);
  const lineData = toLineData(history);

  const cardStyle: React.CSSProperties = {
    backgroundColor: '#111827',
    borderRadius: 12,
    border: '1px solid #1f2937',
    padding: 20,
  };

  return (
    <div>
      <h1 style={{ color: '#f9fafb', fontSize: 24, fontWeight: 700, marginBottom: 24 }}>
        📊 夏普比率 & 权重趋势
      </h1>

      {history.length === 0 && (
        <div style={{ backgroundColor: '#111827', borderRadius: 12, border: '1px solid #1f2937', padding: 32, marginBottom: 24, textAlign: 'center', color: '#6b7280' }}>
          暂无权重数据 — 需要运行至少一个完整自然周，积累足够的 Agent 投票后，系统才能计算周度夏普比率和权重（P4 上线前为等权冷启动）
        </div>
      )}

      {history.length > 0 && (<>

      {/* Current Week Stat Cards */}
      <div style={{ display: 'grid', gridTemplateColumns: 'repeat(5, 1fr)', gap: 12, marginBottom: 24 }}>
        {['tech', 'derivatives', 'sentiment', 'onchain', 'risk'].map(agent => {
          const w = latestWeights.find(lw => lw.agent === agent);
          return (
            <StatCard
              key={agent}
              label={AGENT_LABELS[agent]}
              value={`${w ? (w.weight * 100).toFixed(1) : '0'}%`}
              color={AGENT_COLORS[agent]}
            />
          );
        })}
      </div>

      {/* Sharpe Bar Chart */}
      <div style={{ ...cardStyle, marginBottom: 24 }}>
        <h2 style={{ color: '#e5e7eb', fontSize: 16, fontWeight: 600, marginBottom: 16 }}>
          周度夏普比率 (Sharpe Ratio by Week)
        </h2>
        <ResponsiveContainer width="100%" height={320}>
          <BarChart data={barData} margin={{ top: 5, right: 20, left: 0, bottom: 5 }}>
            <CartesianGrid strokeDasharray="3 3" stroke="#1f2937" />
            <XAxis dataKey="week" stroke="#6b7280" fontSize={12} />
            <YAxis stroke="#6b7280" fontSize={12} />
            <Tooltip
              contentStyle={{ backgroundColor: '#111827', border: '1px solid #1f2937', borderRadius: 8, color: '#e5e7eb' }}
            />
            <Legend wrapperStyle={{ color: '#9ca3af', fontSize: 12 }} />
            {['tech', 'derivatives', 'sentiment', 'onchain', 'risk'].map(agent => (
              <Bar key={agent} dataKey={agent} name={AGENT_LABELS[agent]} fill={AGENT_COLORS[agent]} radius={[4, 4, 0, 0]} />
            ))}
          </BarChart>
        </ResponsiveContainer>
      </div>

      {/* Weight Trend Line Chart */}
      <div style={{ ...cardStyle, marginBottom: 24 }}>
        <h2 style={{ color: '#e5e7eb', fontSize: 16, fontWeight: 600, marginBottom: 16 }}>
          权重趋势 (Weight Trend)
        </h2>
        <ResponsiveContainer width="100%" height={320}>
          <LineChart data={lineData} margin={{ top: 5, right: 20, left: 0, bottom: 5 }}>
            <CartesianGrid strokeDasharray="3 3" stroke="#1f2937" />
            <XAxis dataKey="week" stroke="#6b7280" fontSize={12} />
            <YAxis stroke="#6b7280" fontSize={12} tickFormatter={(v: number) => `${(v * 100).toFixed(0)}%`} />
            <Tooltip
              contentStyle={{ backgroundColor: '#111827', border: '1px solid #1f2937', borderRadius: 8, color: '#e5e7eb' }}
              formatter={(value: number) => `${(value * 100).toFixed(1)}%`}
            />
            <Legend wrapperStyle={{ color: '#9ca3af', fontSize: 12 }} />
            {['tech', 'derivatives', 'sentiment', 'onchain', 'risk'].map(agent => (
              <Line
                key={agent}
                type="monotone"
                dataKey={agent}
                name={AGENT_LABELS[agent]}
                stroke={AGENT_COLORS[agent]}
                strokeWidth={2}
                dot={{ r: 4 }}
              />
            ))}
          </LineChart>
        </ResponsiveContainer>
      </div>

      {/* Weight History Table */}
      <div style={cardStyle}>
        <h2 style={{ color: '#e5e7eb', fontSize: 16, fontWeight: 600, marginBottom: 16 }}>
          权重历史明细
        </h2>
        <div style={{ overflowX: 'auto' }}>
          <table style={{ width: '100%', borderCollapse: 'collapse' }}>
            <thead>
              <tr style={{ borderBottom: '1px solid #1f2937' }}>
                {['周', 'Agent', 'Sharpe', '权重', '非Flat票', '均值收益', '标准差'].map(h => (
                  <th key={h} style={{ color: '#9ca3af', fontSize: 12, fontWeight: 500, textAlign: 'left', padding: '8px 12px' }}>{h}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {history.slice(0, 50).map((h, i) => (
                <tr key={i} style={{ borderBottom: '1px solid #1f2937' }}>
                  <td style={{ padding: '8px 12px', color: '#d1d5db', fontSize: 13 }}>{h.week_start}</td>
                  <td style={{ padding: '8px 12px', color: AGENT_COLORS[h.agent] || '#d1d5db', fontSize: 13, fontWeight: 500 }}>
                    {AGENT_LABELS[h.agent] || h.agent}
                  </td>
                  <td style={{ padding: '8px 12px', color: h.sharpe_ratio >= 0 ? '#22c55e' : '#ef4444', fontSize: 13 }}>
                    {h.sharpe_ratio.toFixed(3)}
                  </td>
                  <td style={{ padding: '8px 12px', color: '#d1d5db', fontSize: 13 }}>
                    <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                      <div style={{ width: 60, height: 4, backgroundColor: '#1f2937', borderRadius: 2, overflow: 'hidden' }}>
                        <div style={{ width: `${h.weight * 100}%`, height: '100%', backgroundColor: AGENT_COLORS[h.agent] || '#6366f1', borderRadius: 2 }} />
                      </div>
                      <span>{(h.weight * 100).toFixed(1)}%</span>
                    </div>
                  </td>
                  <td style={{ padding: '8px 12px', color: '#9ca3af', fontSize: 13 }}>{h.non_flat_count}</td>
                  <td style={{ padding: '8px 12px', color: h.mean_return >= 0 ? '#22c55e' : '#ef4444', fontSize: 13 }}>
                    {h.mean_return.toFixed(4)}
                  </td>
                  <td style={{ padding: '8px 12px', color: '#9ca3af', fontSize: 13 }}>{h.std_return.toFixed(4)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>
      </>)}
    </div>
  );
}


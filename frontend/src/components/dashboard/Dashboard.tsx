import { useState } from 'react';
import { App } from '../../../bindings/hyperliquid-agent/internal/app';
import { useAppStore } from '../../store';
import { useOrders } from '../../hooks/useOrders';

function stateColor(state: string): string {
  switch (state) {
    case 'running':
      return '#22c55e';
    case 'paused':
      return '#f59e0b';
    case 'error':
      return '#ef4444';
    case 'stopped':
    default:
      return '#6b7280';
  }
}

function stateLabel(state: string): string {
  switch (state) {
    case 'running':
      return '运行中';
    case 'paused':
      return '已暂停';
    case 'error':
      return '异常';
    case 'stopped':
    default:
      return '已停止';
  }
}

export default function Dashboard() {
  const agentStatus = useAppStore((s) => s.agentStatus);
  const openPositions = useAppStore((s) => s.openPositions);
  const tradeHistory = useAppStore((s) => s.tradeHistory);
  const setAgentRunning = useAppStore((s) => s.setAgentRunning);
  const { closePosition } = useOrders();

  const [loading, setLoading] = useState(false);
  const [action, setAction] = useState<string | null>(null);

  const status = agentStatus || {
    running: false,
    state: 'stopped' as const,
    address: '',
    balance: 0,
    available_margin: 0,
    total_pnl: 0,
    today_pnl: 0,
    today_drawdown: 0,
    drawdown_limit: 5,
    is_circuit_breaker: false,
    open_positions: [],
    scanner_results: [],
    last_tick_time: '',
    today_trade_count: 0,
    uptime: '',
    total_ticks: 0,
    successful_ticks: 0,
    failed_ticks: 0,
    manual_mode: false,
  };

  const currentState = status.state || (status.running ? 'running' : 'stopped');
  const isRunning = currentState === 'running';
  const isPaused = currentState === 'paused';

  const handleStart = async () => {
    setLoading(true);
    setAction('start');
    try {
      await App.StartAgent();
      setAgentRunning(true);
    } catch (err) {
      console.error('启动代理失败:', err);
    } finally {
      setLoading(false);
      setAction(null);
    }
  };

  const handleStop = async () => {
    setLoading(true);
    setAction('stop');
    try {
      await App.StopAgent();
      setAgentRunning(false);
    } catch (err) {
      console.error('停止代理失败:', err);
    } finally {
      setLoading(false);
      setAction(null);
    }
  };

  const handlePause = async () => {
    setLoading(true);
    setAction('pause');
    try {
      await App.PauseAgent();
    } catch (err) {
      console.error('暂停代理失败:', err);
    } finally {
      setLoading(false);
      setAction(null);
    }
  };

  const handleResume = async () => {
    setLoading(true);
    setAction('resume');
    try {
      await App.ResumeAgent();
    } catch (err) {
      console.error('恢复代理失败:', err);
    } finally {
      setLoading(false);
      setAction(null);
    }
  };

  const handleToggleManual = async () => {
    try {
      await App.SetManualMode(!status.manual_mode);
    } catch (err) {
      console.error('切换手动模式失败:', err);
    }
  };

  const drawdownPct = status.drawdown_limit > 0
    ? Math.min((status.today_drawdown / status.drawdown_limit) * 100, 100)
    : 0;

  const tickSuccessRate = status.total_ticks > 0
    ? Math.round((status.successful_ticks / status.total_ticks) * 100)
    : 0;

  return (
    <div className="space-y-6">
      {/* Agent Control Card */}
      <div
        className="rounded-xl p-5 border border-white/5"
        style={{ backgroundColor: '#111827' }}
      >
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-4">
            <div
              className="w-3 h-3 rounded-full"
              style={{
                backgroundColor: stateColor(currentState),
                boxShadow: currentState === 'running'
                  ? `0 0 12px ${stateColor(currentState)}80`
                  : `0 0 8px ${stateColor(currentState)}80`,
              }}
            />
            <div>
              <h3 className="text-lg font-semibold text-white">
                代理{' '}
                <span style={{ color: stateColor(currentState) }}>
                  {stateLabel(currentState)}
                </span>
              </h3>
              {status.uptime && (
                <p className="text-xs text-gray-500 mt-0.5">
                  运行时长: {status.uptime}
                  {status.last_tick_time && ` | 最近执行: ${status.last_tick_time}`}
                </p>
              )}
            </div>
          </div>

          {/* Quick Actions */}
          <div className="flex items-center gap-2">
            {isRunning && (
              <button
                onClick={handlePause}
                disabled={loading}
                className="px-4 py-2 rounded-lg text-sm font-semibold transition-colors disabled:opacity-50 border"
                style={{
                  backgroundColor: 'rgba(245, 158, 11, 0.15)',
                  borderColor: 'rgba(245, 158, 11, 0.3)',
                  color: '#fbbf24',
                }}
              >
                {loading && action === 'pause' ? '...' : '暂停'}
              </button>
            )}
            {isPaused && (
              <button
                onClick={handleResume}
                disabled={loading}
                className="px-4 py-2 rounded-lg text-sm font-semibold transition-colors disabled:opacity-50"
                style={{ backgroundColor: '#22c55e', color: '#fff' }}
              >
                {loading && action === 'resume' ? '...' : '恢复'}
              </button>
            )}
            {isRunning || isPaused ? (
              <button
                onClick={handleStop}
                disabled={loading}
                className="px-4 py-2 rounded-lg text-sm font-semibold transition-colors disabled:opacity-50"
                style={{ backgroundColor: '#ef4444', color: '#fff' }}
              >
                {loading && action === 'stop' ? '...' : '停止'}
              </button>
            ) : (
              <button
                onClick={handleStart}
                disabled={loading}
                className="px-4 py-2 rounded-lg text-sm font-semibold transition-colors disabled:opacity-50"
                style={{ backgroundColor: '#22c55e', color: '#fff' }}
              >
                {loading && action === 'start' ? '...' : '启动'}
              </button>
            )}
          </div>
        </div>

        {/* Tick Stats Row */}
        {status.total_ticks > 0 && (
          <div className="flex items-center gap-6 mt-4 pt-4 border-t border-white/5">
            <div className="flex items-center gap-2">
              <span className="text-xs text-gray-500">总执行次数</span>
              <span className="text-sm font-mono text-gray-300">{status.total_ticks}</span>
            </div>
            <div className="flex items-center gap-2">
              <span className="text-xs text-gray-500">成功</span>
              <span className="text-sm font-mono text-green-400">{status.successful_ticks}</span>
            </div>
            <div className="flex items-center gap-2">
              <span className="text-xs text-gray-500">失败</span>
              <span className="text-sm font-mono text-red-400">{status.failed_ticks}</span>
            </div>
            <div className="flex items-center gap-2">
              <span className="text-xs text-gray-500">成功率</span>
              <div className="w-24 h-2 rounded-full" style={{ backgroundColor: '#1f2937' }}>
                <div
                  className="h-2 rounded-full transition-all"
                  style={{
                    width: `${tickSuccessRate}%`,
                    backgroundColor: tickSuccessRate >= 90 ? '#22c55e' : tickSuccessRate >= 70 ? '#f59e0b' : '#ef4444',
                  }}
                />
              </div>
              <span className="text-xs font-mono text-gray-400">{tickSuccessRate}%</span>
            </div>
          </div>
        )}

        {/* Manual Mode Toggle */}
        <div className="flex items-center justify-between mt-4 pt-4 border-t border-white/5">
          <div className="flex items-center gap-2">
            <span className="text-xs text-gray-400">手动模式</span>
            <span className="text-xs text-gray-500">
              {status.manual_mode
                ? '每笔交易需用户确认'
                : '代理自动执行交易'}
            </span>
          </div>
          <button
            onClick={handleToggleManual}
            className="relative w-10 h-5 rounded-full transition-colors"
            style={{
              backgroundColor: status.manual_mode ? '#f59e0b' : '#374151',
            }}
          >
            <div
              className="absolute top-0.5 w-4 h-4 rounded-full bg-white transition-transform"
              style={{
                transform: status.manual_mode ? 'translateX(22px)' : 'translateX(2px)',
              }}
            />
          </button>
        </div>

        {status.is_circuit_breaker && (
          <div
            className="mt-3 px-3 py-2 rounded-lg text-sm font-medium"
            style={{ backgroundColor: 'rgba(239, 68, 68, 0.15)', color: '#fca5a5' }}
          >
            熔断机制已触发 —— 交易已暂停
          </div>
        )}
      </div>

      {/* Account Summary Cards */}
      <div className="grid grid-cols-4 gap-4">
        <StatCard label="账户余额" value={`$${status.balance.toFixed(2)}`} />
        <StatCard
          label="可用保证金"
          value={`$${status.available_margin.toFixed(2)}`}
        />
        <StatCard
          label="总盈亏"
          value={`$${status.total_pnl.toFixed(2)}`}
          valueColor={status.total_pnl >= 0 ? '#22c55e' : '#ef4444'}
        />
        <StatCard
          label="今日盈亏"
          value={`$${status.today_pnl.toFixed(2)}`}
          valueColor={status.today_pnl >= 0 ? '#22c55e' : '#ef4444'}
        />
      </div>

      {/* Drawdown Bar */}
      <div
        className="rounded-xl p-5 border border-white/5"
        style={{ backgroundColor: '#111827' }}
      >
        <div className="flex items-center justify-between mb-2">
          <span className="text-sm text-gray-400">今日回撤</span>
          <span className="text-sm text-gray-400">
            {status.today_drawdown.toFixed(2)}% / {status.drawdown_limit}%
          </span>
        </div>
        <div className="w-full h-2 rounded-full" style={{ backgroundColor: '#1f2937' }}>
          <div
            className="h-2 rounded-full transition-all duration-300"
            style={{
              width: `${drawdownPct}%`,
              backgroundColor: drawdownPct > 80 ? '#ef4444' : drawdownPct > 50 ? '#f59e0b' : '#22c55e',
            }}
          />
        </div>
        <div className="flex justify-between mt-1">
          <span className="text-xs text-gray-600">
            今日 {status.today_trade_count} 笔交易
          </span>
        </div>
      </div>

      {/* Open Positions Table */}
      <div
        className="rounded-xl border border-white/5 overflow-hidden"
        style={{ backgroundColor: '#111827' }}
      >
        <div className="px-5 py-3 border-b border-white/5">
          <h3 className="text-sm font-semibold text-white">持仓列表</h3>
        </div>
        {openPositions.length === 0 ? (
          <div className="px-5 py-8 text-center text-sm text-gray-500">
            暂无持仓
          </div>
        ) : (
          <table className="w-full text-sm">
            <thead>
              <tr className="text-left text-xs text-gray-500 uppercase tracking-wider border-b border-white/5">
                <th className="px-5 py-3">币种</th>
                <th className="px-5 py-3">方向</th>
                <th className="px-5 py-3">仓位 (USD)</th>
                <th className="px-5 py-3">入场价</th>
                <th className="px-5 py-3">当前价</th>
                <th className="px-5 py-3">盈亏%</th>
                <th className="px-5 py-3">杠杆</th>
                <th className="px-5 py-3"></th>
              </tr>
            </thead>
            <tbody>
              {openPositions.map((pos, idx) => (
                <tr
                  key={`${pos.coin}-${idx}`}
                  className="border-b border-white/5 hover:bg-white/5 transition-colors"
                >
                  <td className="px-5 py-3 font-medium text-white">{pos.coin}</td>
                  <td className="px-5 py-3">
                    <span
                      className="text-xs font-semibold px-2 py-0.5 rounded"
                      style={{
                        color: pos.direction === 'long' ? '#22c55e' : '#ef4444',
                        backgroundColor:
                          pos.direction === 'long'
                            ? 'rgba(34, 197, 94, 0.1)'
                            : 'rgba(239, 68, 68, 0.1)',
                      }}
                    >
                      {pos.direction === 'long' ? '多头' : '空头'}
                    </span>
                  </td>
                  <td className="px-5 py-3 text-gray-300">${pos.size.toFixed(2)}</td>
                  <td className="px-5 py-3 text-gray-300">${pos.entry_price.toFixed(4)}</td>
                  <td className="px-5 py-3 text-gray-300">${pos.current_price.toFixed(4)}</td>
                  <td
                    className="px-5 py-3 font-mono"
                    style={{ color: pos.pnl_pct >= 0 ? '#22c55e' : '#ef4444' }}
                  >
                    {pos.pnl_pct >= 0 ? '+' : ''}{pos.pnl_pct.toFixed(2)}%
                  </td>
                  <td className="px-5 py-3 text-gray-300">{pos.leverage}x</td>
                  <td className="px-5 py-3">
                    <button
                      onClick={() => closePosition(pos.coin)}
                      className="text-xs px-3 py-1 rounded font-medium transition-colors"
                      style={{
                        backgroundColor: 'rgba(239, 68, 68, 0.15)',
                        color: '#fca5a5',
                      }}
                    >
                      平仓
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>

      {/* Recent Trades */}
      <div
        className="rounded-xl border border-white/5 overflow-hidden"
        style={{ backgroundColor: '#111827' }}
      >
        <div className="px-5 py-3 border-b border-white/5">
          <h3 className="text-sm font-semibold text-white">最近交易</h3>
        </div>
        {tradeHistory.length === 0 ? (
          <div className="px-5 py-8 text-center text-sm text-gray-500">
            暂无交易记录
          </div>
        ) : (
          <table className="w-full text-sm">
            <thead>
              <tr className="text-left text-xs text-gray-500 uppercase tracking-wider border-b border-white/5">
                <th className="px-5 py-3">币种</th>
                <th className="px-5 py-3">方向</th>
                <th className="px-5 py-3">仓位</th>
                <th className="px-5 py-3">价格</th>
                <th className="px-5 py-3">盈亏</th>
                <th className="px-5 py-3">时间</th>
              </tr>
            </thead>
            <tbody>
              {tradeHistory.slice(0, 10).map((trade, idx) => (
                <tr
                  key={`${trade.id}-${idx}`}
                  className="border-b border-white/5 hover:bg-white/5 transition-colors"
                >
                  <td className="px-5 py-3 font-medium text-white">{trade.coin}</td>
                  <td className="px-5 py-3">
                    <span
                      className="text-xs font-semibold px-2 py-0.5 rounded"
                      style={{
                        color: trade.direction === 'long' ? '#22c55e' : '#ef4444',
                        backgroundColor:
                          trade.direction === 'long'
                            ? 'rgba(34, 197, 94, 0.1)'
                            : 'rgba(239, 68, 68, 0.1)',
                      }}
                    >
                      {trade.direction === 'long' ? '多头' : '空头'}
                    </span>
                  </td>
                  <td className="px-5 py-3 text-gray-300">${trade.size.toFixed(2)}</td>
                  <td className="px-5 py-3 text-gray-300">${trade.price.toFixed(4)}</td>
                  <td
                    className="px-5 py-3 font-mono"
                    style={{ color: trade.pnl >= 0 ? '#22c55e' : '#ef4444' }}
                  >
                    {trade.pnl >= 0 ? '+' : ''}{trade.pnl.toFixed(2)}
                  </td>
                  <td className="px-5 py-3 text-gray-500 text-xs">{trade.opened_at}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </div>
  );
}

function StatCard({
  label,
  value,
  valueColor = '#e5e7eb',
}: {
  label: string;
  value: string;
  valueColor?: string;
}) {
  return (
    <div
      className="rounded-xl p-4 border border-white/5"
      style={{ backgroundColor: '#111827' }}
    >
      <p className="text-xs text-gray-500 mb-1">{label}</p>
      <p className="text-xl font-bold" style={{ color: valueColor }}>
        {value}
      </p>
    </div>
  );
}

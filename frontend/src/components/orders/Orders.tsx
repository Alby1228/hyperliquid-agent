import { useState } from 'react';
import { useAppStore } from '../../store';
import { useOrders } from '../../hooks/useOrders';
type Tab = 'active' | 'history';

export default function OrdersPage() {
  const openPositions = useAppStore((s) => s.openPositions);
  const activeOrders = useAppStore((s) => s.activeOrders);
  const tradeHistory = useAppStore((s) => s.tradeHistory);
  const { cancelOrder, closePosition, loadMoreTrades, loadMoreOrders } = useOrders();

  const [tab, setTab] = useState<Tab>('active');
  const [tradePage, setTradePage] = useState(0);
  const [orderPage, setOrderPage] = useState(0);
  const pageSize = 20;

  const handleLoadMoreTrades = async () => {
    const nextPage = tradePage + 1;
    const more = await loadMoreTrades(nextPage, pageSize);
    if (more && more.length > 0) {
      setTradePage(nextPage);
    }
  };

  const _handleLoadMoreOrders = async () => {
    const nextPage = orderPage + 1;
    const more = await loadMoreOrders(nextPage, pageSize);
    if (more && more.length > 0) {
      setOrderPage(nextPage);
    }
  };
  void _handleLoadMoreOrders; // available for future pagination

  return (
    <div className="space-y-4">
      <h2 className="text-xl font-bold text-white">订单管理</h2>

      {/* Tabs */}
      <div className="flex gap-2">
        {(['active', 'history'] as Tab[]).map((t) => (
          <button
            key={t}
            onClick={() => setTab(t)}
            className="px-4 py-2 rounded-lg text-sm font-medium transition-colors border"
            style={{
              backgroundColor: tab === t ? 'rgba(99, 102, 241, 0.15)' : 'transparent',
              borderColor: tab === t ? '#6366f1' : 'rgba(255,255,255,0.1)',
              color: tab === t ? '#c7d2fe' : '#9ca3af',
            }}
          >
            {t === 'active' ? '当前订单' : '历史记录'}
          </button>
        ))}
      </div>

      {/* Active Tab: Open Positions + Active Orders */}
      {tab === 'active' && (
        <div className="space-y-4">
          {/* Open Positions */}
          <div
            className="rounded-xl border border-white/5 overflow-hidden"
            style={{ backgroundColor: '#111827' }}
          >
            <div className="px-5 py-3 border-b border-white/5">
              <h3 className="text-sm font-semibold text-white">
                持仓列表 ({openPositions.length})
              </h3>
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
                    <th className="px-5 py-3">仓位</th>
                    <th className="px-5 py-3">入场价</th>
                    <th className="px-5 py-3">当前价</th>
                    <th className="px-5 py-3">盈亏</th>
                    <th className="px-5 py-3">杠杆</th>
                    <th className="px-5 py-3"></th>
                  </tr>
                </thead>
                <tbody>
                  {openPositions.map((pos, idx) => (
                    <tr
                      key={`${pos.coin}-${idx}`}
                      className="border-b border-white/5 hover:bg-white/5"
                    >
                      <td className="px-5 py-3 font-medium text-white">{pos.coin}</td>
                      <td className="px-5 py-3">
                        <DirectionBadge dir={pos.direction} />
                      </td>
                      <td className="px-5 py-3 text-gray-300">${pos.size.toFixed(2)}</td>
                      <td className="px-5 py-3 text-gray-300">${pos.entry_price.toFixed(4)}</td>
                      <td className="px-5 py-3 text-gray-300">${pos.current_price.toFixed(4)}</td>
                      <td
                        className="px-5 py-3 font-mono"
                        style={{ color: pos.pnl >= 0 ? '#22c55e' : '#ef4444' }}
                      >
                        {pos.pnl >= 0 ? '+' : ''}{pos.pnl.toFixed(2)}
                      </td>
                      <td className="px-5 py-3 text-gray-300">{pos.leverage}x</td>
                      <td className="px-5 py-3">
                        <button
                          onClick={() => closePosition(pos.coin)}
                          className="text-xs px-3 py-1 rounded font-medium"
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

          {/* Active Orders */}
          <div
            className="rounded-xl border border-white/5 overflow-hidden"
            style={{ backgroundColor: '#111827' }}
          >
            <div className="px-5 py-3 border-b border-white/5">
              <h3 className="text-sm font-semibold text-white">
                挂单列表 ({activeOrders.length})
              </h3>
            </div>
            {activeOrders.length === 0 ? (
              <div className="px-5 py-8 text-center text-sm text-gray-500">
                暂无挂单
              </div>
            ) : (
              <table className="w-full text-sm">
                <thead>
                  <tr className="text-left text-xs text-gray-500 uppercase tracking-wider border-b border-white/5">
                    <th className="px-5 py-3">币种</th>
                    <th className="px-5 py-3">方向</th>
                    <th className="px-5 py-3">类型</th>
                    <th className="px-5 py-3">数量</th>
                    <th className="px-5 py-3">价格</th>
                    <th className="px-5 py-3">状态</th>
                    <th className="px-5 py-3"></th>
                  </tr>
                </thead>
                <tbody>
                  {activeOrders.map((order) => (
                    <tr
                      key={order.id}
                      className="border-b border-white/5 hover:bg-white/5"
                    >
                      <td className="px-5 py-3 font-medium text-white">{order.coin}</td>
                      <td className="px-5 py-3">
                        <DirectionBadge dir={order.direction} />
                      </td>
                      <td className="px-5 py-3 text-gray-300 capitalize">
                        {order.type === 'limit' ? '限价单' : order.type === 'market' ? '市价单' : order.type === 'stop_loss' ? '止损单' : order.type === 'take_profit' ? '止盈单' : order.type}
                      </td>
                      <td className="px-5 py-3 text-gray-300">${order.size.toFixed(2)}</td>
                      <td className="px-5 py-3 text-gray-300">${order.price.toFixed(4)}</td>
                      <td className="px-5 py-3">
                        <span className="text-xs px-2 py-0.5 rounded bg-yellow-400/10 text-yellow-400">
                          {order.status === 'open' ? '待成交' : order.status === 'filled' ? '已成交' : order.status === 'cancelled' ? '已取消' : order.status}
                        </span>
                      </td>
                      <td className="px-5 py-3">
                        <button
                          onClick={() => cancelOrder(order.coin, order.id)}
                          className="text-xs px-3 py-1 rounded font-medium"
                          style={{
                            backgroundColor: 'rgba(239, 68, 68, 0.15)',
                            color: '#fca5a5',
                          }}
                        >
                          取消
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </div>
        </div>
      )}

      {/* History Tab: Trade History */}
      {tab === 'history' && (
        <div
          className="rounded-xl border border-white/5 overflow-hidden"
          style={{ backgroundColor: '#111827' }}
        >
          <div className="px-5 py-3 border-b border-white/5">
            <h3 className="text-sm font-semibold text-white">交易历史</h3>
          </div>
          {tradeHistory.length === 0 ? (
            <div className="px-5 py-8 text-center text-sm text-gray-500">
              暂无交易记录
            </div>
          ) : (
            <>
              <table className="w-full text-sm">
                <thead>
                  <tr className="text-left text-xs text-gray-500 uppercase tracking-wider border-b border-white/5">
                    <th className="px-5 py-3">币种</th>
                    <th className="px-5 py-3">方向</th>
                    <th className="px-5 py-3">仓位</th>
                    <th className="px-5 py-3">价格</th>
                    <th className="px-5 py-3">盈亏</th>
                    <th className="px-5 py-3">状态</th>
                    <th className="px-5 py-3">时间</th>
                    <th className="px-5 py-3">AI 理由</th>
                  </tr>
                </thead>
                <tbody>
                  {tradeHistory.map((trade) => (
                    <tr
                      key={trade.id}
                      className="border-b border-white/5 hover:bg-white/5"
                    >
                      <td className="px-5 py-3 font-medium text-white">{trade.coin}</td>
                      <td className="px-5 py-3">
                        <DirectionBadge dir={trade.direction} />
                      </td>
                      <td className="px-5 py-3 text-gray-300">${trade.size.toFixed(2)}</td>
                      <td className="px-5 py-3 text-gray-300">${trade.price.toFixed(4)}</td>
                      <td
                        className="px-5 py-3 font-mono"
                        style={{ color: trade.pnl >= 0 ? '#22c55e' : '#ef4444' }}
                      >
                        {trade.pnl >= 0 ? '+' : ''}{trade.pnl.toFixed(2)}
                      </td>
                      <td className="px-5 py-3">
                        <span
                          className="text-xs px-2 py-0.5 rounded"
                          style={{
                            backgroundColor:
                              trade.status === 'closed'
                                ? 'rgba(34, 197, 94, 0.1)'
                                : 'rgba(245, 158, 11, 0.1)',
                            color: trade.status === 'closed' ? '#22c55e' : '#f59e0b',
                          }}
                        >
                          {trade.status === 'closed' ? '已平仓' : trade.status === 'open' ? '持仓中' : trade.status}
                        </span>
                      </td>
                      <td className="px-5 py-3 text-gray-500 text-xs">{trade.opened_at}</td>
                      <td className="px-5 py-3 text-gray-500 text-xs max-w-[200px] truncate">
                        {trade.ai_reason || '-'}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
              <div className="px-5 py-3 text-center">
                <button
                  onClick={handleLoadMoreTrades}
                  className="text-xs text-indigo-400 hover:text-indigo-300"
                >
                  加载更多
                </button>
              </div>
            </>
          )}
        </div>
      )}
    </div>
  );
}

function DirectionBadge({ dir }: { dir: string }) {
  return (
    <span
      className="text-xs font-semibold px-2 py-0.5 rounded"
      style={{
        color: dir === 'long' ? '#22c55e' : '#ef4444',
        backgroundColor:
          dir === 'long'
            ? 'rgba(34, 197, 94, 0.1)'
            : 'rgba(239, 68, 68, 0.1)',
      }}
    >
      {dir === 'long' ? '多头' : '空头'}
    </span>
  );
}

import { useState } from 'react';
import { useAppStore } from '../../store';
import type { ScannedCoin } from '../../types';

export default function ScannerPage() {
  const scannerResults = useAppStore((s) => s.scannerResults);
  const agentRunning = useAppStore((s) => s.agentRunning);
  const [expandedCoin, setExpandedCoin] = useState<string | null>(null);

  const toggleExpand = (coin: string) => {
    setExpandedCoin((prev) => (prev === coin ? null : coin));
  };

  if (!agentRunning) {
    return (
      <div className="space-y-4">
        <h2 className="text-xl font-bold text-white">扫描器</h2>
        <div
          className="rounded-xl p-10 border border-white/5 text-center"
          style={{ backgroundColor: '#111827' }}
        >
          <p className="text-gray-500 text-sm">
            启动代理以开始扫描交易机会。
          </p>
        </div>
      </div>
    );
  }

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <h2 className="text-xl font-bold text-white">扫描器</h2>
        <span className="text-xs text-gray-500">
          已扫描 {scannerResults.length} 个币种
        </span>
      </div>

      {scannerResults.length === 0 ? (
        <div
          className="rounded-xl p-10 border border-white/5 text-center"
          style={{ backgroundColor: '#111827' }}
        >
          <p className="text-gray-500 text-sm">
            暂无扫描结果，等待扫描周期...
          </p>
        </div>
      ) : (
        <div
          className="rounded-xl border border-white/5 overflow-hidden"
          style={{ backgroundColor: '#111827' }}
        >
          <table className="w-full text-sm">
            <thead>
              <tr className="text-left text-xs text-gray-500 uppercase tracking-wider border-b border-white/5">
                <th className="px-5 py-3 w-10">#</th>
                <th className="px-5 py-3">币种</th>
                <th className="px-5 py-3">评分</th>
                <th className="px-5 py-3">价格</th>
                <th className="px-5 py-3">24h涨跌</th>
                <th className="px-5 py-3">交易量</th>
                <th className="px-5 py-3">资金费率</th>
              </tr>
            </thead>
            <tbody>
              {scannerResults
                .sort((a, b) => b.score - a.score)
                .map((coin, idx) => (
                  <CoinRow
                    key={coin.coin}
                    coin={coin}
                    rank={idx + 1}
                    expanded={expandedCoin === coin.coin}
                    onToggle={() => toggleExpand(coin.coin)}
                  />
                ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}

function CoinRow({
  coin,
  rank,
  expanded,
  onToggle,
}: {
  coin: ScannedCoin;
  rank: number;
  expanded: boolean;
  onToggle: () => void;
}) {
  const scoreColor =
    coin.score >= 70 ? '#22c55e' : coin.score >= 40 ? '#f59e0b' : '#6b7280';

  return (
    <>
      <tr
        onClick={onToggle}
        className="border-b border-white/5 hover:bg-white/5 transition-colors cursor-pointer"
      >
        <td className="px-5 py-3 text-gray-500">{rank}</td>
        <td className="px-5 py-3 font-medium text-white">{coin.coin}</td>
        <td className="px-5 py-3">
          <span className="font-mono text-sm font-bold" style={{ color: scoreColor }}>
            {coin.score.toFixed(1)}
          </span>
        </td>
        <td className="px-5 py-3 text-gray-300">
          ${coin.price < 0.01 ? coin.price.toFixed(6) : coin.price.toFixed(4)}
        </td>
        <td
          className="px-5 py-3 font-mono text-sm"
          style={{ color: coin.change_24h >= 0 ? '#22c55e' : '#ef4444' }}
        >
          {coin.change_24h >= 0 ? '+' : ''}
          {coin.change_24h.toFixed(2)}%
        </td>
        <td className="px-5 py-3 text-gray-300">
          {formatVolume(coin.volume_24h)}
        </td>
        <td className="px-5 py-3">
          <span
            className={`font-mono text-sm ${
              Math.abs(coin.funding_rate) > 0.005
                ? 'text-yellow-400'
                : 'text-gray-400'
            }`}
          >
            {(coin.funding_rate * 100).toFixed(4)}%
          </span>
        </td>
      </tr>

      {/* Expanded factor breakdown */}
      {expanded && (
        <tr>
          <td colSpan={7} className="px-5 py-4" style={{ backgroundColor: 'rgba(0,0,0,0.2)' }}>
            <div className="grid grid-cols-3 gap-4 text-sm">
              <div>
                <p className="text-xs text-gray-500 mb-2 font-semibold uppercase tracking-wide">
                  因子得分
                </p>
                {coin.factor_scores &&
                  Object.entries(coin.factor_scores).map(([key, val]) => (
                    <div key={key} className="flex justify-between py-1">
                      <span className="text-gray-400">
                        {key.replace(/_/g, ' ')}
                      </span>
                      <span className="font-mono text-gray-300">{val.toFixed(1)}</span>
                    </div>
                  ))}
                {(!coin.factor_scores ||
                  Object.keys(coin.factor_scores).length === 0) && (
                  <span className="text-gray-600">暂无因子数据</span>
                )}
              </div>

              <div>
                <p className="text-xs text-gray-500 mb-2 font-semibold uppercase tracking-wide">
                  市场数据
                </p>
                <div className="flex justify-between py-1">
                  <span className="text-gray-400">市值</span>
                  <span className="font-mono text-gray-300">
                    {formatVolume(coin.market_cap)}
                  </span>
                </div>
                <div className="flex justify-between py-1">
                  <span className="text-gray-400">持仓量</span>
                  <span className="font-mono text-gray-300">
                    {formatVolume(coin.open_interest)}
                  </span>
                </div>
                <div className="flex justify-between py-1">
                  <span className="text-gray-400">上线时长</span>
                  <span className="font-mono text-gray-300">
                    {coin.hours_since_listed.toFixed(1)}小时
                  </span>
                </div>
              </div>

              {coin.ai_reasoning && (
                <div>
                  <p className="text-xs text-gray-500 mb-2 font-semibold uppercase tracking-wide">
                    AI 分析
                  </p>
                  <p className="text-gray-400 leading-relaxed text-xs">
                    {coin.ai_reasoning}
                  </p>
                </div>
              )}
            </div>
          </td>
        </tr>
      )}
    </>
  );
}

function formatVolume(v: number): string {
  if (v >= 1_000_000_000) return `$${(v / 1_000_000_000).toFixed(1)}B`;
  if (v >= 1_000_000) return `$${(v / 1_000_000).toFixed(1)}M`;
  if (v >= 1_000) return `$${(v / 1_000).toFixed(1)}K`;
  return `$${v.toFixed(2)}`;
}

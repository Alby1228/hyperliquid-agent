import { useState, useEffect } from 'react';
import { useAppStore } from '../../store';
import { useConfig } from '../../hooks/useConfig';
import type { ScannerConfig } from '../../types';

const DEFAULTS: ScannerConfig = {
  weight_new_listing: 25,
  weight_volatility: 20,
  weight_volume_surge: 20,
  weight_funding_extreme: 15,
  weight_market_cap: 20,
  weight_liquidity: 0.1,
  weight_listing_age: 0.05,
  min_daily_volume_usd: 100_000,
  new_listing_max_hours: 72,
  volume_surge_multiplier: 3,
  funding_rate_threshold: 0.005,
  max_market_cap_usd: 50_000_000_000,
  top_n_candidates: 20,
  scan_interval_seconds: 60,
  decision_interval_minutes: 60,
  allowed_coins: [],
  blocked_coins: [],
  min_score_threshold: 30,
};

export default function StrategyConfigPage() {
  const storedCfg = useAppStore((s) => s.scannerConfig);
  const { saveScannerConfig, loadScannerConfig } = useConfig();

  const [cfg, setCfg] = useState<ScannerConfig>(storedCfg || DEFAULTS);
  const [saveMsg, setSaveMsg] = useState('');
  const [saving, setSaving] = useState(false);
  const [whitelistInput, setWhitelistInput] = useState('');
  const [blacklistInput, setBlacklistInput] = useState('');

  // Older saved configs predate decision_interval_minutes — fall back to 60m.
  const normalize = (c: ScannerConfig): ScannerConfig => ({
    ...c,
    decision_interval_minutes: c.decision_interval_minutes || 60,
  });

  // Auto-load from backend on mount.
  useEffect(() => {
    loadScannerConfig().then((c) => {
      if (c && c.top_n_candidates > 0) setCfg(normalize(c));
    });
  }, []);

  // Sync from store when it changes.
  useEffect(() => {
    if (storedCfg && storedCfg.top_n_candidates > 0) setCfg(normalize(storedCfg));
  }, [storedCfg]);

  const loadFromBackend = async () => {
    try {
      const c = await loadScannerConfig();
      if (c && c.top_n_candidates > 0) setCfg(normalize(c));
    } catch {}
  };

  const update = (field: keyof ScannerConfig, value: any) => {
    setCfg((prev) => ({ ...prev, [field]: value }));
  };

  const handleSave = async () => {
    setSaving(true);
    setSaveMsg('');
    try {
      const err = await saveScannerConfig(cfg);
      setSaveMsg(err ? `错误: ${err}` : '已保存');
    } catch {
      setSaveMsg('保存失败');
    }
    setSaving(false);
    setTimeout(() => setSaveMsg(''), 2500);
  };

  const addTo = (list: 'allowed_coins' | 'blocked_coins', input: string, setInput: (v: string) => void) => {
    const coin = input.trim().toUpperCase();
    if (coin && !cfg[list].includes(coin)) {
      update(list, [...cfg[list], coin]);
      setInput('');
    }
  };

  const removeFrom = (list: 'allowed_coins' | 'blocked_coins', coin: string) => {
    update(list, cfg[list].filter((c) => c !== coin));
  };

  const sum = cfg.weight_new_listing + cfg.weight_volatility + cfg.weight_volume_surge + cfg.weight_funding_extreme + cfg.weight_market_cap;

  return (
    <div className="max-w-2xl space-y-6">
      <div className="flex items-center justify-between">
        <h2 className="text-xl font-bold text-white">策略配置</h2>
        <button onClick={loadFromBackend} className="text-xs text-indigo-400 hover:text-indigo-300">
          从服务器加载
        </button>
      </div>

      <div className="rounded-xl p-6 border border-white/5 space-y-5" style={{ backgroundColor: '#111827' }}>
        {/* Factor Weights */}
        <div>
          <h3 className="text-sm font-semibold text-white">因子权重</h3>
          <p className="text-xs text-gray-500 mt-0.5 mb-4">权重越高 = 对币种评分影响越大</p>

          <SliderField label="新上市币种" value={cfg.weight_new_listing} onChange={(v) => update('weight_new_listing', v)} />
          <SliderField label="波动率" value={cfg.weight_volatility} onChange={(v) => update('weight_volatility', v)} />
          <SliderField label="成交量激增" value={cfg.weight_volume_surge} onChange={(v) => update('weight_volume_surge', v)} />
          <SliderField label="资金费率极端值" value={cfg.weight_funding_extreme} onChange={(v) => update('weight_funding_extreme', v)} />
          <SliderField label="市值" value={cfg.weight_market_cap} onChange={(v) => update('weight_market_cap', v)} />

          <div className="text-xs text-right">
            合计: <span className={Math.abs(sum - 100) > 10 ? 'text-yellow-400' : 'text-green-400'}>{sum.toFixed(1)}</span>
          </div>
        </div>

        <hr className="border-white/5" />

        {/* Thresholds */}
        <div>
          <h3 className="text-sm font-semibold text-white mb-4">阈值设置</h3>
          <NumField label="新上市最大时长 (小时)" value={cfg.new_listing_max_hours} onChange={(v) => update('new_listing_max_hours', v)} />
          <NumField label="成交量激增倍数" value={cfg.volume_surge_multiplier} onChange={(v) => update('volume_surge_multiplier', v)} step={0.1} />
          <NumField label="资金费率阈值" value={cfg.funding_rate_threshold} onChange={(v) => update('funding_rate_threshold', v)} step={0.001} />
          <NumField label="最大市值 (USD)" value={cfg.max_market_cap_usd} onChange={(v) => update('max_market_cap_usd', v)} step={1_000_000_000} />
        </div>

        <hr className="border-white/5" />

        {/* Scan Settings */}
        <div>
          <h3 className="text-sm font-semibold text-white mb-4">扫描设置</h3>
          <NumField label="候选币种数量" value={cfg.top_n_candidates} onChange={(v) => update('top_n_candidates', v)} />
          <NumField label="扫描间隔 (秒)" value={cfg.scan_interval_seconds} onChange={(v) => update('scan_interval_seconds', v)} />
          <NumField label="决策周期 (分钟)" value={cfg.decision_interval_minutes} onChange={(v) => update('decision_interval_minutes', v)} />
          <NumField label="最低评分阈值" value={cfg.min_score_threshold} onChange={(v) => update('min_score_threshold', v)} />
        </div>

        <hr className="border-white/5" />

        {/* Whitelist */}
        <div>
          <label className="block text-xs font-medium text-gray-400 mb-1.5">允许列表 (为空 = 全部允许)</label>
          <div className="flex gap-2 mb-2">
            <input type="text" value={whitelistInput} onChange={(e) => setWhitelistInput(e.target.value)}
              onKeyDown={(e) => e.key === 'Enter' && addTo('allowed_coins', whitelistInput, setWhitelistInput)}
              placeholder="ETH" className="flex-1 px-3 py-2 rounded-lg text-sm border border-white/10 text-white placeholder-gray-600 bg-[#0a0c14] focus:outline-none focus:ring-1 focus:ring-indigo-500" />
            <button onClick={() => addTo('allowed_coins', whitelistInput, setWhitelistInput)}
              className="px-3 py-2 rounded-lg text-xs font-semibold border border-white/10 text-gray-300 hover:bg-white/5">添加</button>
          </div>
          <div className="flex flex-wrap gap-1.5">
            {(cfg.allowed_coins ?? []).map((c) => <Tag key={c} label={c} onRemove={() => removeFrom('allowed_coins', c)} />)}
          </div>
        </div>

        {/* Blacklist */}
        <div>
          <label className="block text-xs font-medium text-gray-400 mb-1.5">禁用列表</label>
          <div className="flex gap-2 mb-2">
            <input type="text" value={blacklistInput} onChange={(e) => setBlacklistInput(e.target.value)}
              onKeyDown={(e) => e.key === 'Enter' && addTo('blocked_coins', blacklistInput, setBlacklistInput)}
              placeholder="BTC" className="flex-1 px-3 py-2 rounded-lg text-sm border border-white/10 text-white placeholder-gray-600 bg-[#0a0c14] focus:outline-none focus:ring-1 focus:ring-indigo-500" />
            <button onClick={() => addTo('blocked_coins', blacklistInput, setBlacklistInput)}
              className="px-3 py-2 rounded-lg text-xs font-semibold border border-white/10 text-gray-300 hover:bg-white/5">添加</button>
          </div>
          <div className="flex flex-wrap gap-1.5">
            {(cfg.blocked_coins ?? []).map((c) => <Tag key={c} label={c} onRemove={() => removeFrom('blocked_coins', c)} />)}
          </div>
        </div>

        {saveMsg && (
          <div className={`px-3 py-2 rounded-lg text-sm ${saveMsg.startsWith('错误') || saveMsg.startsWith('保存失败') ? 'text-red-400 bg-red-400/10' : 'text-green-400 bg-green-400/10'}`}>
            {saveMsg}
          </div>
        )}

        <button onClick={handleSave} disabled={saving}
          className="px-6 py-2.5 rounded-lg text-sm font-semibold disabled:opacity-50"
          style={{ backgroundColor: '#6366f1', color: '#fff' }}>
          {saving ? '保存中...' : '保存'}
        </button>
      </div>
    </div>
  );
}

function SliderField({ label, value, onChange }: { label: string; value: number; onChange: (v: number) => void }) {
  return (
    <div className="mb-3">
      <label className="block text-xs font-medium text-gray-400 mb-1">{label}: <span className="text-indigo-400">{value.toFixed(0)}</span></label>
      <input type="range" min={0} max={100} step={1} value={value}
        onChange={(e) => onChange(parseFloat(e.target.value))} className="w-full accent-indigo-500" />
    </div>
  );
}

function NumField({ label, value, onChange, step = 1 }: { label: string; value: number; onChange: (v: number) => void; step?: number }) {
  return (
    <div className="mb-3">
      <label className="block text-xs font-medium text-gray-400 mb-1">{label}</label>
      <input type="number" value={value} step={step}
        onChange={(e) => onChange(parseFloat(e.target.value) || 0)}
        className="w-full px-3 py-2 rounded-lg text-sm border border-white/10 text-white bg-[#0a0c14] focus:outline-none focus:ring-1 focus:ring-indigo-500" />
    </div>
  );
}

function Tag({ label, onRemove }: { label: string; onRemove: () => void }) {
  return (
    <span className="inline-flex items-center gap-1 px-2 py-1 rounded text-xs font-medium" style={{ backgroundColor: 'rgba(99, 102, 241, 0.15)', color: '#c7d2fe' }}>
      {label}
      <button onClick={onRemove} className="hover:text-white">&times;</button>
    </span>
  );
}

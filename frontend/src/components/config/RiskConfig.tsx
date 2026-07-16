import { useState, useEffect } from 'react';
import { useAppStore } from '../../store';
import { useConfig } from '../../hooks/useConfig';
import type { RiskConfig as RiskConfigType } from '../../types';

const defaultCfg: RiskConfigType = {
  position_size_usd: 100,
  max_position_pct: 100,
  max_total_exposure_pct: 200,
  max_concurrent_positions: 5,
  default_leverage: 3,
  max_leverage: 10,
  stop_loss_pct: 2,
  take_profit_pct: 4,
  trailing_stop_pct: 1.5,
  daily_drawdown_limit_pct: 5,
  weekly_drawdown_limit_pct: 10,
  max_slippage_pct: 0.5,
  cooldown_minutes: 5,
  max_daily_trades: 20,
};

const leverageOptions = [1, 2, 3, 5, 10, 20];

export default function RiskConfigPage() {
  const storedCfg = useAppStore((s) => s.riskConfig);
  const { loadRiskConfig, saveRiskConfig } = useConfig();

  const [cfg, setCfg] = useState<RiskConfigType>(storedCfg || defaultCfg);
  const [saveMsg, setSaveMsg] = useState('');
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    loadRiskConfig().then((c) => {
      if (c) setCfg(c);
    });
  }, []);

  useEffect(() => {
    if (storedCfg) setCfg(storedCfg);
  }, [storedCfg]);

  const update = (field: keyof RiskConfigType, value: number) => {
    setCfg((prev) => ({ ...prev, [field]: value }));
  };

  const handleSave = async () => {
    setSaving(true);
    setSaveMsg('');
    const err = await saveRiskConfig(cfg);
    if (err) {
      setSaveMsg(`错误: ${err}`);
    } else {
      setSaveMsg('保存成功');
      setTimeout(() => setSaveMsg(''), 3000);
    }
    setSaving(false);
  };

  return (
    <div className="max-w-2xl space-y-6">
      <h2 className="text-xl font-bold text-white">风控配置</h2>

      <div
        className="rounded-xl p-6 border border-white/5 space-y-5"
        style={{ backgroundColor: '#111827' }}
      >
        {/* Position Sizing */}
        <SectionTitle title="仓位设置" />
        <NumField
          label="单笔仓位 (USD)"
          value={cfg.position_size_usd}
          onChange={(v) => update('position_size_usd', v)}
          step={10}
        />
        <PctSlider
          label="最大仓位占比"
          value={cfg.max_position_pct}
          onChange={(v) => update('max_position_pct', v)}
        />
        <PctSlider
          label="最大总敞口占比"
          value={cfg.max_total_exposure_pct}
          onChange={(v) => update('max_total_exposure_pct', v)}
        />
        <NumField
          label="最大同时持仓数"
          value={cfg.max_concurrent_positions}
          onChange={(v) => update('max_concurrent_positions', v)}
        />

        <hr className="border-white/5" />

        {/* Leverage */}
        <SectionTitle title="杠杆设置" />
        <div>
          <label className="block text-xs font-medium text-gray-400 mb-1.5">
            默认杠杆
          </label>
          <select
            value={cfg.default_leverage}
            onChange={(e) => update('default_leverage', parseInt(e.target.value))}
            className="w-full px-3 py-2 rounded-lg text-sm border border-white/10 text-white focus:outline-none focus:ring-1 focus:ring-indigo-500"
            style={{ backgroundColor: '#0a0c14' }}
          >
            {leverageOptions.map((l) => (
              <option key={l} value={l}>
                {l}x
              </option>
            ))}
          </select>
        </div>

        <div>
          <label className="block text-xs font-medium text-gray-400 mb-1.5">
            最大杠杆
          </label>
          <select
            value={cfg.max_leverage}
            onChange={(e) => update('max_leverage', parseInt(e.target.value))}
            className="w-full px-3 py-2 rounded-lg text-sm border border-white/10 text-white focus:outline-none focus:ring-1 focus:ring-indigo-500"
            style={{ backgroundColor: '#0a0c14' }}
          >
            {leverageOptions.map((l) => (
              <option key={l} value={l}>
                {l}x
              </option>
            ))}
          </select>
        </div>

        <hr className="border-white/5" />

        {/* Exit Strategy */}
        <SectionTitle title="出场策略" />
        <NumField
          label="止损比例 %"
          value={cfg.stop_loss_pct}
          onChange={(v) => update('stop_loss_pct', v)}
          step={0.1}
        />
        <NumField
          label="止盈比例 %"
          value={cfg.take_profit_pct}
          onChange={(v) => update('take_profit_pct', v)}
          step={0.1}
        />
        <NumField
          label="移动止损比例 %"
          value={cfg.trailing_stop_pct}
          onChange={(v) => update('trailing_stop_pct', v)}
          step={0.1}
        />

        <hr className="border-white/5" />

        {/* Drawdown Limits */}
        <SectionTitle title="回撤限制" />
        <NumField
          label="每日回撤限制 %"
          value={cfg.daily_drawdown_limit_pct}
          onChange={(v) => update('daily_drawdown_limit_pct', v)}
          step={0.5}
        />
        <NumField
          label="每周回撤限制 %"
          value={cfg.weekly_drawdown_limit_pct}
          onChange={(v) => update('weekly_drawdown_limit_pct', v)}
          step={0.5}
        />

        <hr className="border-white/5" />

        {/* Trade Limits */}
        <SectionTitle title="交易限制" />
        <NumField
          label="最大滑点 %"
          value={cfg.max_slippage_pct}
          onChange={(v) => update('max_slippage_pct', v)}
          step={0.1}
        />
        <NumField
          label="冷却时间 (分钟)"
          value={cfg.cooldown_minutes}
          onChange={(v) => update('cooldown_minutes', v)}
        />
        <NumField
          label="每日最大交易次数"
          value={cfg.max_daily_trades}
          onChange={(v) => update('max_daily_trades', v)}
        />

        {/* Save message */}
        {saveMsg && (
          <div
            className={`px-3 py-2 rounded-lg text-sm ${
              saveMsg.startsWith('错误')
                ? 'text-red-400 bg-red-400/10'
                : 'text-green-400 bg-green-400/10'
            }`}
          >
            {saveMsg}
          </div>
        )}

        <button
          onClick={handleSave}
          disabled={saving}
          className="px-6 py-2.5 rounded-lg text-sm font-semibold transition-colors disabled:opacity-50"
          style={{ backgroundColor: '#6366f1', color: '#fff' }}
        >
          {saving ? '保存中...' : '保存'}
        </button>
      </div>
    </div>
  );
}

function SectionTitle({ title }: { title: string }) {
  return <h3 className="text-sm font-semibold text-white">{title}</h3>;
}

function NumField({
  label,
  value,
  onChange,
  step = 1,
}: {
  label: string;
  value: number;
  onChange: (v: number) => void;
  step?: number;
}) {
  return (
    <div>
      <label className="block text-xs font-medium text-gray-400 mb-1.5">{label}</label>
      <input
        type="number"
        value={value}
        step={step}
        onChange={(e) => onChange(parseFloat(e.target.value) || 0)}
        className="w-full px-3 py-2 rounded-lg text-sm border border-white/10 text-white focus:outline-none focus:ring-1 focus:ring-indigo-500"
        style={{ backgroundColor: '#0a0c14' }}
      />
    </div>
  );
}

function PctSlider({
  label,
  value,
  onChange,
}: {
  label: string;
  value: number;
  onChange: (v: number) => void;
}) {
  return (
    <div>
      <label className="block text-xs font-medium text-gray-400 mb-1.5">
        {label}: <span className="text-indigo-400">{value.toFixed(0)}%</span>
      </label>
      <input
        type="range"
        min={0}
        max={500}
        step={5}
        value={value}
        onChange={(e) => onChange(parseFloat(e.target.value))}
        className="w-full accent-indigo-500"
      />
    </div>
  );
}

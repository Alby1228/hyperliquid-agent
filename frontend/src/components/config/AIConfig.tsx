import { useState, useEffect } from 'react';
import { useAppStore } from '../../store';
import { useConfig } from '../../hooks/useConfig';
import type { AIConfig as AIConfigType } from '../../types';

const defaultCfg: AIConfigType = {
  provider: 'openai',
  base_url: 'https://api.openai.com/v1',
  api_key: '',
  model: 'gpt-4o',
  light_model: 'gpt-4o-mini',
  system_prompt: '',
  temperature: 0.3,
  max_tokens: 2000,
};

export default function AIConfigPage() {
  const storedCfg = useAppStore((s) => s.aiConfig);
  const { loadAIConfig, saveAIConfig, testAIConnection } = useConfig();

  const [cfg, setCfg] = useState<AIConfigType>(storedCfg || defaultCfg);
  const [saveMsg, setSaveMsg] = useState('');
  const [testMsg, setTestMsg] = useState('');
  const [testing, setTesting] = useState(false);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    loadAIConfig().then((c) => {
      if (c) setCfg(c);
    });
  }, []);

  useEffect(() => {
    if (storedCfg) setCfg(storedCfg);
  }, [storedCfg]);

  const update = (field: keyof AIConfigType, value: string | number) => {
    setCfg((prev) => ({ ...prev, [field]: value }));
  };

  const handleSave = async () => {
    setSaving(true);
    setSaveMsg('');
    const err = await saveAIConfig(cfg);
    if (err) {
      setSaveMsg(`错误: ${err}`);
    } else {
      setSaveMsg('保存成功');
      setTimeout(() => setSaveMsg(''), 3000);
    }
    setSaving(false);
  };

  const handleTest = async () => {
    setTesting(true);
    setTestMsg('');
    const err = await testAIConnection(cfg);
    if (err) {
      setTestMsg(`连接失败: ${err}`);
    } else {
      setTestMsg('连接成功');
      setTimeout(() => setTestMsg(''), 5000);
    }
    setTesting(false);
  };

  const providers = [
    { value: 'openai', label: 'OpenAI' },
    { value: 'deepseek', label: 'DeepSeek' },
    { value: 'anthropic', label: 'Anthropic' },
    { value: 'custom', label: '自定义' },
  ];

  return (
    <div className="max-w-2xl space-y-6">
      <h2 className="text-xl font-bold text-white">AI 配置</h2>

      <div
        className="rounded-xl p-6 border border-white/5 space-y-5"
        style={{ backgroundColor: '#111827' }}
      >
        {/* Provider */}
        <FormField label="服务商">
          <select
            value={cfg.provider}
            onChange={(e) => update('provider', e.target.value)}
            className="w-full px-3 py-2 rounded-lg text-sm border border-white/10 text-white focus:outline-none focus:ring-1 focus:ring-indigo-500"
            style={{ backgroundColor: '#0a0c14' }}
          >
            {providers.map((p) => (
              <option key={p.value} value={p.value}>
                {p.label}
              </option>
            ))}
          </select>
        </FormField>

        {/* Base URL */}
        <FormField label="接口地址">
          <input
            type="text"
            value={cfg.base_url}
            onChange={(e) => update('base_url', e.target.value)}
            className="w-full px-3 py-2 rounded-lg text-sm border border-white/10 text-white placeholder-gray-600 focus:outline-none focus:ring-1 focus:ring-indigo-500"
            style={{ backgroundColor: '#0a0c14' }}
          />
        </FormField>

        {/* API Key */}
        <FormField label="API 密钥">
          <input
            type="password"
            value={cfg.api_key}
            onChange={(e) => update('api_key', e.target.value)}
            placeholder="sk-..."
            className="w-full px-3 py-2 rounded-lg text-sm border border-white/10 text-white placeholder-gray-600 focus:outline-none focus:ring-1 focus:ring-indigo-500"
            style={{ backgroundColor: '#0a0c14' }}
          />
        </FormField>

        {/* Model */}
        <FormField label="模型（主力：首席/技术/衍生品）">
          <input
            type="text"
            value={cfg.model}
            onChange={(e) => update('model', e.target.value)}
            placeholder="gpt-4o"
            className="w-full px-3 py-2 rounded-lg text-sm border border-white/10 text-white placeholder-gray-600 focus:outline-none focus:ring-1 focus:ring-indigo-500"
            style={{ backgroundColor: '#0a0c14' }}
          />
        </FormField>

        {/* Light Model */}
        <FormField label="轻量模型（情绪/链上 Agent 可选便宜模型）">
          <input
            type="text"
            value={cfg.light_model}
            onChange={(e) => update('light_model', e.target.value)}
            placeholder="gpt-4o-mini（留空则复用主力模型）"
            className="w-full px-3 py-2 rounded-lg text-sm border border-white/10 text-white placeholder-gray-600 focus:outline-none focus:ring-1 focus:ring-indigo-500"
            style={{ backgroundColor: '#0a0c14' }}
          />
        </FormField>

        {/* System Prompt */}
        <FormField label="系统提示词">
          <textarea
            rows={4}
            value={cfg.system_prompt}
            onChange={(e) => update('system_prompt', e.target.value)}
            className="w-full px-3 py-2 rounded-lg text-sm border border-white/10 text-white placeholder-gray-600 focus:outline-none focus:ring-1 focus:ring-indigo-500 resize-y"
            style={{ backgroundColor: '#0a0c14' }}
          />
        </FormField>

        {/* Temperature */}
        <FormField label={`随机性: ${cfg.temperature.toFixed(1)}`}>
          <input
            type="range"
            min={0}
            max={2}
            step={0.1}
            value={cfg.temperature}
            onChange={(e) => update('temperature', parseFloat(e.target.value))}
            className="w-full accent-indigo-500"
          />
          <div className="flex justify-between text-xs text-gray-600 mt-1">
            <span>0 (确定性输出)</span>
            <span>2 (高创造性)</span>
          </div>
        </FormField>

        {/* Max Tokens */}
        <FormField label="最大 Token 数">
          <input
            type="number"
            value={cfg.max_tokens}
            onChange={(e) => update('max_tokens', parseInt(e.target.value) || 0)}
            className="w-full px-3 py-2 rounded-lg text-sm border border-white/10 text-white focus:outline-none focus:ring-1 focus:ring-indigo-500"
            style={{ backgroundColor: '#0a0c14' }}
          />
        </FormField>

        {/* Messages */}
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
        {testMsg && (
          <div
            className={`px-3 py-2 rounded-lg text-sm ${
              testMsg.startsWith('连接失败')
                ? 'text-red-400 bg-red-400/10'
                : 'text-green-400 bg-green-400/10'
            }`}
          >
            {testMsg}
          </div>
        )}

        {/* Buttons */}
        <div className="flex gap-3">
          <button
            onClick={handleSave}
            disabled={saving}
            className="px-6 py-2.5 rounded-lg text-sm font-semibold transition-colors disabled:opacity-50"
            style={{ backgroundColor: '#6366f1', color: '#fff' }}
          >
            {saving ? '保存中...' : '保存'}
          </button>
          <button
            onClick={handleTest}
            disabled={testing}
            className="px-6 py-2.5 rounded-lg text-sm font-semibold transition-colors disabled:opacity-50 border border-white/10"
            style={{ backgroundColor: 'transparent', color: '#e5e7eb' }}
          >
            {testing ? '测试中...' : '测试连接'}
          </button>
        </div>
      </div>
    </div>
  );
}

function FormField({
  label,
  children,
}: {
  label: string;
  children: React.ReactNode;
}) {
  return (
    <div>
      <label className="block text-xs font-medium text-gray-400 mb-1.5">
        {label}
      </label>
      {children}
    </div>
  );
}

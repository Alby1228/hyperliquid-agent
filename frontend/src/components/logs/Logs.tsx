import { useState, useEffect, useRef } from 'react';
import { App } from '../../../bindings/hyperliquid-agent/internal/app';
import { useAppStore } from '../../store';
import type { LogEntry } from '../../types';

const levels = ['All', 'INFO', 'WARN', 'ERROR'] as const;
type LogLevel = (typeof levels)[number];

export default function LogsPage() {
  const logs = useAppStore((s) => s.logs);
  const setLogs = useAppStore((s) => s.setLogs);
  const [level, setLevel] = useState<LogLevel>('All');
  const [expandedIdx, setExpandedIdx] = useState<number | null>(null);
  const [clearing, setClearing] = useState(false);
  const bottomRef = useRef<HTMLDivElement>(null);
  const intervalRef = useRef<ReturnType<typeof setInterval> | null>(null);

  // Poll logs every 2 seconds
  useEffect(() => {
    const fetchLogs = async () => {
      try {
        const entries = (await App.GetLogs(level === 'All' ? '' : level, 200)) as LogEntry[];
        if (entries) setLogs(entries);
      } catch (err) {
        console.error('获取日志失败:', err);
      }
    };

    fetchLogs();
    intervalRef.current = setInterval(fetchLogs, 2000);
    return () => {
      if (intervalRef.current) clearInterval(intervalRef.current);
    };
  }, [level, setLogs]);

  // Auto-scroll to bottom
  useEffect(() => {
    bottomRef.current?.scrollIntoView({ behavior: 'smooth' });
  }, [logs]);

  const handleClear = async () => {
    setClearing(true);
    try {
      await App.ClearLogs();
      setLogs([]);
    } catch (err) {
      console.error('清空日志失败:', err);
    }
    setClearing(false);
  };

  const filtered = logs;

  return (
    <div className="space-y-4 flex flex-col h-full" style={{ maxHeight: 'calc(100vh - 110px)' }}>
      <div className="flex items-center justify-between flex-shrink-0">
        <h2 className="text-xl font-bold text-white">系统日志</h2>
        <button
          onClick={handleClear}
          disabled={clearing}
          className="px-4 py-1.5 rounded-lg text-xs font-medium transition-colors border border-white/10 text-gray-400 hover:text-white hover:border-white/20"
        >
          {clearing ? '清空中...' : '清空'}
        </button>
      </div>

      {/* Level filter tabs */}
      <div className="flex gap-2 flex-shrink-0">
        {levels.map((l) => (
          <button
            key={l}
            onClick={() => setLevel(l)}
            className="px-3 py-1.5 rounded-lg text-xs font-medium transition-colors border"
            style={{
              backgroundColor: level === l ? 'rgba(99, 102, 241, 0.15)' : 'transparent',
              borderColor: level === l ? '#6366f1' : 'rgba(255,255,255,0.1)',
              color: level === l ? '#c7d2fe' : '#9ca3af',
            }}
          >
            {l === 'All' ? '全部' : l}
          </button>
        ))}
      </div>

      {/* Log list */}
      <div
        className="flex-1 rounded-xl border border-white/5 overflow-y-auto"
        style={{ backgroundColor: '#111827' }}
      >
        {filtered.length === 0 ? (
          <div className="flex items-center justify-center h-32 text-sm text-gray-500">
            暂无日志
          </div>
        ) : (
          <div className="font-mono text-xs">
            {filtered.map((entry, idx) => (
              <LogRow
                key={idx}
                entry={entry}
                expanded={expandedIdx === idx}
                onToggle={() =>
                  setExpandedIdx((prev) => (prev === idx ? null : idx))
                }
              />
            ))}
          </div>
        )}
        <div ref={bottomRef} />
      </div>
    </div>
  );
}

function LogRow({
  entry,
  expanded,
  onToggle,
}: {
  entry: LogEntry;
  expanded: boolean;
  onToggle: () => void;
}) {
  const levelColor =
    entry.level === 'ERROR'
      ? '#ef4444'
      : entry.level === 'WARN'
      ? '#f59e0b'
      : '#6366f1';

  const levelBg =
    entry.level === 'ERROR'
      ? 'rgba(239, 68, 68, 0.1)'
      : entry.level === 'WARN'
      ? 'rgba(245, 158, 11, 0.1)'
      : 'rgba(99, 102, 241, 0.1)';

  const levelLabel =
    entry.level === 'ERROR'
      ? '错误'
      : entry.level === 'WARN'
      ? '警告'
      : '信息';

  return (
    <div>
      <div
        onClick={entry.data ? onToggle : undefined}
        className={`flex items-start gap-3 px-4 py-2 border-b border-white/5 hover:bg-white/5 transition-colors ${
          entry.data ? 'cursor-pointer' : ''
        }`}
      >
        <span className="text-gray-600 flex-shrink-0 w-20">
          {entry.timestamp || '--:--:--'}
        </span>
        <span
          className="flex-shrink-0 w-14 text-center rounded px-1 py-0.5 text-[10px] font-bold uppercase"
          style={{ backgroundColor: levelBg, color: levelColor }}
        >
          {levelLabel}
        </span>
        <span className="text-gray-300 flex-1 break-all leading-relaxed">
          {entry.message}
        </span>
      </div>
      {expanded && entry.data && (
        <div
          className="px-4 py-3 border-b border-white/5"
          style={{ backgroundColor: 'rgba(0,0,0,0.3)' }}
        >
          <pre className="text-xs text-gray-400 whitespace-pre-wrap break-all">
            {entry.data}
          </pre>
        </div>
      )}
    </div>
  );
}

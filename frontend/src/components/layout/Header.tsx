import { useAppStore } from '../../store';

function stateColor(state: string): string {
  switch (state) {
    case 'running': return '#22c55e';
    case 'paused': return '#f59e0b';
    case 'error': return '#ef4444';
    default: return '#6b7280';
  }
}

function stateLabel(state: string): string {
  switch (state) {
    case 'running': return '运行中';
    case 'paused': return '已暂停';
    case 'error': return '异常';
    default: return '已停止';
  }
}

export default function Header() {
  const agentRunning = useAppStore((s) => s.agentRunning);
  const agentStatus = useAppStore((s) => s.agentStatus);
  const walletConnected = useAppStore((s) => s.walletConnected);
  const walletAddress = useAppStore((s) => s.walletAddress);
  const walletNetwork = useAppStore((s) => s.walletNetwork);

  const shortAddress = walletAddress
    ? `${walletAddress.slice(0, 6)}...${walletAddress.slice(-4)}`
    : '';

  const currentState = agentStatus?.state || (agentRunning ? 'running' : 'stopped');
  const color = stateColor(currentState);

  return (
    <header
      className="h-14 flex items-center justify-between px-6 border-b border-white/5 flex-shrink-0"
      style={{ backgroundColor: '#0a0c14' }}
    >
      {/* Left: breadcrumb / title area */}
      <div className="flex items-center gap-3">
        <h2 className="text-base font-semibold text-white">Hyperliquid 交易代理</h2>
      </div>

      {/* Right: status indicators */}
      <div className="flex items-center gap-5">
        {/* Agent state */}
        <div className="flex items-center gap-2">
          <span
            className="w-2.5 h-2.5 rounded-full inline-block"
            style={{
              backgroundColor: color,
              boxShadow: `0 0 8px ${color}80`,
            }}
          />
          <span
            className="text-xs font-semibold px-2 py-0.5 rounded-full"
            style={{
              color: color,
              backgroundColor: `${color}15`,
            }}
          >
            {stateLabel(currentState)}
          </span>
        </div>

        {/* Manual mode indicator */}
        {agentStatus?.manual_mode && (
          <span
            className="text-xs font-medium px-2 py-0.5 rounded"
            style={{
              color: '#fbbf24',
              backgroundColor: 'rgba(245, 158, 11, 0.1)',
            }}
          >
            手动模式
          </span>
        )}

        {/* Network */}
        <span className="text-xs px-2 py-0.5 rounded-full font-medium border border-white/10 text-gray-400">
          {walletNetwork.toUpperCase()}
        </span>

        {/* Wallet */}
        <div className="flex items-center gap-2">
          <span
            className="w-2 h-2 rounded-full inline-block"
            style={{
              backgroundColor: walletConnected ? '#22c55e' : '#6b7280',
            }}
          />
          <span className="text-xs text-gray-400">
            {walletConnected ? shortAddress : '钱包未连接'}
          </span>
        </div>
      </div>
    </header>
  );
}

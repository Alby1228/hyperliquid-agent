import { NavLink } from 'react-router-dom';

const navItems = [
  { to: '/', label: '仪表盘', icon: '📊' },
  { to: '/scanner', label: '扫描器', icon: '🔍' },
  { to: '/agents', label: 'Agent 投票', icon: '🤖' },
  { to: '/weights', label: '权重分析', icon: '📈' },
  { to: '/ledger', label: '决策台账', icon: '📋' },
  { to: '/ai', label: 'AI 配置', icon: '⚡' },
  { to: '/strategy', label: '策略配置', icon: '⚙️' },
  { to: '/risk', label: '风控配置', icon: '🛡️' },
  { to: '/orders', label: '订单管理', icon: '💱' },
  { to: '/logs', label: '系统日志', icon: '📜' },
  { to: '/wallet', label: '钱包', icon: '👛' },
];

export default function Sidebar() {
  return (
    <aside
      className="w-60 flex-shrink-0 flex flex-col border-r border-white/5"
      style={{ backgroundColor: '#111827' }}
    >
      {/* Brand */}
      <div className="h-14 flex items-center px-5 border-b border-white/5">
        <span className="text-lg font-bold tracking-tight text-white">
          <span style={{ color: '#6366f1' }}>HL</span> 交易代理
        </span>
      </div>

      {/* Navigation */}
      <nav className="flex-1 overflow-y-auto py-3 px-2 space-y-0.5">
        {navItems.map((item) => (
          <NavLink
            key={item.to}
            to={item.to}
            end={item.to === '/'}
            className={({ isActive }) =>
              `flex items-center gap-3 px-3 py-2.5 rounded-lg text-sm font-medium transition-colors ${
                isActive
                  ? 'text-white'
                  : 'text-gray-400 hover:text-gray-200 hover:bg-white/5'
              }`
            }
            style={({ isActive }) =>
              isActive
                ? {
                    backgroundColor: 'rgba(99, 102, 241, 0.15)',
                    color: '#c7d2fe',
                  }
                : {}
            }
          >
            <span className="text-lg">{item.icon}</span>
            <span>{item.label}</span>
          </NavLink>
        ))}
      </nav>

      {/* Footer */}
      <div className="px-5 py-3 border-t border-white/5">
        <span className="text-xs text-gray-600">v1.0.0</span>
      </div>
    </aside>
  );
}

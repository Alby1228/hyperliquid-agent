import { useState, useEffect, useCallback } from 'react';
import { App } from '../../../bindings/hyperliquid-agent/internal/app';
import { useAppStore } from '../../store';
import {
  connectMetaMask,
  initWalletConnect,
  connectWalletConnect,
  disconnect as wcDisconnect,
  hasInjectedProvider,
  onStateChange,
} from '../../services/walletconnect';

type ConnectionMode = 'auto' | 'metamask' | 'walletconnect' | 'manual';

export default function Wallet() {
  const walletConnected = useAppStore((s) => s.walletConnected);
  const walletAddress = useAppStore((s) => s.walletAddress);
  const walletNetwork = useAppStore((s) => s.walletNetwork);
  const setWalletConnected = useAppStore((s) => s.setWalletConnected);

  // Manual entry state
  const [manualAddress, setManualAddress] = useState('');
  const [network, setNetwork] = useState('testnet');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [success, setSuccess] = useState('');
  const [mode, setMode] = useState<ConnectionMode>('auto');
  const [showMainnetConfirm, setShowMainnetConfirm] = useState(false);
  const [pendingNetwork, setPendingNetwork] = useState<string | null>(null);

  // MetaMask availability
  const [metaMaskAvailable, setMetaMaskAvailable] = useState(false);
  // WalletConnect init state
  const [wcInitialized, setWcInitialized] = useState(false);
  const [wcError, setWcError] = useState('');

  // Network switch with mainnet confirmation
  const handleNetworkSwitch = useCallback((newNetwork: string) => {
    if (newNetwork === 'mainnet' && network !== 'mainnet') {
      setPendingNetwork(newNetwork);
      setShowMainnetConfirm(true);
    } else {
      setNetwork(newNetwork);
    }
  }, [network]);

  const confirmMainnetSwitch = useCallback(() => {
    if (pendingNetwork) {
      setNetwork(pendingNetwork);
      setPendingNetwork(null);
    }
    setShowMainnetConfirm(false);
  }, [pendingNetwork]);

  const cancelMainnetSwitch = useCallback(() => {
    setPendingNetwork(null);
    setShowMainnetConfirm(false);
  }, []);

  // Check providers on mount
  useEffect(() => {
    setMetaMaskAvailable(hasInjectedProvider());

    // Listen for WalletConnect state changes
    const unsub = onStateChange((s) => {
      if (s.connected && s.connectionMethod === 'walletconnect') {
        setWalletConnected(true, s.address, walletNetwork);
        App.SaveWalletSession(s.address).catch(console.error);
      }
    });

    return unsub;
  }, []);

  // Initialize WalletConnect (non-blocking — fails silently if no projectId)
  useEffect(() => {
    initWalletConnect()
      .then(() => setWcInitialized(true))
      .catch((err: any) => setWcError(err?.message || 'WalletConnect 初始化失败'));
  }, []);

  // ---- MetaMask Extension Connect ----
  const handleMetaMaskConnect = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const address = await connectMetaMask();
      await App.SaveWalletSession(address);
      await App.SaveNetworkConfig({ network });
      setWalletConnected(true, address, network);
      setSuccess('MetaMask 已连接');
    } catch (err: any) {
      setError(err?.message || 'MetaMask 连接失败');
    } finally {
      setLoading(false);
    }
  }, [network, setWalletConnected]);

  // ---- WalletConnect QR Connect ----
  const handleWalletConnectConnect = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      if (!wcInitialized) {
        throw new Error(
          'WalletConnect 未初始化。请在 frontend/.env 中设置 VITE_WALLETCONNECT_PROJECT_ID ' +
            '(从 https://cloud.reown.com 获取)'
        );
      }
      const address = await connectWalletConnect();
      await App.SaveWalletSession(address);
      await App.SaveNetworkConfig({ network });
      setWalletConnected(true, address, network);
      setSuccess('WalletConnect 已连接');
    } catch (err: any) {
      setError(err?.message || 'WalletConnect 连接失败');
    } finally {
      setLoading(false);
    }
  }, [network, setWalletConnected, wcInitialized]);

  // ---- Manual Address Connect ----
  const handleManualConnect = useCallback(async () => {
    const trimmed = manualAddress.trim();
    if (!trimmed) {
      setError('请输入钱包地址');
      return;
    }
    if (!trimmed.startsWith('0x') || trimmed.length < 10) {
      setError('无效的以太坊地址格式');
      return;
    }

    setLoading(true);
    setError('');
    try {
      await App.SaveWalletSession(trimmed);
      await App.SaveNetworkConfig({ network });
      setWalletConnected(true, trimmed, network);
      setSuccess('钱包已连接 (手动输入)');
    } catch (err: any) {
      setError(err?.message || '钱包连接失败');
    } finally {
      setLoading(false);
    }
  }, [manualAddress, network, setWalletConnected]);

  // ---- Disconnect ----
  const handleDisconnect = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      wcDisconnect();
      await App.DisconnectWallet();
      setWalletConnected(false, '', '');
      setManualAddress('');
      setSuccess('');
    } catch (err: any) {
      setError(err?.message || '断开连接失败');
    } finally {
      setLoading(false);
    }
  }, [setWalletConnected]);

  // ---- Render: Connected State ----
  if (walletConnected) {
    return (
      <div className="max-w-lg mx-auto space-y-6">
        <h2 className="text-xl font-bold text-white">钱包</h2>

        <div
          className="rounded-xl p-6 border border-white/5 space-y-4"
          style={{ backgroundColor: '#111827' }}
        >
          <div className="flex items-center gap-3">
            <div
              className="w-3 h-3 rounded-full flex-shrink-0"
              style={{
                backgroundColor: '#22c55e',
                boxShadow: '0 0 8px rgba(34, 197, 94, 0.4)',
              }}
            />
            <span className="text-sm font-medium text-green-400">钱包已连接</span>
          </div>

          <div className="space-y-2">
            <InfoRow label="地址" value={walletAddress} mono />
            <InfoRow
              label="网络"
              value={walletNetwork ? walletNetwork.charAt(0).toUpperCase() + walletNetwork.slice(1) : 'Testnet'}
            />
          </div>

          {success && (
            <div
              className="px-3 py-2 rounded-lg text-sm"
              style={{ backgroundColor: 'rgba(34, 197, 94, 0.1)', color: '#86efac' }}
            >
              {success}
            </div>
          )}

          {error && (
            <div
              className="px-3 py-2 rounded-lg text-sm"
              style={{ backgroundColor: 'rgba(239, 68, 68, 0.1)', color: '#fca5a5' }}
            >
              {error}
            </div>
          )}

          <button
            onClick={handleDisconnect}
            disabled={loading}
            className="px-5 py-2 rounded-lg text-sm font-semibold transition-colors disabled:opacity-50"
            style={{ backgroundColor: 'rgba(239, 68, 68, 0.15)', color: '#fca5a5' }}
          >
            {loading ? '断开中...' : '断开连接'}
          </button>
        </div>

        {/* Signing info */}
        <SigningInfoCard address={walletAddress} />
      </div>
    );
  }

  // ---- Render: Connection Options ----
  return (
    <div className="max-w-lg mx-auto space-y-6">
      <h2 className="text-xl font-bold text-white">钱包</h2>

      <div
        className="rounded-xl p-6 border border-white/5 space-y-5"
        style={{ backgroundColor: '#111827' }}
      >
        <p className="text-sm text-gray-400">
          连接您的 Hyperliquid 钱包以开始交易。请选择以下一种连接方式。
        </p>

        {/* Connection method selector */}
        <div className="flex gap-2">
          {(['auto', 'metamask', 'walletconnect', 'manual'] as const).map((m) => (
            <button
              key={m}
              onClick={() => setMode(m)}
              className="flex-1 px-2 py-1.5 rounded-lg text-xs font-medium border transition-colors"
              style={{
                backgroundColor: mode === m ? 'rgba(99, 102, 241, 0.15)' : '#0a0c14',
                borderColor: mode === m ? '#6366f1' : 'rgba(255,255,255,0.1)',
                color: mode === m ? '#c7d2fe' : '#9ca3af',
              }}
            >
              {m === 'auto' ? '自动' : m === 'metamask' ? 'MetaMask' : m === 'walletconnect' ? 'WC' : '手动'}
            </button>
          ))}
        </div>

        {/* Error / Success messages */}
        {error && (
          <div
            className="px-3 py-2 rounded-lg text-sm"
            style={{ backgroundColor: 'rgba(239, 68, 68, 0.1)', color: '#fca5a5' }}
          >
            {error}
          </div>
        )}

        {/* ---- Mode: Auto ---- */}
        {mode === 'auto' && (
          <AutoConnect
            metaMaskAvailable={metaMaskAvailable}
            wcInitialized={wcInitialized}
            loading={loading}
            onMetaMaskConnect={handleMetaMaskConnect}
            onWCConnect={handleWalletConnectConnect}
          />
        )}

        {/* ---- Mode: MetaMask ---- */}
        {mode === 'metamask' && (
          <MetaMaskPanel
            available={metaMaskAvailable}
            loading={loading}
            onConnect={handleMetaMaskConnect}
          />
        )}

        {/* ---- Mode: WalletConnect ---- */}
        {mode === 'walletconnect' && (
          <WalletConnectPanel
            initialized={wcInitialized}
            initError={wcError}
            loading={loading}
            onConnect={handleWalletConnectConnect}
          />
        )}

        {/* ---- Mode: Manual ---- */}
        {mode === 'manual' && (
          <ManualPanel
            address={manualAddress}
            network={network}
            loading={loading}
            onAddressChange={setManualAddress}
            onNetworkChange={handleNetworkSwitch}
            onConnect={handleManualConnect}
          />
        )}

        {/* Mainnet confirmation dialog */}
        {showMainnetConfirm && (
          <MainnetConfirmDialog
            onConfirm={confirmMainnetSwitch}
            onCancel={cancelMainnetSwitch}
          />
        )}
      </div>
    </div>
  );
}

// ---- Sub-components --------------------------------------------------------

function AutoConnect({
  metaMaskAvailable,
  wcInitialized,
  loading,
  onMetaMaskConnect,
  onWCConnect,
}: {
  metaMaskAvailable: boolean;
  wcInitialized: boolean;
  loading: boolean;
  onMetaMaskConnect: () => void;
  onWCConnect: () => void;
}) {
  return (
    <div className="space-y-4">
      {/* MetaMask extension */}
      {metaMaskAvailable ? (
        <div
          className="rounded-lg p-4 border"
          style={{ borderColor: 'rgba(34,197,94,0.3)', backgroundColor: 'rgba(34,197,94,0.05)' }}
        >
          <div className="flex items-center gap-2 mb-2">
            <span className="text-sm font-semibold text-green-400">已检测到 MetaMask</span>
            <span className="text-xs px-2 py-0.5 rounded-full bg-green-400/20 text-green-400">
              扩展
            </span>
          </div>
          <p className="text-xs text-gray-400 mb-3">
            在您的浏览器中检测到 MetaMask 扩展。一键连接即可。
          </p>
          <button
            onClick={onMetaMaskConnect}
            disabled={loading}
            className="w-full py-2.5 rounded-lg text-sm font-semibold transition-colors disabled:opacity-50"
            style={{ backgroundColor: '#6366f1', color: '#fff' }}
          >
            {loading ? '连接中...' : '连接 MetaMask'}
          </button>
        </div>
      ) : (
        <div
          className="rounded-lg p-4 border"
          style={{ borderColor: 'rgba(251,191,36,0.3)', backgroundColor: 'rgba(251,191,36,0.05)' }}
        >
          <span className="text-sm font-semibold text-yellow-400">未检测到 MetaMask</span>
          <p className="text-xs text-gray-400 mt-1">
            请在 Chrome 浏览器中安装 MetaMask 扩展，或切换到 WalletConnect 方式。
          </p>
        </div>
      )}

      {/* WalletConnect option */}
      {wcInitialized ? (
        <div
          className="rounded-lg p-4 border"
          style={{ borderColor: 'rgba(59,130,246,0.3)', backgroundColor: 'rgba(59,130,246,0.05)' }}
        >
          <div className="flex items-center gap-2 mb-2">
            <span className="text-sm font-semibold text-blue-400">WalletConnect</span>
            <span className="text-xs px-2 py-0.5 rounded-full bg-blue-400/20 text-blue-400">
              扫码
            </span>
          </div>
          <p className="text-xs text-gray-400 mb-3">
            使用 MetaMask 手机版或任何兼容 WalletConnect 的钱包扫描二维码连接。
          </p>
          <button
            onClick={onWCConnect}
            disabled={loading}
            className="w-full py-2.5 rounded-lg text-sm font-semibold transition-colors disabled:opacity-50"
            style={{ backgroundColor: '#3b82f6', color: '#fff' }}
          >
            {loading ? '打开中...' : '扫码连接'}
          </button>
        </div>
      ) : (
        <div
          className="rounded-lg p-4 border"
          style={{ borderColor: 'rgba(156,163,175,0.2)', backgroundColor: '#0a0c14' }}
        >
          <span className="text-sm text-gray-400">WalletConnect 未配置</span>
          <p className="text-xs text-gray-500 mt-1">
            需要从 cloud.reown.com 获取项目 ID。请切换到 MetaMask 或手动输入方式。
          </p>
        </div>
      )}
    </div>
  );
}

function MetaMaskPanel({
  available,
  loading,
  onConnect,
}: {
  available: boolean;
  loading: boolean;
  onConnect: () => void;
}) {
  if (!available) {
    return (
      <div
        className="rounded-lg p-5 text-center space-y-3"
        style={{ backgroundColor: '#0a0c14' }}
      >
        <div className="text-3xl">&#128274;</div>
        <h3 className="text-sm font-semibold text-gray-300">MetaMask 不可用</h3>
        <p className="text-xs text-gray-500 leading-relaxed">
          未检测到 MetaMask 浏览器扩展。要使用此方法：
        </p>
        <ol className="text-xs text-gray-400 text-left space-y-1 list-decimal list-inside">
          <li>在 Chrome 浏览器中安装{' '}
            <a
              href="https://metamask.io/download/"
              target="_blank"
              rel="noopener"
              className="text-indigo-400 underline"
            >
              MetaMask
            </a>
            {' '}扩展
          </li>
          <li>重新启动此应用程序</li>
          <li>返回此页面并点击连接</li>
        </ol>
        <p className="text-xs text-gray-500">
          或者使用{' '}
          <span className="text-indigo-400">手动</span> 方式直接输入地址，
          或使用 <span className="text-blue-400">WC</span> 方式通过 WalletConnect 连接。
        </p>
      </div>
    );
  }

  return (
    <div className="space-y-4">
      <div
        className="rounded-lg p-4 border"
        style={{ borderColor: 'rgba(34,197,94,0.3)', backgroundColor: 'rgba(34,197,94,0.05)' }}
      >
        <div className="flex items-center gap-2 mb-3">
          <span className="text-sm font-semibold text-green-400">MetaMask 就绪</span>
        </div>
        <p className="text-xs text-gray-400 mb-4">
          点击下方按钮打开 MetaMask 连接提示。您的钱包地址将被安全共享，
          用于签署 Hyperliquid 订单。
        </p>
        <button
          onClick={onConnect}
          disabled={loading}
          className="w-full py-3 rounded-lg text-sm font-semibold transition-colors disabled:opacity-50"
          style={{ backgroundColor: '#6366f1', color: '#fff' }}
        >
          {loading ? '连接中...' : '连接 MetaMask'}
        </button>
      </div>

      <div className="text-xs text-gray-500 space-y-1">
        <p><strong>会发生什么：</strong> MetaMask 会要求您确认连接。</p>
        <p><strong>签名：</strong> 当代币下单时，MetaMask 会提示您签署 EIP-712 类型数据。</p>
        <p><strong>私钥：</strong> 永远不会离开 MetaMask。应用程序仅获取您的公开地址和签名。</p>
      </div>
    </div>
  );
}

function WalletConnectPanel({
  initialized,
  initError,
  loading,
  onConnect,
}: {
  initialized: boolean;
  initError: string;
  loading: boolean;
  onConnect: () => void;
}) {
  if (!initialized) {
    return (
      <div
        className="rounded-lg p-5 text-center space-y-3"
        style={{ backgroundColor: '#0a0c14' }}
      >
        <div className="text-3xl">&#128760;</div>
        <h3 className="text-sm font-semibold text-gray-300">需要配置 WalletConnect</h3>
        <p className="text-xs text-gray-500 leading-relaxed">
          WalletConnect v2 需要来自 Reown Cloud 的项目 ID。
        </p>
        <ol className="text-xs text-gray-400 text-left space-y-1 list-decimal list-inside">
          <li>前往{' '}
            <a
              href="https://cloud.reown.com"
              target="_blank"
              rel="noopener"
              className="text-indigo-400 underline"
            >
              cloud.reown.com
            </a>
            {' '}注册账号 (免费)
          </li>
          <li>创建一个新项目</li>
          <li>复制您的项目 ID</li>
          <li>创建 <code className="text-xs bg-gray-800 px-1 rounded">frontend/.env</code> 文件，内容如下：</li>
        </ol>
        <pre
          className="text-xs text-gray-400 p-2 rounded text-left font-mono"
          style={{ backgroundColor: '#1f2937' }}
        >
{`VITE_WALLETCONNECT_PROJECT_ID=你的项目ID`}
        </pre>
        {initError && (
          <div
            className="px-3 py-2 rounded-lg text-xs"
            style={{ backgroundColor: 'rgba(239, 68, 68, 0.1)', color: '#fca5a5' }}
          >
            {initError}
          </div>
        )}
        <p className="text-xs text-gray-500">
          配置好 .env 文件后，请重新启动应用程序。
        </p>
      </div>
    );
  }

  return (
    <div className="space-y-4">
      <div
        className="rounded-lg p-4 border"
        style={{ borderColor: 'rgba(59,130,246,0.3)', backgroundColor: 'rgba(59,130,246,0.05)' }}
      >
        <div className="flex items-center gap-2 mb-3">
          <span className="text-sm font-semibold text-blue-400">WalletConnect 就绪</span>
        </div>
        <p className="text-xs text-gray-400 mb-4">
          点击下方按钮打开连接弹窗。将显示二维码 — 使用 MetaMask 手机版
          或任何兼容 WalletConnect 的钱包应用扫描。
        </p>
        <button
          onClick={onConnect}
          disabled={loading}
          className="w-full py-3 rounded-lg text-sm font-semibold transition-colors disabled:opacity-50"
          style={{ backgroundColor: '#3b82f6', color: '#fff' }}
        >
          {loading ? '打开弹窗中...' : '连接 WalletConnect'}
        </button>
      </div>

      <div className="text-xs text-gray-500 space-y-1">
        <p><strong>操作步骤：</strong></p>
        <ol className="list-decimal list-inside space-y-0.5">
          <li>点击上方按钮</li>
          <li>弹窗中将显示二维码</li>
          <li>在手机上打开 MetaMask，点击扫码器</li>
          <li>在 MetaMask 中批准连接</li>
          <li>此页面将更新显示已连接的地址</li>
        </ol>
      </div>
    </div>
  );
}

function ManualPanel({
  address,
  network,
  loading,
  onAddressChange,
  onNetworkChange,
  onConnect,
}: {
  address: string;
  network: string;
  loading: boolean;
  onAddressChange: (v: string) => void;
  onNetworkChange: (v: string) => void;
  onConnect: () => void;
}) {
  return (
    <div className="space-y-4">
      <p className="text-xs text-gray-400">
        手动输入您的 Hyperliquid 钱包地址。适用于只读监控或希望外部签署交易的情况。
      </p>

      {/* Address input */}
      <div>
        <label className="block text-xs font-medium text-gray-400 mb-1.5">
          钱包地址
        </label>
        <input
          type="text"
          value={address}
          onChange={(e) => onAddressChange(e.target.value)}
          placeholder="0x..."
          className="w-full px-3 py-2 rounded-lg text-sm border border-white/10 text-white placeholder-gray-600 focus:outline-none focus:ring-1 focus:ring-indigo-500"
          style={{ backgroundColor: '#0a0c14' }}
        />
      </div>

      {/* Network selector */}
      <div>
        <label className="block text-xs font-medium text-gray-400 mb-1.5">
          网络
        </label>
        <div className="flex gap-3">
          {(['testnet', 'mainnet'] as const).map((n) => (
            <button
              key={n}
              type="button"
              onClick={() => onNetworkChange(n)}
              className="flex-1 px-4 py-2 rounded-lg text-sm font-medium border transition-colors"
              style={{
                backgroundColor: network === n ? 'rgba(99, 102, 241, 0.15)' : '#0a0c14',
                borderColor: network === n ? '#6366f1' : 'rgba(255,255,255,0.1)',
                color: network === n ? '#c7d2fe' : '#9ca3af',
              }}
            >
              {n === 'testnet' ? '测试网' : '主网'}
            </button>
          ))}
        </div>
      </div>

      <button
        onClick={onConnect}
        disabled={loading}
        className="w-full py-3 rounded-lg text-sm font-semibold transition-colors disabled:opacity-50"
        style={{ backgroundColor: '#6366f1', color: '#fff' }}
      >
        {loading ? '连接中...' : '连接钱包'}
      </button>

      <p className="text-xs text-gray-500">
        <strong>注意：</strong> 手动输入仅连接您的地址用于监控和只读操作。
        要进行交易，您需要通过 MetaMask 或 WalletConnect 连接钱包。
      </p>
    </div>
  );
}

// ---- Shared sub-components -------------------------------------------------

function InfoRow({
  label,
  value,
  mono = false,
}: {
  label: string;
  value: string;
  mono?: boolean;
}) {
  return (
    <div className="flex items-center justify-between">
      <span className="text-xs text-gray-500">{label}</span>
      <span className={`text-sm text-gray-300 ${mono ? 'font-mono text-xs' : ''}`}>
        {value}
      </span>
    </div>
  );
}

function SigningInfoCard({ address }: { address: string }) {
  return (
    <div
      className="rounded-xl p-5 border border-white/5 space-y-3"
      style={{ backgroundColor: '#111827' }}
    >
      <h3 className="text-sm font-semibold text-white">签名信息</h3>
      <div className="space-y-1 text-xs text-gray-400">
        <p>
          <span className="text-gray-500">签名方式:</span>{' '}
          <span className="text-indigo-400">EIP-712 类型数据 (eth_signTypedData_v4)</span>
        </p>
        <p>
          <span className="text-gray-500">域名:</span>{' '}
          <span className="font-mono text-gray-300">Exchange v1 (Hyperliquid L1)</span>
        </p>
        <p className="pt-2 text-gray-500">
          当交易代理下单时，您的钱包将被提示签署该操作。签名证明您授权了
          该交易，而无需暴露您的私钥。
        </p>
        <p className="text-gray-500">
          代理地址:{' '}
          <span className="font-mono text-gray-300">
            {address.slice(0, 6)}...{address.slice(-4)}
          </span>
        </p>
      </div>
    </div>
  );
}

function MainnetConfirmDialog({
  onConfirm,
  onCancel,
}: {
  onConfirm: () => void;
  onCancel: () => void;
}) {
  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center"
      style={{ backgroundColor: 'rgba(0, 0, 0, 0.6)' }}
    >
      <div
        className="rounded-xl p-6 border max-w-sm w-full mx-4 space-y-4"
        style={{
          backgroundColor: '#111827',
          borderColor: 'rgba(239, 68, 68, 0.3)',
        }}
      >
        <div className="flex items-center gap-3">
          <span className="text-2xl">&#9888;</span>
          <h3 className="text-lg font-bold text-red-400">切换到主网</h3>
        </div>

        <p className="text-sm text-gray-300 leading-relaxed">
          您即将切换到 <strong className="text-red-400">Hyperliquid 主网</strong>。
          这将使用 <strong>真实资金</strong>。所有后续交易和订单将在真实交易所执行。
        </p>

        <div
          className="rounded-lg p-3 text-xs space-y-1"
          style={{ backgroundColor: 'rgba(239, 68, 68, 0.1)', color: '#fca5a5' }}
        >
          <p className="font-semibold">继续前请确认：</p>
          <ul className="list-disc list-inside space-y-0.5">
            <li>风控配置适合真实交易</li>
            <li>仓位大小和杠杆在您的风险承受范围内</li>
            <li>如需逐笔审核，请启用手动模式</li>
          </ul>
        </div>

        <div className="flex gap-3 pt-2">
          <button
            onClick={onCancel}
            className="flex-1 px-4 py-2 rounded-lg text-sm font-semibold border border-white/10 text-gray-400 hover:text-white transition-colors"
          >
            取消
          </button>
          <button
            onClick={onConfirm}
            className="flex-1 px-4 py-2 rounded-lg text-sm font-semibold transition-colors"
            style={{ backgroundColor: '#ef4444', color: '#fff' }}
          >
            切换到主网
          </button>
        </div>
      </div>
    </div>
  );
}

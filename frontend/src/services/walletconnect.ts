/**
 * WalletConnect service for Hyperliquid Agent.
 *
 * Supports three connection methods:
 *  1. MetaMask browser extension (via window.ethereum / EIP-1193)
 *  2. WalletConnect v2 QR (via @reown/appkit — requires projectId from cloud.reown.com)
 *  3. Manual address entry (always available)
 *
 * For signing Hyperliquid EIP-712 typed data, use signTypedData().
 */

// ---- EIP-1193 Provider types -----------------------------------------------

interface EIP1193Provider {
  request(args: { method: string; params?: any[] }): Promise<any>;
  on(event: string, handler: (...args: any[]) => void): void;
  removeListener(event: string, handler: (...args: any[]) => void): void;
  isMetaMask?: boolean;
  selectedAddress?: string;
  chainId?: string;
}

interface WalletState {
  connected: boolean;
  address: string;
  chainId: string;
  provider: EIP1193Provider | null;
  connectionMethod: 'metamask' | 'walletconnect' | 'manual' | 'none';
}

// ---- Module state ----------------------------------------------------------

let state: WalletState = {
  connected: false,
  address: '',
  chainId: '',
  provider: null,
  connectionMethod: 'none',
};

type StateListener = (s: WalletState) => void;
const listeners: StateListener[] = [];

function notifyListeners() {
  for (const fn of listeners) fn({ ...state });
}

// ---- Public API ------------------------------------------------------------

/** Subscribe to wallet state changes. Returns unsubscribe function. */
export function onStateChange(fn: StateListener): () => void {
  listeners.push(fn);
  return () => {
    const idx = listeners.indexOf(fn);
    if (idx !== -1) listeners.splice(idx, 1);
  };
}

/** Get current wallet state snapshot. */
export function getState(): WalletState {
  return { ...state };
}

/** Check if MetaMask (or any EIP-1193 provider) is injected into the WebView2. */
export function hasInjectedProvider(): boolean {
  const w = window as any;
  return !!(w.ethereum && w.ethereum.isMetaMask);
}

/** Detect any EIP-1193 provider (not necessarily MetaMask). */
export function hasAnyProvider(): boolean {
  return !!(window as any).ethereum;
}

/**
 * Connect using the injected MetaMask provider (EIP-1193).
 *
 * Requires MetaMask extension installed in Chrome/WebView2.
 * Returns the first account address on success.
 */
export async function connectMetaMask(): Promise<string> {
  const w = window as any;
  if (!w.ethereum) {
    throw new Error(
      'MetaMask not detected. Install MetaMask extension in Chrome or use manual address entry.'
    );
  }

  const provider: EIP1193Provider = w.ethereum;

  // Request accounts — this triggers the MetaMask connection prompt.
  const accounts: string[] = await provider.request({
    method: 'eth_requestAccounts',
  });

  if (!accounts || accounts.length === 0) {
    throw new Error('No accounts returned from MetaMask');
  }

  const address = accounts[0];

  // Get current chain ID
  let chainId = '';
  try {
    chainId = await provider.request({ method: 'eth_chainId' });
  } catch {
    // chainId is optional — MetaMask may reject if not connected to a chain
  }

  state = {
    connected: true,
    address,
    chainId,
    provider,
    connectionMethod: 'metamask',
  };

  // Listen for account/chain changes
  provider.on('accountsChanged', (accts: string[]) => {
    if (!accts || accts.length === 0) {
      disconnect();
    } else {
      state.address = accts[0];
      notifyListeners();
    }
  });

  provider.on('chainChanged', (cid: string) => {
    state.chainId = cid;
    notifyListeners();
  });

  provider.on('disconnect', () => {
    disconnect();
  });

  notifyListeners();
  return address;
}

/**
 * Sign EIP-712 typed data using the connected wallet.
 *
 * @param typedDataJSON - JSON string of the EIP-712 typed data payload (built by Go backend).
 * @returns The signature hex string (0x-prefixed, 65 bytes: R+S+V).
 */
export async function signTypedData(typedDataJSON: string): Promise<string> {
  if (!state.connected || !state.provider) {
    throw new Error('Wallet not connected');
  }

  let typedData: any;
  try {
    typedData = JSON.parse(typedDataJSON);
  } catch {
    throw new Error('Invalid typed data JSON');
  }

  const address = state.address;

  const signature: string = await state.provider.request({
    method: 'eth_signTypedData_v4',
    params: [address, typedData],
  });

  return signature;
}

/**
 * Placeholder for WalletConnect QR-based connection.
 *
 * To enable WalletConnect:
 *  1. Register at https://cloud.reown.com to get a projectId
 *  2. Set VITE_WALLETCONNECT_PROJECT_ID in .env or pass to initWalletConnect()
 *  3. Call initWalletConnect() before connectWalletConnect()
 *
 * This uses @reown/appkit with wagmi adapter.
 */
let appKitInstance: any = null;
let appKitInit = false;

export async function initWalletConnect(projectId?: string): Promise<void> {
  if (appKitInit) return;

  const pid = projectId || import.meta.env.VITE_WALLETCONNECT_PROJECT_ID || '';

  if (!pid) {
    console.warn(
      'WalletConnect project ID not set. Set VITE_WALLETCONNECT_PROJECT_ID in .env ' +
        'or pass it to initWalletConnect(). Get one at https://cloud.reown.com'
    );
    return;
  }

  // Dynamic import to avoid bundling issues if @reown/appkit is not fully configured
  try {
    // Try importing @reown/appkit first (core package)
    let createAppKit: any;
    try {
      const appkitMod = await import('@reown/appkit');
      createAppKit = appkitMod.createAppKit;
    } catch {
      throw new Error('@reown/appkit is not installed. Run: npm install @reown/appkit');
    }

    // Try importing the wagmi adapter (optional peer dependency)
    // This module may not be installed — failure is handled at runtime
    let WagmiAdapter: any;
    try {
      // @ts-ignore - optional peer dependency
      const wagmiMod = await import('@reown/appkit-adapter-wagmi');
      WagmiAdapter = wagmiMod.WagmiAdapter;
    } catch {
      throw new Error(
        '@reown/appkit-adapter-wagmi is not installed. ' +
          'Run: npm install @reown/appkit-adapter-wagmi'
      );
    }

    // Hyperliquid chain config (Arbitrum Sepolia testnet chain ID for signing)
    const hyperliquidTestnet = {
      id: 421614,
      name: 'Hyperliquid Testnet',
      nativeCurrency: { name: 'USDC', symbol: 'USDC', decimals: 6 },
      rpcUrls: { default: { http: ['https://rpc.ankr.com/arbitrum_sepolia'] } },
    };

    const wagmiAdapter = new WagmiAdapter({
      projectId: pid,
      networks: [hyperliquidTestnet as any],
    });

    appKitInstance = createAppKit({
      adapters: [wagmiAdapter],
      projectId: pid,
      networks: [hyperliquidTestnet as any],
      defaultNetwork: hyperliquidTestnet,
    });

    appKitInit = true;
    console.log('WalletConnect initialized');
  } catch (err) {
    console.error('Failed to initialize WalletConnect:', err);
    throw new Error(
      'WalletConnect initialization failed. Ensure @reown/appkit-adapter-wagmi is installed ' +
        'and compatible. See https://docs.reown.com for setup instructions.'
    );
  }
}

export async function connectWalletConnect(): Promise<string> {
  if (!appKitInit || !appKitInstance) {
    throw new Error(
      'WalletConnect not initialized. Call initWalletConnect() first with a valid projectId.'
    );
  }

  try {
    // AppKit uses wagmi under the hood; open the connection modal
    // The modal shows QR code / wallet selection
    const wagmiCore = await import('@wagmi/core');
    const getAccount = wagmiCore.getAccount as any;

    // Trigger connection via AppKit's open function
    await appKitInstance.open();

    // Poll for connection (wagmi v3 getAccount may need config; AppKit provides it internally)
    const account = getAccount();
    if (!account.address) {
      throw new Error('Connection cancelled or failed');
    }

    state = {
      connected: true,
      address: account.address,
      chainId: account.chainId?.toString() || '',
      provider: null, // WalletConnect doesn't expose EIP-1193 directly
      connectionMethod: 'walletconnect',
    };

    notifyListeners();
    return account.address;
  } catch (err: any) {
    throw new Error(err?.message || 'WalletConnect connection failed');
  }
}

/** Disconnect the current wallet session. */
export function disconnect(): void {
  if (state.provider) {
    try {
      state.provider.removeListener('accountsChanged', () => {});
      state.provider.removeListener('chainChanged', () => {});
      state.provider.removeListener('disconnect', () => {});
    } catch {
      // ignore cleanup errors
    }
  }

  state = {
    connected: false,
    address: '',
    chainId: '',
    provider: null,
    connectionMethod: 'none',
  };

  notifyListeners();
}

/**
 * Convenience: connect using the best available method.
 * Tries MetaMask extension first, otherwise returns null (caller should use manual entry).
 */
export async function autoConnect(): Promise<string | null> {
  if (hasInjectedProvider()) {
    return connectMetaMask();
  }
  if (appKitInit) {
    return connectWalletConnect();
  }
  return null;
}

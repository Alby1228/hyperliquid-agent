/**
 * Type declarations for optional WalletConnect packages.
 * These modules may not be installed — the runtime code handles their absence gracefully.
 */

declare module '@reown/appkit' {
  export function createAppKit(config: any): any;
}

declare module '@reown/appkit-adapter-wagmi' {
  export class WagmiAdapter {
    constructor(config: any);
  }
}

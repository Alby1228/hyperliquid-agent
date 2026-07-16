import { useEffect, useRef, useCallback } from 'react';
import { App } from '../../bindings/hyperliquid-agent/internal/app';
import { useAppStore } from '../store';
import type { Position, Order, Trade } from '../types';

/**
 * Polls App.GetOpenPositions() and App.GetOrderHistory() every 3 seconds.
 * Provides callbacks for cancel order, close position, and pagination.
 */
export function useOrders() {
  const setOpenPositions = useAppStore((s) => s.setOpenPositions);
  const setActiveOrders = useAppStore((s) => s.setActiveOrders);
  const setTradeHistory = useAppStore((s) => s.setTradeHistory);
  const intervalRef = useRef<ReturnType<typeof setInterval> | null>(null);

  const fetchOrders = useCallback(async () => {
    try {
      const [positions, orders, trades] = await Promise.all([
        App.GetOpenPositions() as Promise<Position[]>,
        App.GetOrderHistory(0, 50) as Promise<Order[]>,
        App.GetTradeHistory(0, 50) as Promise<Trade[]>,
      ]);
      setOpenPositions(positions || []);
      // Filter active (open) orders from history
      setActiveOrders((orders || []).filter((o) => o.status === 'open'));
      setTradeHistory(trades || []);
    } catch (err) {
      console.error('useOrders: failed to fetch', err);
    }
  }, [setOpenPositions, setActiveOrders, setTradeHistory]);

  useEffect(() => {
    fetchOrders();
    intervalRef.current = setInterval(fetchOrders, 3000);
    return () => {
      if (intervalRef.current) clearInterval(intervalRef.current);
    };
  }, [fetchOrders]);

  const cancelOrder = useCallback(async (coin: string, orderID: number) => {
    try {
      await App.CancelOrder(coin, orderID);
      fetchOrders();
    } catch (err) {
      console.error('cancelOrder failed:', err);
    }
  }, [fetchOrders]);

  const closePosition = useCallback(async (coin: string) => {
    try {
      await App.ClosePosition(coin);
      fetchOrders();
    } catch (err) {
      console.error('closePosition failed:', err);
    }
  }, [fetchOrders]);

  const loadMoreTrades = useCallback(async (page: number, limit: number) => {
    try {
      const trades = (await App.GetTradeHistory(page, limit)) as Trade[];
      return trades || [];
    } catch (err) {
      console.error('loadMoreTrades failed:', err);
      return [];
    }
  }, []);

  const loadMoreOrders = useCallback(async (page: number, limit: number) => {
    try {
      const orders = (await App.GetOrderHistory(page, limit)) as Order[];
      return orders || [];
    } catch (err) {
      console.error('loadMoreOrders failed:', err);
      return [];
    }
  }, []);

  return { cancelOrder, closePosition, loadMoreTrades, loadMoreOrders, refresh: fetchOrders };
}

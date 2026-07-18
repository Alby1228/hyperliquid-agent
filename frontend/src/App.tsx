import { BrowserRouter, Routes, Route } from 'react-router-dom';
import Layout from './components/layout/Layout';
import Dashboard from './components/dashboard/Dashboard';
import ScannerPage from './components/scanner/Scanner';
import AIConfigPage from './components/config/AIConfig';
import StrategyConfigPage from './components/config/StrategyConfig';
import RiskConfigPage from './components/config/RiskConfig';
import OrdersPage from './components/orders/Orders';
import LogsPage from './components/logs/Logs';
import Wallet from './components/wallet/Wallet';
import AgentsPage from './components/agents/Agents';
import WeightsPage from './components/weights/Weights';
import LedgerPage from './components/ledger/Ledger';

export default function App() {
  return (
    <BrowserRouter>
      <Routes>
        <Route element={<Layout />}>
          <Route path="/" element={<Dashboard />} />
          <Route path="/scanner" element={<ScannerPage />} />
          <Route path="/agents" element={<AgentsPage />} />
          <Route path="/weights" element={<WeightsPage />} />
          <Route path="/ledger" element={<LedgerPage />} />
          <Route path="/ai" element={<AIConfigPage />} />
          <Route path="/strategy" element={<StrategyConfigPage />} />
          <Route path="/risk" element={<RiskConfigPage />} />
          <Route path="/orders" element={<OrdersPage />} />
          <Route path="/logs" element={<LogsPage />} />
          <Route path="/wallet" element={<Wallet />} />
        </Route>
      </Routes>
    </BrowserRouter>
  );
}

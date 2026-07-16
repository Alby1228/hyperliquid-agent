import { Outlet } from 'react-router-dom';
import Sidebar from './Sidebar';
import Header from './Header';
import { useAgentStatus } from '../../hooks/useAgentStatus';

export default function Layout() {
  // Poll agent status globally so all pages see live data.
  useAgentStatus();

  return (
    <div
      className="flex h-screen w-screen overflow-hidden"
      style={{ backgroundColor: '#0a0c14', color: '#e5e7eb' }}
    >
      <Sidebar />
      <div className="flex-1 flex flex-col min-w-0">
        <Header />
        <main className="flex-1 overflow-y-auto p-6">
          <Outlet />
        </main>
      </div>
    </div>
  );
}

import { Dashboard } from './components/Dashboard';
import { StatusIndicator } from './components/StatusIndicator';
import { useWebSocket } from './hooks/useWebSocket';

/** Backend WS endpoint; override with VITE_WS_URL when deploying (see .env.example). */
const WS_URL: string = import.meta.env.VITE_WS_URL ?? 'ws://localhost:8080/ws';

/**
 * App root. Owns the single WebSocket connection (one per tab, not per
 * component) and passes its updates down; shows a banner while disconnected.
 */
export default function App() {
  const { lastUpdate, connected } = useWebSocket(WS_URL);

  return (
    <div className="min-h-screen bg-slate-900">
      <header className="border-b border-slate-800">
        <div className="mx-auto flex max-w-5xl items-center justify-between px-4 py-4">
          <h1 className="text-xl font-bold text-slate-100">🏠 Smart Home</h1>
          <StatusIndicator connected={connected} />
        </div>
      </header>

      {!connected && (
        <div className="border-b border-amber-500/30 bg-amber-500/10 px-4 py-2 text-center text-sm text-amber-300">
          Real-time connection lost — reconnecting…
        </div>
      )}

      <main className="mx-auto max-w-5xl px-4 py-8">
        <Dashboard lastUpdate={lastUpdate} />
      </main>
    </div>
  );
}

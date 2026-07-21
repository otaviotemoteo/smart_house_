import { Dashboard } from './components/Dashboard';
import { StatusIndicator } from './components/StatusIndicator';
import { useWebSocket } from './hooks/useWebSocket';

/** Backend WS endpoint; override with VITE_WS_URL when deploying (see .env.example). */
const WS_URL: string = import.meta.env.VITE_WS_URL ?? 'ws://localhost:8080/ws';

/** House mark for the header — inline SVG (lucide "home"), never an emoji icon. */
function HouseIcon() {
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      className="h-6 w-6 text-emerald-400"
    >
      <path d="m3 9 9-7 9 7v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z" />
      <polyline points="9 22 9 12 15 12 15 22" />
    </svg>
  );
}

/**
 * App root. Owns the single WebSocket connection (one per tab, not per
 * component) and passes its updates down; shows a banner while disconnected.
 */
export default function App() {
  const { lastUpdate, connected } = useWebSocket(WS_URL);

  return (
    <div className="min-h-screen bg-slate-900">
      <header className="border-b border-slate-800">
        <div className="mx-auto flex max-w-5xl items-center justify-between gap-4 px-4 py-4">
          <h1 className="flex items-center gap-2.5 text-xl font-bold text-slate-100">
            <HouseIcon />
            Smart Home
          </h1>
          <StatusIndicator connected={connected} />
        </div>
      </header>

      {/* role=status + aria-live: screen readers announce connectivity changes */}
      {!connected && (
        <div
          role="status"
          aria-live="polite"
          className="border-b border-amber-500/30 bg-amber-500/10 px-4 py-2 text-center text-sm text-amber-300"
        >
          Real-time connection lost — reconnecting…
        </div>
      )}

      <main className="mx-auto max-w-5xl px-4 py-6 sm:py-8">
        <Dashboard lastUpdate={lastUpdate} wsConnected={connected} />
      </main>
    </div>
  );
}

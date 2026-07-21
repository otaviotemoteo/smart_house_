import { useEffect, useState } from 'react';
import { toggleDevice } from '../services/api';
import type { DeviceState } from '../types/device';

/** Re-render cadence for the relative "updated … ago" label. */
const TIME_REFRESH_MS = 30_000;

/** "just now" → "45s ago" → "12 min ago" → "3h ago" → date. */
function relativeTime(iso: string): string {
  const seconds = Math.max(0, Math.round((Date.now() - new Date(iso).getTime()) / 1000));
  if (seconds < 10) return 'just now';
  if (seconds < 60) return `${seconds}s ago`;
  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) return `${minutes} min ago`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours}h ago`;
  return new Date(iso).toLocaleDateString();
}

interface DeviceCardProps {
  device: DeviceState;
  /** Called with a user-facing message when the toggle request fails. */
  onError: (message: string) => void;
}

/**
 * One device: name, state, a switch, and when it last changed.
 *
 * The switch is optimistic: it flips visually the instant it is clicked, then
 * rolls back (plus error toast) if the API rejects the command. On success the
 * card says "waiting for device" until the hardware's own confirmation arrives
 * through the WebSocket — the 202 flow means the server state hasn't changed
 * yet, and the UI is honest about that instead of pretending it has.
 */
export function DeviceCard({ device, onError }: DeviceCardProps) {
  // Visual override while a command is in flight; null = show the server state.
  const [optimistic, setOptimistic] = useState<'on' | 'off' | null>(null);
  const [busy, setBusy] = useState(false);

  // Fresh server truth (WS push or refetch) always clears the override.
  useEffect(() => {
    setOptimistic(null);
  }, [device.state, device.updated_at]);

  // Keep the relative timestamp honest without any user interaction.
  const [, setTimeTick] = useState(0);
  useEffect(() => {
    const id = window.setInterval(() => setTimeTick((t) => t + 1), TIME_REFRESH_MS);
    return () => window.clearInterval(id);
  }, []);

  const shownState = optimistic ?? device.state;
  const isOn = shownState === 'on';
  const awaitingDevice = optimistic !== null && !busy;

  const handleToggle = async () => {
    setOptimistic(device.state === 'on' ? 'off' : 'on'); // flip immediately
    setBusy(true);
    try {
      await toggleDevice(device.id);
      // 202 Accepted: command published. The confirmed state will arrive via
      // WebSocket and replace the optimistic one (effect above).
    } catch (err) {
      setOptimistic(null); // rollback to the real state
      onError(err instanceof Error ? err.message : 'toggle failed');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="motion-safe:animate-card-in rounded-xl border border-slate-700 bg-slate-800 p-5 shadow">
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <h3 className="truncate text-lg font-semibold capitalize text-slate-100">
            {device.device}
          </h3>
          <p className="text-sm capitalize text-slate-400">{device.room}</p>
        </div>

        {/* Toggle: the visual pill sits inside a ≥44px hit area (p-2 padding),
            with a visible keyboard focus ring — touch & a11y guidelines. */}
        <button
          type="button"
          onClick={() => void handleToggle()}
          disabled={busy}
          aria-pressed={isOn}
          aria-label={`Turn ${device.device} ${isOn ? 'off' : 'on'}`}
          className="-m-2 shrink-0 cursor-pointer rounded-full p-2 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-emerald-400 focus-visible:ring-offset-2 focus-visible:ring-offset-slate-800 disabled:cursor-wait"
        >
          <span
            aria-hidden="true"
            className={`relative block h-7 w-12 rounded-full transition-colors duration-200 ${
              isOn ? 'bg-emerald-500' : 'bg-slate-600'
            } ${busy ? 'opacity-60' : ''}`}
          >
            <span
              className={`absolute top-1 h-5 w-5 rounded-full bg-white transition-all duration-200 ${
                isOn ? 'left-6' : 'left-1'
              }`}
            />
          </span>
        </button>
      </div>

      <p className="mt-4 flex items-center gap-1.5 text-xs text-slate-400">
        <span className={`font-medium ${isOn ? 'text-emerald-400' : 'text-slate-300'}`}>
          {isOn ? 'On' : 'Off'}
        </span>
        <span aria-hidden="true">·</span>
        {awaitingDevice ? (
          <span className="flex items-center gap-1.5 text-amber-300">
            <span
              aria-hidden="true"
              className="h-1.5 w-1.5 rounded-full bg-amber-300 motion-safe:animate-pulse"
            />
            waiting for device…
          </span>
        ) : (
          // title carries the exact timestamp; the label stays human
          <span title={new Date(device.updated_at).toLocaleString()}>
            updated {relativeTime(device.updated_at)}
          </span>
        )}
      </p>
    </div>
  );
}

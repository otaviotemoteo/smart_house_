import { useEffect, useState } from 'react';
import { toggleDevice } from '../services/api';
import type { DeviceState } from '../types/device';

interface DeviceCardProps {
  device: DeviceState;
  /** Called with a user-facing message when the toggle request fails. */
  onError: (message: string) => void;
}

/**
 * One device: name, room, a switch, and the last-updated time.
 *
 * The switch is optimistic: it flips visually the instant it is clicked, then
 * rolls back (plus error toast) if the API rejects the command. On success the
 * optimistic state is kept until the device's own confirmation arrives through
 * the WebSocket — the 202 flow means the server state hasn't changed yet.
 */
export function DeviceCard({ device, onError }: DeviceCardProps) {
  // Visual override while a command is in flight; null = show the server state.
  const [optimistic, setOptimistic] = useState<'on' | 'off' | null>(null);
  const [busy, setBusy] = useState(false);

  // Fresh server truth (WS push or refetch) always clears the override.
  useEffect(() => {
    setOptimistic(null);
  }, [device.state, device.updated_at]);

  const shownState = optimistic ?? device.state;
  const isOn = shownState === 'on';

  const handleToggle = async () => {
    setOptimistic(device.state === 'on' ? 'off' : 'on'); // flip immediately
    setBusy(true);
    try {
      await toggleDevice(device.id);
      // 202 Accepted: command published. Nothing else to do — the confirmed
      // state will arrive via WebSocket and replace the optimistic one.
    } catch (err) {
      setOptimistic(null); // rollback to the real state
      onError(err instanceof Error ? err.message : 'toggle failed');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="rounded-xl border border-slate-700 bg-slate-800 p-5 shadow">
      <div className="flex items-start justify-between gap-4">
        <div className="min-w-0">
          <h2 className="truncate text-lg font-semibold capitalize text-slate-100">
            {device.device}
          </h2>
          <p className="text-sm capitalize text-slate-400">{device.room}</p>
        </div>

        {/* Toggle pill: colored track + sliding knob, disabled while in flight */}
        <button
          type="button"
          onClick={() => void handleToggle()}
          disabled={busy}
          aria-pressed={isOn}
          aria-label={`Turn ${device.device} ${isOn ? 'off' : 'on'}`}
          className={`relative h-7 w-12 shrink-0 rounded-full transition-colors disabled:opacity-50 ${
            isOn ? 'bg-emerald-500' : 'bg-slate-600'
          }`}
        >
          <span
            className={`absolute top-1 h-5 w-5 rounded-full bg-white transition-all ${
              isOn ? 'left-6' : 'left-1'
            }`}
          />
        </button>
      </div>

      <p className="mt-4 text-xs text-slate-500">
        <span className={isOn ? 'font-medium text-emerald-400' : 'font-medium text-slate-400'}>
          {isOn ? 'On' : 'Off'}
        </span>
        {' · updated '}
        {new Date(device.updated_at).toLocaleTimeString()}
      </p>
    </div>
  );
}

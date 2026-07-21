import { useCallback, useEffect, useRef, useState } from 'react';
import { getDevices } from '../services/api';
import type { DeviceState } from '../types/device';
import { DeviceCard } from './DeviceCard';
import { Toast } from './Toast';

const TOAST_DISMISS_MS = 4000;

interface DashboardProps {
  /** Latest update from the app-wide WebSocket (owned by App, single socket). */
  lastUpdate: DeviceState | null;
}

/**
 * Fetches the device list on mount (REST gives the full snapshot) and then
 * keeps it fresh by merging WebSocket pushes (deltas) into local state —
 * snapshot + stream, the classic pattern for real-time dashboards.
 */
export function Dashboard({ lastUpdate }: DashboardProps) {
  const [devices, setDevices] = useState<DeviceState[]>([]);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [toast, setToast] = useState<string | null>(null);
  const toastTimer = useRef<number | undefined>(undefined);

  // Single toast slot with auto-dismiss; a new error replaces the previous one.
  const showToast = useCallback((message: string) => {
    setToast(message);
    window.clearTimeout(toastTimer.current);
    toastTimer.current = window.setTimeout(() => setToast(null), TOAST_DISMISS_MS);
  }, []);
  useEffect(() => () => window.clearTimeout(toastTimer.current), []);

  const load = useCallback(async () => {
    setLoading(true);
    setLoadError(null);
    try {
      setDevices(await getDevices());
    } catch (err) {
      setLoadError(err instanceof Error ? err.message : 'failed to load devices');
    } finally {
      setLoading(false);
    }
  }, []);

  // Initial snapshot on mount.
  useEffect(() => {
    void load();
  }, [load]);

  // Merge a WS push: replace the matching device, or append a brand-new one
  // (first state report of a device that wasn't in the snapshot).
  useEffect(() => {
    if (!lastUpdate) return;
    setDevices((current) =>
      current.some((d) => d.id === lastUpdate.id)
        ? current.map((d) => (d.id === lastUpdate.id ? lastUpdate : d))
        : [...current, lastUpdate],
    );
  }, [lastUpdate]);

  if (loading) {
    return <p className="text-slate-400">Loading devices…</p>;
  }

  if (loadError) {
    return (
      <div className="rounded-lg border border-red-800 bg-red-950 p-4 text-red-200">
        <p>
          Server offline — <span className="text-red-300">{loadError}</span>
        </p>
        <button
          type="button"
          onClick={() => void load()}
          className="mt-3 rounded bg-red-700 px-3 py-1 text-sm hover:bg-red-600"
        >
          Retry
        </button>
      </div>
    );
  }

  return (
    <>
      {devices.length === 0 ? (
        <p className="text-slate-400">
          No devices yet. Run{' '}
          <code className="rounded bg-slate-800 px-1.5 py-0.5 text-slate-300">make sim-on</code>{' '}
          to simulate the ESP32 reporting its first state.
        </p>
      ) : (
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {devices.map((d) => (
            <DeviceCard key={d.id} device={d} onError={showToast} />
          ))}
        </div>
      )}
      <Toast message={toast} />
    </>
  );
}

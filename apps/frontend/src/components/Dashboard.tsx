import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { getDevices } from '../services/api';
import type { DeviceState } from '../types/device';
import { DeviceCard } from './DeviceCard';
import { EmptyState } from './EmptyState';
import { Toast } from './Toast';

const TOAST_DISMISS_MS = 4000;
const SKELETON_CARDS = 3;

interface DashboardProps {
  /** Latest update from the app-wide WebSocket (owned by App, single socket). */
  lastUpdate: DeviceState | null;
  /** WebSocket connectivity — forwarded to the first-run onboarding steps. */
  wsConnected: boolean;
}

/**
 * Fetches the device list on mount (REST gives the full snapshot) and then
 * keeps it fresh by merging WebSocket pushes (deltas) into local state —
 * snapshot + stream, the classic pattern for real-time dashboards.
 * Renders grouped by room: hierarchy that matches how people think about a
 * house, and it scales visually from one device to many.
 */
export function Dashboard({ lastUpdate, wsConnected }: DashboardProps) {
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

  // Group by room, rooms and devices alphabetically — a stable, scannable order.
  const rooms = useMemo(() => {
    const byRoom = new Map<string, DeviceState[]>();
    for (const device of devices) {
      const list = byRoom.get(device.room) ?? [];
      list.push(device);
      byRoom.set(device.room, list);
    }
    return [...byRoom.entries()]
      .sort(([a], [b]) => a.localeCompare(b))
      .map(([room, list]) => ({
        room,
        devices: [...list].sort((a, b) => a.device.localeCompare(b.device)),
      }));
  }, [devices]);

  if (loading) {
    // Skeleton cards instead of a text blip: feedback within 300ms and the
    // grid space is reserved, so content doesn't jump when it arrives (CLS).
    return (
      <div aria-busy="true" className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
        <span className="sr-only">Loading devices…</span>
        {Array.from({ length: SKELETON_CARDS }, (_, i) => (
          <div
            key={i}
            aria-hidden="true"
            className="rounded-xl border border-slate-700 bg-slate-800 p-5 motion-safe:animate-pulse"
          >
            <div className="flex items-start justify-between gap-3">
              <div className="min-w-0 flex-1 space-y-2">
                <div className="h-5 w-2/5 rounded bg-slate-700" />
                <div className="h-4 w-1/4 rounded bg-slate-700" />
              </div>
              <div className="h-7 w-12 rounded-full bg-slate-700" />
            </div>
            <div className="mt-5 h-3 w-1/3 rounded bg-slate-700" />
          </div>
        ))}
      </div>
    );
  }

  if (loadError) {
    return (
      <div className="mx-auto max-w-md rounded-xl border border-red-800 bg-red-950 p-5 text-red-200">
        <h2 className="font-semibold">Can't reach the backend</h2>
        <p className="mt-1 text-sm text-red-300">{loadError}</p>
        <p className="mt-3 text-sm text-red-200">
          Start it with{' '}
          <code className="rounded bg-red-900/60 px-1.5 py-0.5 font-mono text-red-100">
            make infra && make backend
          </code>{' '}
          then retry.
        </p>
        <button
          type="button"
          onClick={() => void load()}
          className="mt-4 min-h-11 cursor-pointer rounded-md bg-red-700 px-4 py-2 text-sm text-red-50 transition-colors duration-200 hover:bg-red-600 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-red-300 focus-visible:ring-offset-2 focus-visible:ring-offset-red-950 sm:min-h-0 sm:py-1.5"
        >
          Retry
        </button>
      </div>
    );
  }

  return (
    <>
      {devices.length === 0 ? (
        <EmptyState wsConnected={wsConnected} />
      ) : (
        <div className="space-y-8">
          {rooms.map(({ room, devices: roomDevices }) => (
            <section key={room} aria-label={`Room: ${room}`}>
              <h2 className="mb-3 flex items-baseline gap-2 text-sm font-semibold uppercase tracking-wider text-slate-400">
                <span className="capitalize">{room}</span>
                <span className="text-xs font-normal normal-case tracking-normal text-slate-500">
                  {roomDevices.length} {roomDevices.length === 1 ? 'device' : 'devices'}
                </span>
              </h2>
              <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
                {roomDevices.map((d) => (
                  <DeviceCard key={d.id} device={d} onError={showToast} />
                ))}
              </div>
            </section>
          ))}
        </div>
      )}
      <Toast message={toast} />
    </>
  );
}

import { useEffect, useRef, useState } from 'react';
import type { DeviceState } from '../types/device';

// Reconnect backoff: 1s → 2s → 4s → 8s → capped at 10s (docs/architecture.md).
const INITIAL_BACKOFF_MS = 1000;
const MAX_BACKOFF_MS = 10000;

interface UseWebSocketResult {
  /** Most recent device update pushed by the backend; null until the first one. */
  lastUpdate: DeviceState | null;
  /** True while the socket is open — drives the status indicator and banner. */
  connected: boolean;
}

/**
 * Maintains one WebSocket to the backend hub. Incoming messages are parsed as
 * DeviceState and exposed as `lastUpdate`; consumers merge them into their own
 * state. Reconnects automatically with exponential backoff, resetting the
 * backoff after every successful connection.
 */
export function useWebSocket(url: string): UseWebSocketResult {
  const [lastUpdate, setLastUpdate] = useState<DeviceState | null>(null);
  const [connected, setConnected] = useState(false);

  // Refs instead of state: reconnect bookkeeping must survive re-renders
  // without retriggering the effect (its only dependency is the url).
  const backoffRef = useRef(INITIAL_BACKOFF_MS);
  const timerRef = useRef<number | undefined>(undefined);
  const unmountedRef = useRef(false);

  useEffect(() => {
    unmountedRef.current = false;
    let ws: WebSocket;

    const connect = () => {
      ws = new WebSocket(url);

      ws.onopen = () => {
        setConnected(true);
        backoffRef.current = INITIAL_BACKOFF_MS; // healthy again — reset the ladder
      };

      ws.onmessage = (event: MessageEvent<string>) => {
        try {
          setLastUpdate(JSON.parse(event.data) as DeviceState);
        } catch {
          console.warn('ws: ignoring non-JSON message', event.data);
        }
      };

      // The browser always follows onerror with onclose, so reconnection
      // logic lives in one place only.
      ws.onclose = () => {
        setConnected(false);
        if (unmountedRef.current) return; // deliberate close — stay closed
        timerRef.current = window.setTimeout(connect, backoffRef.current);
        backoffRef.current = Math.min(backoffRef.current * 2, MAX_BACKOFF_MS);
      };
    };

    connect();

    return () => {
      // Mark first so the onclose triggered by ws.close() doesn't reconnect.
      unmountedRef.current = true;
      window.clearTimeout(timerRef.current);
      ws.close();
    };
  }, [url]);

  return { lastUpdate, connected };
}

import type { DeviceState, ToggleResponse } from '../types/device';

/** Backend base URL; override with VITE_API_URL when deploying (see .env.example). */
const API_URL: string = import.meta.env.VITE_API_URL ?? 'http://localhost:8080';

/**
 * Small fetch wrapper shared by every call: prefixes the base URL and turns
 * both network failures and non-2xx statuses into thrown Errors with a
 * user-presentable message (the backend answers errors as {"error": "..."}).
 */
async function request<T>(path: string, init?: RequestInit): Promise<T> {
  let res: Response;
  try {
    res = await fetch(`${API_URL}${path}`, init);
  } catch {
    // fetch only rejects on network-level problems (server down, CORS, DNS).
    throw new Error('server unreachable');
  }
  if (!res.ok) {
    const body = (await res.json().catch(() => null)) as { error?: string } | null;
    throw new Error(body?.error ?? `request failed with status ${res.status}`);
  }
  return res.json() as Promise<T>;
}

/** GET /api/devices — every device with its current state. */
export function getDevices(): Promise<DeviceState[]> {
  return request<DeviceState[]>('/api/devices');
}

/** GET /api/devices/:id — one device. */
export function getDevice(id: number): Promise<DeviceState> {
  return request<DeviceState>(`/api/devices/${id}`);
}

/**
 * POST /api/devices/:id/toggle — asks the backend to publish the inverted
 * state as an MQTT command. Resolves on 202 Accepted, meaning "command sent",
 * not "device switched": the confirmed state arrives later via WebSocket.
 */
export function toggleDevice(id: number): Promise<ToggleResponse> {
  return request<ToggleResponse>(`/api/devices/${id}/toggle`, { method: 'POST' });
}

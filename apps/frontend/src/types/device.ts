/**
 * Mirror of the backend's model.DeviceState JSON (internal/model/device.go).
 * The same shape arrives from both REST responses and WebSocket pushes,
 * which is why the whole frontend needs exactly one device type.
 */
export interface DeviceState {
  id: number;
  room: string;
  device: string;
  state: 'on' | 'off';
  /** RFC 3339 timestamp of the last confirmed state change. */
  updated_at: string;
}

/** Body of the 202 Accepted response from POST /api/devices/:id/toggle. */
export interface ToggleResponse {
  id: number;
  room: string;
  device: string;
  /** The command that was published to the device — not yet its confirmed state. */
  command: 'on' | 'off';
}

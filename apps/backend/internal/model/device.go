// Package model defines the domain types shared by every backend layer.
// It imports nothing from the rest of the project, so any package can depend
// on it without creating cycles.
package model

import "time"

// Valid device states — the same strings used in the database CHECK constraint,
// the MQTT payloads, and the JSON API.
const (
	StateOn  = "on"
	StateOff = "off"
)

// DeviceState is the single domain entity: one device and its current state.
// The JSON tags define the wire format used by both the REST API and the
// WebSocket broadcasts, so the frontend only needs one type too.
type DeviceState struct {
	ID        int       `json:"id"`
	Room      string    `json:"room"`
	Device    string    `json:"device"`
	State     string    `json:"state"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Toggle returns the opposite of the current state ("on" → "off", "off" → "on").
// It deliberately does not mutate the receiver: the stored state only changes
// when the device itself confirms the switch via MQTT.
func (d DeviceState) Toggle() string {
	if d.State == StateOn {
		return StateOff
	}
	return StateOn
}

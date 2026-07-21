package model

import "testing"

// Table-driven per the Uber Go style guide: each case is data, the assertion
// logic exists exactly once.
func TestDeviceStateToggle(t *testing.T) {
	tests := []struct {
		name  string
		state string
		want  string
	}{
		{name: "on flips to off", state: StateOn, want: StateOff},
		{name: "off flips to on", state: StateOff, want: StateOn},
		// Anything unexpected lands on "on": Toggle treats only StateOn as on,
		// so a corrupt value produces a safe, definite command.
		{name: "unknown state yields on", state: "dimmed", want: StateOn},
		{name: "empty state yields on", state: "", want: StateOn},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := DeviceState{State: tt.state}
			if got := d.Toggle(); got != tt.want {
				t.Errorf("DeviceState{State: %q}.Toggle() = %q, want %q", tt.state, got, tt.want)
			}
		})
	}
}

// Toggle must not mutate the receiver — the stored state only changes when the
// device confirms over MQTT.
func TestDeviceStateToggleDoesNotMutate(t *testing.T) {
	d := DeviceState{State: StateOn}
	d.Toggle()
	if d.State != StateOn {
		t.Errorf("Toggle() mutated the receiver: state is now %q, want %q", d.State, StateOn)
	}
}

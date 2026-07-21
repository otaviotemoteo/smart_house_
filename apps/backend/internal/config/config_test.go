package config

import (
	"os"
	"strings"
	"testing"
)

// configKeys is every variable Load reads — cleared per test so ambient shell
// values can't leak into assertions.
var configKeys = []string{
	"DB_HOST", "DB_PORT", "DB_USER", "DB_PASSWORD", "DB_NAME",
	"MQTT_BROKER", "MQTT_PORT", "MQTT_CLIENT_ID",
	"API_PORT", "CORS_ORIGIN",
}

// clearConfigEnv unsets every config variable for the duration of the test,
// restoring prior values afterwards. t.Setenv can't express "unset", hence
// the manual cleanup dance.
func clearConfigEnv(t *testing.T) {
	t.Helper()
	for _, key := range configKeys {
		if value, ok := os.LookupEnv(key); ok {
			t.Cleanup(func() { _ = os.Setenv(key, value) })
			if err := os.Unsetenv(key); err != nil {
				t.Fatalf("unsetting %s: %v", key, err)
			}
		}
	}
}

func TestLoadDefaults(t *testing.T) {
	clearConfigEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() with empty environment returned error: %v", err)
	}

	// Spot-check the values that must line up with docker-compose.yml.
	if cfg.DBHost != "localhost" || cfg.DBPort != 5432 {
		t.Errorf("database defaults = %s:%d, want localhost:5432", cfg.DBHost, cfg.DBPort)
	}
	if cfg.MQTTPort != 1883 || cfg.APIPort != 8080 {
		t.Errorf("port defaults mqtt=%d api=%d, want 1883/8080", cfg.MQTTPort, cfg.APIPort)
	}
	if cfg.CORSOrigin != "http://localhost:5173" {
		t.Errorf("CORSOrigin default = %q, want the vite dev origin", cfg.CORSOrigin)
	}
}

func TestLoadRejectsInvalidValues(t *testing.T) {
	tests := []struct {
		name    string
		key     string
		value   string
		wantErr string
	}{
		{name: "non-numeric port", key: "DB_PORT", value: "abc", wantErr: "must be an integer"},
		{name: "port above range", key: "API_PORT", value: "70000", wantErr: "between 1 and 65535"},
		{name: "zero port", key: "MQTT_PORT", value: "0", wantErr: "between 1 and 65535"},
		{name: "negative port", key: "DB_PORT", value: "-1", wantErr: "between 1 and 65535"},
		// Explicitly-empty is an error, not a silent fallback to the default.
		{name: "explicitly empty required var", key: "DB_USER", value: "", wantErr: "must not be empty"},
		{name: "explicitly empty origin", key: "CORS_ORIGIN", value: "", wantErr: "must not be empty"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearConfigEnv(t)
			t.Setenv(tt.key, tt.value)

			_, err := Load()
			if err == nil {
				t.Fatalf("Load() with %s=%q returned nil error, want %q", tt.key, tt.value, tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("Load() error = %q, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

func TestDatabaseDSNEscapesCredentials(t *testing.T) {
	clearConfigEnv(t)
	// Characters that would corrupt a naively-concatenated URL.
	t.Setenv("DB_PASSWORD", "p@ss/wo:rd")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}

	dsn := cfg.DatabaseDSN()
	if strings.Contains(dsn, "p@ss/wo:rd") {
		t.Errorf("DatabaseDSN() = %q, raw special characters must be escaped", dsn)
	}
	if !strings.HasPrefix(dsn, "postgres://") || !strings.HasSuffix(dsn, "sslmode=disable") {
		t.Errorf("DatabaseDSN() = %q, want postgres://…?sslmode=disable shape", dsn)
	}
}

func TestMQTTBrokerURL(t *testing.T) {
	clearConfigEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned error: %v", err)
	}
	if got, want := cfg.MQTTBrokerURL(), "tcp://localhost:1883"; got != want {
		t.Errorf("MQTTBrokerURL() = %q, want %q", got, want)
	}
}

// Package config loads and validates every backend setting from environment
// variables. All other packages receive plain values from here — nothing else
// in the codebase reads os.Getenv.
package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
)

// Config holds the full runtime configuration. Defaults match docker-compose.yml
// so `docker compose up && make run` works with no .env file at all.
type Config struct {
	DBHost     string
	DBPort     int
	DBUser     string
	DBPassword string
	DBName     string

	MQTTBroker   string
	MQTTPort     int
	MQTTClientID string

	APIPort    int
	CORSOrigin string
}

// Load reads the environment and fails fast on invalid values, so a
// misconfigured server dies at boot instead of at first use.
func Load() (*Config, error) {
	cfg := &Config{
		DBHost:       getEnv("DB_HOST", "localhost"),
		DBUser:       getEnv("DB_USER", "smarthome"),
		DBPassword:   getEnv("DB_PASSWORD", "smarthome_dev"),
		DBName:       getEnv("DB_NAME", "smarthome"),
		MQTTBroker:   getEnv("MQTT_BROKER", "localhost"),
		MQTTClientID: getEnv("MQTT_CLIENT_ID", "smarthome-backend"),
		CORSOrigin:   getEnv("CORS_ORIGIN", "http://localhost:5173"),
	}

	var err error
	if cfg.DBPort, err = getEnvInt("DB_PORT", 5432); err != nil {
		return nil, err
	}
	if cfg.MQTTPort, err = getEnvInt("MQTT_PORT", 1883); err != nil {
		return nil, err
	}
	if cfg.APIPort, err = getEnvInt("API_PORT", 8080); err != nil {
		return nil, err
	}
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// DatabaseDSN builds the Postgres connection URL. url.URL handles escaping, so
// passwords with special characters survive intact.
// sslmode=disable is deliberate: Postgres is always local to the backend
// (docker-compose in dev, same VM in production — see docs/deployment.md).
func (c *Config) DatabaseDSN() string {
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(c.DBUser, c.DBPassword),
		Host:     fmt.Sprintf("%s:%d", c.DBHost, c.DBPort),
		Path:     c.DBName,
		RawQuery: "sslmode=disable",
	}
	return u.String()
}

// MQTTBrokerURL builds the broker address in the form paho expects.
func (c *Config) MQTTBrokerURL() string {
	return fmt.Sprintf("tcp://%s:%d", c.MQTTBroker, c.MQTTPort)
}

// validate rejects values that would otherwise only fail later at connect time.
func (c *Config) validate() error {
	required := map[string]string{
		"DB_HOST":        c.DBHost,
		"DB_USER":        c.DBUser,
		"DB_PASSWORD":    c.DBPassword,
		"DB_NAME":        c.DBName,
		"MQTT_BROKER":    c.MQTTBroker,
		"MQTT_CLIENT_ID": c.MQTTClientID,
		"CORS_ORIGIN":    c.CORSOrigin,
	}
	for key, value := range required {
		if value == "" {
			return fmt.Errorf("config: %s must not be empty", key)
		}
	}
	ports := map[string]int{"DB_PORT": c.DBPort, "MQTT_PORT": c.MQTTPort, "API_PORT": c.APIPort}
	for key, port := range ports {
		if port < 1 || port > 65535 {
			return fmt.Errorf("config: %s must be between 1 and 65535, got %d", key, port)
		}
	}
	return nil
}

// getEnv returns key's value, or fallback when the variable is unset.
// A variable explicitly set to "" is returned as-is so validate can reject it —
// silently substituting a default there would hide a real misconfiguration.
func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return fallback
}

// getEnvInt is getEnv for integers; non-numeric values are a fatal config error.
func getEnvInt(key string, fallback int) (int, error) {
	v, ok := os.LookupEnv(key)
	if !ok {
		return fallback, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("config: %s must be an integer, got %q", key, v)
	}
	return n, nil
}

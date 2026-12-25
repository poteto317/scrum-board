package kanban

import (
	"log/slog"
	"strings"
)

const (
	defaultSignUpsPerDay = 100
	maxSignUpsPerDayEnv  = 10_000
)

// SignUpConfig says whether people may create accounts themselves. The zero value is no.
type SignUpConfig struct {
	Enabled bool
	PerDay  int
}

// ParseSignUpConfig reads SIGNUP_ENABLED (only "true" opens sign-up, so that a typo does not) and
// SIGNUP_DAILY_LIMIT.
func ParseSignUpConfig(getenv func(string) string) SignUpConfig {
	cfg := SignUpConfig{PerDay: defaultSignUpsPerDay}
	cfg.Enabled = parseOptIn(getenv, "SIGNUP_ENABLED")
	if v, ok, warn := parseRequiredBoundedInt(getenv("SIGNUP_DAILY_LIMIT"), maxSignUpsPerDayEnv); ok {
		cfg.PerDay = v
	} else if warn != "" {
		slog.Warn("SIGNUP_DAILY_LIMIT ignored; using default", "reason", warn, "default", cfg.PerDay)
	}
	return cfg
}

// parseOptIn reads a setting that is off unless it is "true", so that a typo does not turn it on.
func parseOptIn(getenv func(string) string, key string) bool {
	switch strings.ToLower(strings.TrimSpace(getenv(key))) {
	case "true":
		return true
	case "", "false":
	default:
		slog.Warn(key+" ignored; it stays off", "reason", "neither true nor false")
	}
	return false
}

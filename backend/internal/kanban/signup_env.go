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
	switch raw := strings.TrimSpace(getenv("SIGNUP_ENABLED")); strings.ToLower(raw) {
	case "true":
		cfg.Enabled = true
	case "", "false":
	default:
		slog.Warn("SIGNUP_ENABLED ignored; sign-up stays off", "reason", "neither true nor false")
	}
	if v, ok, warn := parseRequiredBoundedInt(getenv("SIGNUP_DAILY_LIMIT"), maxSignUpsPerDayEnv); ok {
		cfg.PerDay = v
	} else if warn != "" {
		slog.Warn("SIGNUP_DAILY_LIMIT ignored; using default", "reason", warn, "default", cfg.PerDay)
	}
	return cfg
}

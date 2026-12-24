package kanban

import "log/slog"

const (
	defaultTrialsPerDay = 50
	maxTrialsPerDayEnv  = 1000
)

// TrialConfig says whether people may try the app without an account. The zero value is no.
type TrialConfig struct {
	Enabled bool
	PerDay  int
}

// ParseTrialConfig reads TRIAL_ENABLED and TRIAL_DAILY_LIMIT.
func ParseTrialConfig(getenv func(string) string) TrialConfig {
	cfg := TrialConfig{Enabled: parseOptIn(getenv, "TRIAL_ENABLED"), PerDay: defaultTrialsPerDay}
	if v, ok, warn := parseRequiredBoundedInt(getenv("TRIAL_DAILY_LIMIT"), maxTrialsPerDayEnv); ok {
		cfg.PerDay = v
	} else if warn != "" {
		slog.Warn("TRIAL_DAILY_LIMIT ignored; using default", "reason", warn, "default", cfg.PerDay)
	}
	return cfg
}

// WithTrial opens or closes trials (closed by default).
func WithTrial(cfg TrialConfig) Option {
	return func(h *handler) { h.trialConfig = cfg }
}

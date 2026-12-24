package kanban

import (
	"strings"
	"testing"
)

func TestParseTrialConfig(t *testing.T) {
	for _, tc := range []struct {
		enabled, limit string
		want           TrialConfig
		warns          bool
	}{
		{"", "", TrialConfig{false, 50}, false},
		{"false", "", TrialConfig{false, 50}, false},
		{"1", "", TrialConfig{false, 50}, true},
		{"true", "", TrialConfig{true, 50}, false},
		{" TRUE ", "1", TrialConfig{true, 1}, false},
		{"true", "1000", TrialConfig{true, 1000}, false},
		{"true", "1001", TrialConfig{true, 50}, true},
		{"true", "0", TrialConfig{true, 50}, true},
		{"true", "-1", TrialConfig{true, 50}, true},
		{"true", "many", TrialConfig{true, 50}, true},
	} {
		t.Run(tc.enabled+"/"+tc.limit, func(t *testing.T) {
			log := withAuditLog(t)
			env := map[string]string{"TRIAL_ENABLED": tc.enabled, "TRIAL_DAILY_LIMIT": tc.limit}
			if got := ParseTrialConfig(func(k string) string { return env[k] }); got != tc.want {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
			if got := strings.Contains(log.String(), "ignored"); got != tc.warns {
				t.Errorf("warned %v, want %v: %s", got, tc.warns, log)
			}
		})
	}
}

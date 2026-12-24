package kanban

import (
	"strings"
	"testing"
)

func TestParseSignUpConfig(t *testing.T) {
	for _, tc := range []struct {
		enabled, limit string
		want           SignUpConfig
		warns          bool
	}{
		{"", "", SignUpConfig{false, 100}, false},
		{"  ", "", SignUpConfig{false, 100}, false},
		{"false", "", SignUpConfig{false, 100}, false},
		{"1", "", SignUpConfig{false, 100}, true},
		{"yes", "", SignUpConfig{false, 100}, true},
		{"ture", "", SignUpConfig{false, 100}, true},
		{"true", "", SignUpConfig{true, 100}, false},
		{" TRUE ", "1", SignUpConfig{true, 1}, false},
		{"true", "10000", SignUpConfig{true, 10000}, false},
		{"true", "10001", SignUpConfig{true, 100}, true},
		{"true", "0", SignUpConfig{true, 100}, true},
		{"true", "-1", SignUpConfig{true, 100}, true},
		{"true", "many", SignUpConfig{true, 100}, true},
	} {
		t.Run(tc.enabled+"/"+tc.limit, func(t *testing.T) {
			log := withAuditLog(t)
			env := map[string]string{"SIGNUP_ENABLED": tc.enabled, "SIGNUP_DAILY_LIMIT": tc.limit}
			if got := ParseSignUpConfig(func(k string) string { return env[k] }); got != tc.want {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
			if got := strings.Contains(log.String(), "ignored"); got != tc.warns {
				t.Errorf("warned %v, want %v: %s", got, tc.warns, log)
			}
		})
	}
}

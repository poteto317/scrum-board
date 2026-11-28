package kanban

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func withAuditLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	buf := &bytes.Buffer{}
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return buf
}

func countAuditEvent(log, event, outcome string) int {
	needle := `"event":"` + event + `"`
	outNeedle := `"outcome":"` + outcome + `"`
	n := 0
	for _, line := range strings.Split(log, "\n") {
		if strings.Contains(line, needle) && strings.Contains(line, outNeedle) {
			n++
		}
	}
	return n
}

func TestSecurityAuditEmitsEventAndOutcome(t *testing.T) {
	buf := withAuditLog(t)
	securityAudit(slog.LevelInfo, "user.create", "success", "target_user_id", int64(3))
	out := buf.String()
	if !strings.Contains(out, `"event":"user.create"`) || !strings.Contains(out, `"outcome":"success"`) {
		t.Fatalf("log=%s", out)
	}
	if !strings.Contains(out, securityAuditMsg) {
		t.Fatalf("missing msg: %s", out)
	}
}

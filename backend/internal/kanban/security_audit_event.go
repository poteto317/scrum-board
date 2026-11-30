package kanban

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"
)

const (
	securityAuditEventPasswordChange = "auth.password_change"
	securityAuditOutcomeSuccess      = "success"
	defaultSecurityAuditListLimit    = 50
	maxSecurityAuditListLimit        = 200
)

// SecurityAuditEvent is a persisted security audit row (no secrets).
type SecurityAuditEvent struct {
	ID             int64           `json:"id"`
	CreatedAt      time.Time       `json:"createdAt"`
	Event          string          `json:"event"`
	Outcome        string          `json:"outcome"`
	ActorUserID    int64           `json:"actorUserId"`
	TargetUserID   int64           `json:"targetUserId"`
	ActorLoginName string          `json:"actorLoginName,omitempty"`
	TargetLoginName string         `json:"targetLoginName,omitempty"`
	ClientIP       string          `json:"clientIp"`
	Detail         json.RawMessage `json:"detail"`
}

type passwordChangeAuditDetail struct {
	PasswordChanged bool `json:"password_changed"`
}

// InsertSecurityAuditEvent stores one audit row. detail must not contain secrets.
func (r MySQLRepository) InsertSecurityAuditEvent(ctx context.Context, event SecurityAuditEvent) error {
	detail := event.Detail
	if len(detail) == 0 {
		detail = json.RawMessage(`{}`)
	}
	_, err := r.DB.ExecContext(ctx, `
INSERT INTO security_audit_events (event, outcome, actor_user_id, target_user_id, client_ip, detail)
VALUES (?, ?, ?, ?, ?, ?)`,
		event.Event, event.Outcome, event.ActorUserID, event.TargetUserID, event.ClientIP, detail)
	if err != nil {
		return fmt.Errorf("insert security_audit_events: %w", err)
	}
	return nil
}

// ListSecurityAuditEvents returns newest events first, at most limit rows.
func (r MySQLRepository) ListSecurityAuditEvents(ctx context.Context, limit int) ([]SecurityAuditEvent, error) {
	if limit < 1 {
		limit = defaultSecurityAuditListLimit
	}
	if limit > maxSecurityAuditListLimit {
		limit = maxSecurityAuditListLimit
	}
	rows, err := r.DB.QueryContext(ctx, `
SELECT e.id, e.created_at, e.event, e.outcome, e.actor_user_id, e.target_user_id,
       COALESCE(a.login_name, ''), COALESCE(t.login_name, ''), e.client_ip, e.detail
  FROM security_audit_events e
  LEFT JOIN users a ON a.id = e.actor_user_id
  LEFT JOIN users t ON t.id = e.target_user_id
 ORDER BY e.created_at DESC, e.id DESC
 LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("list security_audit_events: %w", err)
	}
	defer rows.Close()
	var out []SecurityAuditEvent
	for rows.Next() {
		var ev SecurityAuditEvent
		var detail []byte
		if err := rows.Scan(&ev.ID, &ev.CreatedAt, &ev.Event, &ev.Outcome,
			&ev.ActorUserID, &ev.TargetUserID, &ev.ActorLoginName, &ev.TargetLoginName,
			&ev.ClientIP, &detail); err != nil {
			return nil, fmt.Errorf("scan security_audit_events: %w", err)
		}
		ev.Detail = json.RawMessage(detail)
		out = append(out, ev)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list security_audit_events: %w", err)
	}
	if out == nil {
		out = []SecurityAuditEvent{}
	}
	return out, nil
}

func newPasswordChangeAuditEvent(actorID, targetID int64, clientIP string) SecurityAuditEvent {
	detail, _ := json.Marshal(passwordChangeAuditDetail{PasswordChanged: true})
	return SecurityAuditEvent{
		Event:        securityAuditEventPasswordChange,
		Outcome:      securityAuditOutcomeSuccess,
		ActorUserID:  actorID,
		TargetUserID: targetID,
		ClientIP:     clientIP,
		Detail:       detail,
	}
}

// persistPasswordChangeAudit writes auth.password_change to the DB after a successful password update.
// slog user.update is emitted separately by callers; failures here are logged only.
func persistPasswordChangeAudit(ctx context.Context, repo Repository, actorID, targetUserID int64, clientIP string) {
	ev := newPasswordChangeAuditEvent(actorID, targetUserID, clientIP)
	if err := repo.InsertSecurityAuditEvent(ctx, ev); err != nil {
		slogPersistSecurityAuditErr(err)
	}
}

func slogPersistSecurityAuditErr(err error) {
	if err == nil {
		return
	}
	securityAudit(slog.LevelWarn, "security_audit.persist", "failure", "error", err.Error())
}
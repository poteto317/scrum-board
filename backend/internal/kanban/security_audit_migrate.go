package kanban

import (
	"context"
	"fmt"
)

// Keep in sync with database/init/001_schema.sql (security_audit_events).
const securityAuditEventsDDL = `CREATE TABLE IF NOT EXISTS security_audit_events (
  id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  event VARCHAR(64) NOT NULL,
  outcome VARCHAR(16) NOT NULL,
  actor_user_id BIGINT NOT NULL,
  target_user_id BIGINT NOT NULL,
  client_ip VARCHAR(45) NOT NULL DEFAULT '',
  detail JSON NOT NULL,
  CONSTRAINT fk_security_audit_actor FOREIGN KEY (actor_user_id) REFERENCES users(id) ON DELETE RESTRICT,
  CONSTRAINT fk_security_audit_target FOREIGN KEY (target_user_id) REFERENCES users(id) ON DELETE RESTRICT,
  INDEX security_audit_created (created_at DESC, id DESC)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`

// InitializeSecurityAuditEvents creates security_audit_events when missing (idempotent).
func (r MySQLRepository) InitializeSecurityAuditEvents(ctx context.Context) error {
	if _, err := r.DB.ExecContext(ctx, securityAuditEventsDDL); err != nil {
		return fmt.Errorf("create security_audit_events: %w", err)
	}
	return nil
}
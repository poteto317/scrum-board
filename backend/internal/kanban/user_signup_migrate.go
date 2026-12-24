package kanban

import (
	"context"
	"fmt"
	"time"
)

// Keep in sync with database/init/001_schema.sql (user_signups).
const userSignupsDDL = `CREATE TABLE IF NOT EXISTS user_signups (
 user_id BIGINT NOT NULL PRIMARY KEY,
 ip_bucket VARCHAR(64) NOT NULL DEFAULT '',
 created_at DATETIME(6) NOT NULL,
 INDEX user_signups_created_at (created_at),
 CONSTRAINT fk_user_signups_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`

// InitializeUserSignups creates the table when missing (idempotent; it references users) and forgets
// the networks that no longer count.
func (r MySQLRepository) InitializeUserSignups(ctx context.Context) error {
	if _, err := r.DB.ExecContext(ctx, userSignupsDDL); err != nil {
		return fmt.Errorf("create user_signups: %w", err)
	}
	if err := signUpLedger.forgetNetworks(ctx, r.DB, accountQuotaStart(time.Now())); err != nil {
		return fmt.Errorf("forget old sign-up networks: %w", err)
	}
	return nil
}

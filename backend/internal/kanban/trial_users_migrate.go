package kanban

import (
	"context"
	"fmt"
	"time"
)

// Keep in sync with database/init/001_schema.sql (trial_users).
const trialUsersDDL = `CREATE TABLE IF NOT EXISTS trial_users (
 user_id BIGINT NOT NULL PRIMARY KEY,
 ip_bucket VARCHAR(64) NOT NULL DEFAULT '',
 created_at DATETIME(6) NOT NULL,
 expires_at DATETIME(6) NOT NULL,
 writes INT NOT NULL DEFAULT 0,
 INDEX trial_users_created_at (created_at),
 INDEX trial_users_expires_at (expires_at),
 CONSTRAINT fk_trial_users_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`

// InitializeTrialUsers creates the table when missing (idempotent; it references users) and forgets the
// networks that no longer count.
func (r MySQLRepository) InitializeTrialUsers(ctx context.Context) error {
	if _, err := r.DB.ExecContext(ctx, trialUsersDDL); err != nil {
		return fmt.Errorf("create trial_users: %w", err)
	}
	if err := trialLedger.forgetNetworks(ctx, r.DB, accountQuotaStart(time.Now())); err != nil {
		return fmt.Errorf("forget old trial networks: %w", err)
	}
	return nil
}

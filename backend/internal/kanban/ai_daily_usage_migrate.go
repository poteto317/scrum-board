package kanban

import (
	"context"
	"fmt"
)

// Keep in sync with database/init/001_schema.sql (user_ai_daily_usage).
const userAIDailyUsageDDL = `CREATE TABLE IF NOT EXISTS user_ai_daily_usage (
 user_id BIGINT NOT NULL,
 kind VARCHAR(16) NOT NULL,
 usage_date DATE NOT NULL,
 used INT NOT NULL,
 PRIMARY KEY (user_id, kind),
 CONSTRAINT fk_user_ai_daily_usage_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`

// InitializeUserAIDailyUsage creates the table when missing (idempotent). It references users.
func (r MySQLRepository) InitializeUserAIDailyUsage(ctx context.Context) error {
	if _, err := r.DB.ExecContext(ctx, userAIDailyUsageDDL); err != nil {
		return fmt.Errorf("create user_ai_daily_usage: %w", err)
	}
	return nil
}

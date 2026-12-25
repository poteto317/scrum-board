package kanban

import (
	"context"
	"fmt"
)

// Keep in sync with database/init/001_schema.sql (ai_self_signup_usage).
const (
	aiSelfSignUpUsageDDL = `CREATE TABLE IF NOT EXISTS ai_self_signup_usage (
 id TINYINT NOT NULL PRIMARY KEY,
 usage_date DATE NOT NULL,
 used INT NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`
	aiSelfSignUpUsageRow = `INSERT IGNORE INTO ai_self_signup_usage (id, usage_date, used) VALUES (1, '2000-01-01', 0)`
)

// InitializeAISelfSignUpUsage creates the table with its only row when missing (idempotent).
func (r MySQLRepository) InitializeAISelfSignUpUsage(ctx context.Context) error {
	for _, statement := range []string{aiSelfSignUpUsageDDL, aiSelfSignUpUsageRow} {
		if _, err := r.DB.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("create ai_self_signup_usage: %w", err)
		}
	}
	return nil
}

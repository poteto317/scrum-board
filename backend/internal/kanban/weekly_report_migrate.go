package kanban

import (
	"context"
	"fmt"
)

const weeklyReportsDDL = `CREATE TABLE IF NOT EXISTS weekly_reports (
  user_id BIGINT NOT NULL,
  week_start DATE NOT NULL,
  fields JSON NOT NULL,
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (user_id, week_start),
  CONSTRAINT fk_weekly_reports_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`

// InitializeWeeklyReports creates the per-user weekly report table.
func (r MySQLRepository) InitializeWeeklyReports(ctx context.Context) error {
	if _, err := r.DB.ExecContext(ctx, weeklyReportsDDL); err != nil {
		return fmt.Errorf("create weekly_reports: %w", err)
	}
	return nil
}
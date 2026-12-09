package kanban

import (
	"context"
	"fmt"
)

// Keep in sync with database/init/001_schema.sql (perf_records).
const perfRecordsDDL = `CREATE TABLE IF NOT EXISTS perf_records (
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
 project_id BIGINT NOT NULL,
 label VARCHAR(200) NOT NULL,
 note VARCHAR(500) NULL,
 source VARCHAR(100) NULL,
 samples_json JSON NOT NULL,
 created_by_user_id BIGINT NOT NULL,
 created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
 CONSTRAINT fk_perf_records_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE,
 INDEX perf_records_project_created (project_id, created_at DESC, id DESC)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`

// InitializePerfRecords creates perf_records if missing.
func (r MySQLRepository) InitializePerfRecords(ctx context.Context) error {
	var locked int
	if err := r.DB.QueryRowContext(ctx, "SELECT GET_LOCK('scrumboard_perf_records_migrate', 30)").Scan(&locked); err != nil {
		return err
	}
	if locked != 1 {
		return fmt.Errorf("perf_records migrate lock busy")
	}
	defer r.DB.ExecContext(ctx, "SELECT RELEASE_LOCK('scrumboard_perf_records_migrate')")
	if _, err := r.DB.ExecContext(ctx, perfRecordsDDL); err != nil {
		return fmt.Errorf("create perf_records: %w", err)
	}
	return nil
}

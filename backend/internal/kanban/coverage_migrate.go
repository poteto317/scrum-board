package kanban

import (
	"context"
	"fmt"
)

// Keep in sync with database/init/001_schema.sql (coverage_records).
const coverageRecordsDDL = `CREATE TABLE IF NOT EXISTS coverage_records (
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
 project_id BIGINT NOT NULL,
 percent DECIMAL(4,1) NOT NULL,
 branch VARCHAR(200) NOT NULL,
 commit_sha VARCHAR(64) NOT NULL DEFAULT '',
 note VARCHAR(500) NOT NULL DEFAULT '',
 packages_json JSON NULL,
 created_by_user_id BIGINT NOT NULL,
 created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
 CONSTRAINT fk_coverage_records_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE,
 INDEX coverage_records_project_created (project_id, created_at DESC, id DESC)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`

// InitializeCoverageRecords creates coverage_records if missing and adds packages_json (additive; L-456).
func (r MySQLRepository) InitializeCoverageRecords(ctx context.Context) error {
	var locked int
	if err := r.DB.QueryRowContext(ctx, "SELECT GET_LOCK('scrumboard_coverage_records_migrate', 30)").Scan(&locked); err != nil {
		return err
	}
	if locked != 1 {
		return fmt.Errorf("coverage_records migrate lock busy")
	}
	defer r.DB.ExecContext(ctx, "SELECT RELEASE_LOCK('scrumboard_coverage_records_migrate')")
	if _, err := r.DB.ExecContext(ctx, coverageRecordsDDL); err != nil {
		return fmt.Errorf("create coverage_records: %w", err)
	}
	return r.migrateCoveragePackagesJSON(ctx)
}

func (r MySQLRepository) migrateCoveragePackagesJSON(ctx context.Context) error {
	var n int
	err := r.DB.QueryRowContext(ctx, `
SELECT COUNT(*) FROM information_schema.COLUMNS
WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'coverage_records' AND COLUMN_NAME = 'packages_json'`).Scan(&n)
	if err != nil {
		return fmt.Errorf("coverage_records packages_json column check: %w", err)
	}
	if n > 0 {
		return nil
	}
	if _, err = r.DB.ExecContext(ctx, `ALTER TABLE coverage_records ADD COLUMN packages_json JSON NULL`); err != nil {
		return fmt.Errorf("add coverage_records.packages_json: %w", err)
	}
	return nil
}

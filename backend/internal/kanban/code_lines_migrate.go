package kanban

import (
	"context"
	"fmt"
)

// Keep in sync with database/init/001_schema.sql (code_line_records).
const codeLineRecordsDDL = `CREATE TABLE IF NOT EXISTS code_line_records (
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
 project_id BIGINT NOT NULL,
 product_lines BIGINT NOT NULL,
 test_lines BIGINT NOT NULL,
 branch VARCHAR(200) NOT NULL,
 commit_sha VARCHAR(64) NOT NULL DEFAULT '',
 note VARCHAR(500) NOT NULL DEFAULT '',
 created_by_user_id BIGINT NOT NULL,
 created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
 CONSTRAINT fk_code_line_records_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE,
 INDEX code_line_records_project_created (project_id, created_at DESC, id DESC)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`

// InitializeCodeLineRecords creates code_line_records if missing.
func (r MySQLRepository) InitializeCodeLineRecords(ctx context.Context) error {
	if _, err := r.DB.ExecContext(ctx, codeLineRecordsDDL); err != nil {
		return fmt.Errorf("create code_line_records: %w", err)
	}
	return nil
}

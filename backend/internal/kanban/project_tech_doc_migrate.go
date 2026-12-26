package kanban

import (
	"context"
	"fmt"
)

// Keep in sync with database/init/001_schema.sql (project_tech_docs).
const projectTechDocsDDL = `CREATE TABLE IF NOT EXISTS project_tech_docs (
 project_id BIGINT NOT NULL PRIMARY KEY,
 tech_stack MEDIUMTEXT NOT NULL,
 infrastructure MEDIUMTEXT NOT NULL,
 environments MEDIUMTEXT NOT NULL,
 notes MEDIUMTEXT NOT NULL,
 version BIGINT NOT NULL,
 updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
 CONSTRAINT fk_project_tech_docs_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`

// InitializeProjectTechDocs creates the table when missing (idempotent). It must run after InitializeProjects.
func (r MySQLRepository) InitializeProjectTechDocs(ctx context.Context) error {
	if _, err := r.DB.ExecContext(ctx, projectTechDocsDDL); err != nil {
		return fmt.Errorf("create project_tech_docs: %w", err)
	}
	return nil
}

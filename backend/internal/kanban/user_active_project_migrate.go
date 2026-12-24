package kanban

import (
	"context"
	"fmt"
)

// Keep in sync with database/init/001_schema.sql (user_active_projects).
const userActiveProjectsDDL = `CREATE TABLE IF NOT EXISTS user_active_projects (
 user_id BIGINT NOT NULL PRIMARY KEY,
 project_id BIGINT NOT NULL,
 CONSTRAINT fk_user_active_projects_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
 CONSTRAINT fk_user_active_projects_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`

func (r MySQLRepository) InitializeUserActiveProjects(ctx context.Context) error {
	if _, err := r.DB.ExecContext(ctx, userActiveProjectsDDL); err != nil {
		return fmt.Errorf("create user_active_projects: %w", err)
	}
	return nil
}

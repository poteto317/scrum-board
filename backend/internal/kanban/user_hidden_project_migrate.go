package kanban

import (
	"context"
	"fmt"
)

// Keep in sync with database/init/001_schema.sql (user_hidden_projects).
const userHiddenProjectsDDL = `CREATE TABLE IF NOT EXISTS user_hidden_projects (
 user_id BIGINT NOT NULL,
 project_id BIGINT NOT NULL,
 PRIMARY KEY (user_id, project_id),
 INDEX user_hidden_projects_project_id (project_id),
 CONSTRAINT fk_user_hidden_projects_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
 CONSTRAINT fk_user_hidden_projects_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`

func (r MySQLRepository) InitializeUserHiddenProjects(ctx context.Context) error {
	if _, err := r.DB.ExecContext(ctx, userHiddenProjectsDDL); err != nil {
		return fmt.Errorf("create user_hidden_projects: %w", err)
	}
	return nil
}

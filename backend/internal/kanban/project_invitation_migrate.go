package kanban

import (
	"context"
	"fmt"
)

// Keep in sync with database/init/001_schema.sql (project_invitations). login_name has the collation of
// users.login_name, so that names which differ only in case are one invitation.
const projectInvitationsDDL = `CREATE TABLE IF NOT EXISTS project_invitations (
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
 project_id BIGINT NOT NULL,
 login_name VARCHAR(80) NOT NULL,
 user_id BIGINT NULL,
 invited_by_user_id BIGINT NOT NULL,
 created_at DATETIME(6) NOT NULL,
 declined_at DATETIME(6) NULL,
 UNIQUE KEY uq_project_invitations_login (project_id, login_name),
 INDEX project_invitations_user_id (user_id),
 INDEX project_invitations_invited_by (invited_by_user_id),
 CONSTRAINT fk_project_invitations_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE,
 CONSTRAINT fk_project_invitations_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE SET NULL,
 CONSTRAINT fk_project_invitations_invited_by FOREIGN KEY (invited_by_user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`

// InitializeProjectInvitations creates the table when missing (idempotent). It must run after
// InitializeProjects and InitializeUsers.
func (r MySQLRepository) InitializeProjectInvitations(ctx context.Context) error {
	if _, err := r.DB.ExecContext(ctx, projectInvitationsDDL); err != nil {
		return fmt.Errorf("create project_invitations: %w", err)
	}
	return nil
}

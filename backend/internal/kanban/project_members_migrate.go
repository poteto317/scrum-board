package kanban

import (
	"context"
	"fmt"
)

// Keep in sync with database/init/001_schema.sql (project_members).
const projectMembersDDL = `CREATE TABLE IF NOT EXISTS project_members (
 project_id BIGINT NOT NULL,
 user_id BIGINT NOT NULL,
 created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
 PRIMARY KEY (project_id, user_id),
 INDEX project_members_user_id (user_id),
 CONSTRAINT fk_project_members_project FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE,
 CONSTRAINT fk_project_members_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci`

const projectMembersMigrateLock = "scrumboard_project_members_migrate"

// InitializeProjectMembers adds projects.created_by_user_id and project_members. It must run after
// InitializeProjects and InitializeUsers. Existing projects keep a NULL creator: nobody recorded it.
//
// The checks and the DDL are separate statements, so a named lock keeps two instances that start
// together from both adding the column. The lock belongs to its connection: it is taken and
// released on conn, while the DDL runs on the pool. It also fills project_members the first time.
func (r MySQLRepository) InitializeProjectMembers(ctx context.Context) error {
	conn, err := r.DB.Conn(ctx)
	if err != nil {
		return fmt.Errorf("project_members connection: %w", err)
	}
	defer conn.Close()
	release, err := acquireNamedLock(ctx, conn, projectMembersMigrateLock, migrateLockWaitSeconds)
	if err != nil {
		return fmt.Errorf("project_members migrate lock: %w", err)
	}
	defer release()
	if _, err := r.addColumnIfMissing(ctx, "projects", "created_by_user_id",
		"ALTER TABLE projects ADD COLUMN created_by_user_id BIGINT NULL"); err != nil {
		return err
	}
	// Checked apart from the column: a start that stopped between the two still gets the constraint.
	exists, err := r.foreignKeyExists(ctx, "projects", "fk_projects_created_by")
	if err != nil {
		return fmt.Errorf("check fk_projects_created_by: %w", err)
	}
	if !exists {
		if _, err := r.DB.ExecContext(ctx, `ALTER TABLE projects
 ADD CONSTRAINT fk_projects_created_by FOREIGN KEY (created_by_user_id) REFERENCES users(id) ON DELETE SET NULL`); err != nil {
			return fmt.Errorf("add fk_projects_created_by: %w", err)
		}
	}
	if _, err := r.DB.ExecContext(ctx, projectMembersDDL); err != nil {
		return fmt.Errorf("create project_members: %w", err)
	}
	return r.seedProjectMembers(ctx)
}

const settingKeyProjectMembersSeeded = "project_members_seeded"

// seedProjectMembers makes everyone who exists a member of every project that exists, once: before
// membership was enforced everyone could use every project. The marker commits together with the
// rows, so a start that stops halfway does it again, and users who come later are never added.
func (r MySQLRepository) seedProjectMembers(ctx context.Context) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("seed project_members: %w", err)
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT IGNORE INTO board_settings(setting_key, setting_value) VALUES(?, '1')`, settingKeyProjectMembersSeeded)
	if err != nil {
		return fmt.Errorf("mark project_members as seeded: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT IGNORE INTO project_members(project_id, user_id) SELECT p.id, u.id FROM projects p CROSS JOIN users u`); err != nil {
		return fmt.Errorf("seed project_members: %w", err)
	}
	return tx.Commit()
}

package kanban

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/go-sql-driver/mysql"
)

// withProjectAccess returns u with what decides the projects u may use: the ones u is a member of, or for an
// admin the ones of trials, which are left out.
func (r MySQLRepository) withProjectAccess(ctx context.Context, u User) (User, error) {
	var err error
	if u.Role == RoleAdmin {
		u.trialProjects, err = r.projectSet(ctx, trialProjectsSQL)
	} else {
		u.memberOf.ids, err = r.projectSet(ctx, `SELECT project_id FROM project_members WHERE user_id=?`, u.ID)
	}
	if err != nil {
		return User{}, fmt.Errorf("read projects of user %d: %w", u.ID, err)
	}
	return u, nil
}

func (r MySQLRepository) projectSet(ctx context.Context, query string, args ...any) (map[int64]struct{}, error) {
	ids, err := queryIDs(ctx, r.DB, query, args...)
	return someProjects(ids).ids, err
}

func (r MySQLRepository) ListProjectMembers(ctx context.Context, projectID int64) ([]User, error) {
	return r.queryUsers(ctx, `
SELECT `+userSelectColsAliased("u")+`
  FROM project_members m JOIN users u ON u.id = m.user_id
 WHERE m.project_id = ? ORDER BY u.id`, projectID)
}

func (r MySQLRepository) ListCoMembers(ctx context.Context, userID int64) ([]User, error) {
	return r.queryUsers(ctx, `
SELECT `+userSelectColsAliased("u")+`
  FROM users u
 WHERE u.id <> ? AND EXISTS (
       SELECT 1 FROM project_members mine JOIN project_members theirs ON theirs.project_id = mine.project_id
        WHERE mine.user_id = ? AND theirs.user_id = u.id)
 ORDER BY u.id`, userID, userID)
}

// lockProject takes the row of the project. Whatever changes the members or the invitations of a project
// takes it first, and not only FOR SHARE: two of them in one project would lock its invitations in
// opposite orders and deadlock.
func lockProject(ctx context.Context, tx *sql.Tx, projectID int64) error {
	var id int64
	return dbError(tx.QueryRowContext(ctx, `SELECT id FROM projects WHERE id=? FOR UPDATE`, projectID).Scan(&id))
}

func (r MySQLRepository) AddProjectMember(ctx context.Context, projectID, userID int64) (bool, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if err := lockProject(ctx, tx, projectID); err != nil {
		return false, err
	}
	if err := notTrialUser(ctx, tx, userID); err != nil {
		return false, err
	}
	added, err := insertProjectMember(ctx, tx, projectID, userID)
	if err != nil {
		return false, err
	}
	if err := deleteInvitationsOf(ctx, tx, projectID, userID); err != nil {
		return false, err
	}
	return added, tx.Commit()
}

// insertProjectMember returns false when the user already was a member. The caller holds lockProject.
func insertProjectMember(ctx context.Context, tx *sql.Tx, projectID, userID int64) (bool, error) {
	// Not INSERT IGNORE: it would also hide a user that is gone.
	res, err := tx.ExecContext(ctx, `
INSERT INTO project_members(project_id, user_id) VALUES(?, ?)
ON DUPLICATE KEY UPDATE user_id=project_members.user_id`, projectID, userID)
	var m *mysql.MySQLError
	if errors.As(err, &m) && m.Number == 1452 {
		return false, ErrNotFound
	}
	if err != nil {
		return false, fmt.Errorf("add user %d to project %d: %w", userID, projectID, err)
	}
	n, err := res.RowsAffected()
	if err != nil || n == 0 {
		return false, err
	}
	// Hidden before leaving: without this the project just joined would not be in the menu.
	return true, showProject(ctx, tx, projectID, userID)
}

func (r MySQLRepository) RemoveProjectMember(ctx context.Context, projectID, userID int64) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := lockProject(ctx, tx, projectID); err != nil {
		return err
	}
	if err := deleteInvitationsOf(ctx, tx, projectID, userID); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM project_members WHERE project_id=? AND user_id=?`, projectID, userID)
	if err != nil {
		return fmt.Errorf("remove user %d from project %d: %w", userID, projectID, err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	return tx.Commit()
}

package kanban

import (
	"context"
	"errors"
	"fmt"

	"github.com/go-sql-driver/mysql"
)

// ListHiddenProjectIDs returns the projects the user of ctx took out of the project menu, by id.
// It may name projects the user can no longer use.
func (r MySQLRepository) ListHiddenProjectIDs(ctx context.Context) ([]int64, error) {
	user, ok := CurrentUser(ctx)
	if !ok {
		return nil, nil
	}
	ids, err := queryIDs(ctx, r.DB, `SELECT project_id FROM user_hidden_projects WHERE user_id=? ORDER BY project_id`, user.ID)
	if err != nil {
		return nil, fmt.Errorf("list hidden projects of user %d: %w", user.ID, err)
	}
	return ids, nil
}

// SetProjectHidden takes the project out of the project menu of the user of ctx, or puts it back.
func (r MySQLRepository) SetProjectHidden(ctx context.Context, projectID int64, hidden bool) error {
	user, ok := CurrentUser(ctx)
	if !ok {
		return errViewSettingsUser
	}
	exists, err := r.ProjectExists(ctx, projectID)
	if err != nil {
		return err
	}
	if !exists {
		return ErrNotFound
	}
	if !hidden {
		return showProject(ctx, r.DB, projectID, user.ID)
	}
	_, err = r.DB.ExecContext(ctx, `
INSERT INTO user_hidden_projects(user_id, project_id) VALUES(?, ?)
ON DUPLICATE KEY UPDATE project_id=VALUES(project_id)`, user.ID, projectID)
	var m *mysql.MySQLError
	if errors.As(err, &m) && m.Number == 1452 {
		return ErrNotFound // the project was deleted after the check
	}
	if err != nil {
		return fmt.Errorf("hide project %d from user %d: %w", projectID, user.ID, err)
	}
	return nil
}

func showProject(ctx context.Context, e sqlExecer, projectID, userID int64) error {
	if _, err := e.ExecContext(ctx, `DELETE FROM user_hidden_projects WHERE user_id=? AND project_id=?`, userID, projectID); err != nil {
		return fmt.Errorf("show project %d to user %d: %w", projectID, userID, err)
	}
	return nil
}

package kanban

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
)

// loadUserBoardSettings is loadBoardSettings with ActiveProjectID set to the project the user of
// ctx chose. The shared value stays for a user who never chose one, and when ctx has no user.
func loadUserBoardSettings(ctx context.Context, q settingsQuery) (BoardSettings, error) {
	settings, err := loadBoardSettings(ctx, q)
	if err != nil {
		return BoardSettings{}, err
	}
	user, ok := CurrentUser(ctx)
	if !ok {
		return settings, nil
	}
	err = q.QueryRowContext(ctx, `SELECT project_id FROM user_active_projects WHERE user_id=?`, user.ID).Scan(&settings.ActiveProjectID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return BoardSettings{}, fmt.Errorf("read active project of user %d: %w", user.ID, err)
	}
	return settings, nil
}

// saveActiveProject stores the choice of the user of ctx, or the shared value when ctx has no user.
func saveActiveProject(ctx context.Context, tx *sql.Tx, projectID int64) error {
	user, ok := CurrentUser(ctx)
	if !ok {
		return upsertBoardSetting(ctx, tx, settingKeyActiveProjectID, strconv.FormatInt(projectID, 10))
	}
	_, err := tx.ExecContext(ctx, `
INSERT INTO user_active_projects(user_id, project_id) VALUES(?, ?)
ON DUPLICATE KEY UPDATE project_id=VALUES(project_id)`, user.ID, projectID)
	return err
}

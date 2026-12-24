package kanban

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// PurgeTrials deletes each trial in a transaction of its own.
func (r MySQLRepository) PurgeTrials(ctx context.Context, endedBy *time.Time, max int) (int64, error) {
	ended, args := trialEndedSQL(endedBy)
	query := `SELECT user_id FROM trial_users WHERE ` + ended + ` ORDER BY expires_at, user_id`
	if max > 0 {
		query, args = query+` LIMIT ?`, append(args, max)
	}
	ids, err := queryIDs(ctx, r.DB, query, args...)
	if err != nil {
		return 0, err
	}
	var purged int64
	var failures []error
	for _, id := range ids {
		switch deleted, err := r.purgeTrial(ctx, id, endedBy); {
		case err != nil:
			failures = append(failures, fmt.Errorf("purge trial of user %d: %w", id, err))
		case deleted:
			purged++
		}
	}
	return purged, errors.Join(failures...)
}

// trialEndedSQL is the condition on trial_users for the trials that ended by endedBy (nil: all).
func trialEndedSQL(endedBy *time.Time) (string, []any) {
	if endedBy == nil {
		return "TRUE", nil
	}
	return "expires_at <= ?", []any{endedBy.UTC()}
}

// purgeTrial deletes the account, the projects it created and everything in them. Whether the account is
// a trial that ended is checked in the same transaction. It is false when there is no such trial (any more).
func (r MySQLRepository) purgeTrial(ctx context.Context, userID int64, endedBy *time.Time) (bool, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	// Columns first, as every writer that needs them and other rows.
	if _, err := lockColumnRows(ctx, tx); err != nil {
		return false, err
	}
	ended, args := trialEndedSQL(endedBy)
	var id int64
	err = tx.QueryRowContext(ctx, `SELECT user_id FROM trial_users WHERE user_id = ? AND `+ended+` FOR UPDATE`, append([]any{userID}, args...)...).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	projects, err := queryIDs(ctx, tx, `SELECT id FROM projects WHERE created_by_user_id = ? ORDER BY id FOR UPDATE`, id)
	if err != nil {
		return false, err
	}
	for _, project := range projects {
		if err := deleteProjectWithItemsTx(ctx, tx, project); err != nil {
			return false, fmt.Errorf("project %d: %w", project, err)
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

// deleteProjectWithItemsTx deletes a project whatever is in it. The caller holds the columns.
func deleteProjectWithItemsTx(ctx context.Context, tx *sql.Tx, id int64) error {
	// The roadmap refers to the items, and sprints to the weekly rules.
	if err := deleteRoadmapForProjectTx(ctx, tx, id); err != nil {
		return err
	}
	for _, table := range []string{"items", "sprints", "sprint_weekly_rules"} {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE project_id = ?`, id); err != nil {
			return fmt.Errorf("%s: %w", table, err)
		}
	}
	return deleteProjectRowsTx(ctx, tx, id)
}

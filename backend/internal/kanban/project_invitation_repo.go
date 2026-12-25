package kanban

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// invitedUserSQL selects the user an invitation for a login name is for: NULL when nobody has the name,
// and for a trial, which nobody can invite.
var invitedUserSQL = `(SELECT u.id FROM users u WHERE u.login_name=? AND NOT ` + trialUserSQL("u.id") + `)`

// InviteToProject runs the same statements whether or not anyone has the login name, so that neither the
// answer nor the time it takes tells.
//
// READ COMMITTED: with the default the DELETE would also lock the gap in the index where the invitations
// of other projects go, and two projects inviting at the same time would deadlock.
func (r MySQLRepository) InviteToProject(ctx context.Context, projectID, inviterID int64, loginName string, now time.Time) (ProjectInvitation, bool, error) {
	fail := func(err error) (ProjectInvitation, bool, error) { return ProjectInvitation{}, false, err }
	tx, err := r.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return fail(err)
	}
	defer tx.Rollback()
	if err := lockProject(ctx, tx, projectID); err != nil {
		return fail(err)
	}
	var member bool
	if err := tx.QueryRowContext(ctx, `
SELECT EXISTS(SELECT 1 FROM project_members m JOIN users u ON u.id=m.user_id WHERE m.project_id=? AND u.login_name=?)`,
		projectID, loginName).Scan(&member); err != nil {
		return fail(err)
	}
	if member {
		return fail(ErrAlreadyMember)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM project_invitations WHERE project_id=? AND created_at<=?`, projectID, invitationStart(now)); err != nil {
		return fail(fmt.Errorf("delete old invitations of project %d: %w", projectID, err))
	}
	id, created, err := saveInvitation(ctx, tx, projectID, inviterID, loginName, now)
	if err != nil {
		return fail(err)
	}
	inv, err := scanProjectInvitation(tx.QueryRowContext(ctx, projectInvitationSelect+` WHERE id=?`, id))
	if err != nil {
		return fail(err)
	}
	return inv, created, tx.Commit()
}

// saveInvitation adds an invitation, or renews the one the project already has for the name. Renewing keeps
// the time it ends, and a declined one stays declined. Someone who took the name after the first invitation is
// invited only now, when a person asked for it again.
func saveInvitation(ctx context.Context, tx *sql.Tx, projectID, inviterID int64, loginName string, now time.Time) (id int64, created bool, err error) {
	err = tx.QueryRowContext(ctx, `SELECT id FROM project_invitations WHERE project_id=? AND login_name=?`, projectID, loginName).Scan(&id)
	if err == nil {
		_, err = tx.ExecContext(ctx, `
UPDATE project_invitations SET user_id=COALESCE(user_id, `+invitedUserSQL+`), invited_by_user_id=?
 WHERE id=?`, loginName, inviterID, id)
		return id, false, err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, false, err
	}
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM project_invitations WHERE project_id=?`, projectID).Scan(&n); err != nil {
		return 0, false, err
	}
	if n >= maxProjectInvitations {
		return 0, false, ErrInvitationLimit
	}
	res, err := tx.ExecContext(ctx, `
INSERT INTO project_invitations(project_id, login_name, user_id, invited_by_user_id, created_at) VALUES(?, ?, `+invitedUserSQL+`, ?, ?)`,
		projectID, loginName, loginName, inviterID, now.UTC())
	if err != nil {
		return 0, false, fmt.Errorf("invite to project %d: %w", projectID, err)
	}
	id, err = res.LastInsertId()
	return id, true, err
}

const projectInvitationSelect = `SELECT id, login_name, COALESCE(user_id, 0), created_at FROM project_invitations`

func scanProjectInvitation(s scanner) (ProjectInvitation, error) {
	var inv ProjectInvitation
	var createdAt time.Time
	err := s.Scan(&inv.ID, &inv.LoginName, &inv.userID, &createdAt)
	inv.ExpiresAt = invitationEnd(createdAt)
	return inv, err
}

func (r MySQLRepository) ListProjectInvitations(ctx context.Context, projectID int64, now time.Time) ([]ProjectInvitation, error) {
	rows, err := r.DB.QueryContext(ctx, projectInvitationSelect+` WHERE project_id=? AND created_at>? ORDER BY id`, projectID, invitationStart(now))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []ProjectInvitation{}
	for rows.Next() {
		inv, err := scanProjectInvitation(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, inv)
	}
	return list, rows.Err()
}

func (r MySQLRepository) CancelProjectInvitation(ctx context.Context, projectID, id int64) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := lockProject(ctx, tx, projectID); err != nil {
		return err
	}
	// The ids count over all projects: without the project it could be the invitation of another one.
	res, err := tx.ExecContext(ctx, `DELETE FROM project_invitations WHERE id=? AND project_id=?`, id, projectID)
	if err != nil {
		return fmt.Errorf("cancel invitation %d: %w", id, err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	return tx.Commit()
}

// openInvitationsSQL is FROM and WHERE of the invitations a user can answer. It takes the user and
// invitationStart. The inviter must still be allowed to invite, as canManageProject decides it: disabling
// someone also stops the invitations they sent.
const openInvitationsSQL = `
  FROM project_invitations i
  JOIN projects p ON p.id = i.project_id
  JOIN users inviter ON inviter.id = i.invited_by_user_id
 WHERE i.user_id = ? AND i.created_at > ? AND i.declined_at IS NULL
   AND inviter.disabled = 0 AND (inviter.role = '` + RoleAdmin + `' OR p.created_by_user_id = inviter.id)`

func (r MySQLRepository) ListReceivedInvitations(ctx context.Context, userID int64, now time.Time) ([]ReceivedInvitation, error) {
	rows, err := r.DB.QueryContext(ctx, `SELECT i.id, p.name, inviter.login_name, inviter.display_name, i.created_at`+openInvitationsSQL+` ORDER BY i.id`,
		userID, invitationStart(now))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []ReceivedInvitation{}
	for rows.Next() {
		var inv ReceivedInvitation
		var createdAt time.Time
		if err := rows.Scan(&inv.ID, &inv.ProjectName, &inv.InvitedBy.LoginName, &inv.InvitedBy.DisplayName, &createdAt); err != nil {
			return nil, err
		}
		inv.ExpiresAt = invitationEnd(createdAt)
		list = append(list, inv)
	}
	return list, rows.Err()
}

func (r MySQLRepository) AcceptInvitation(ctx context.Context, id, userID int64, now time.Time) (int64, error) {
	return r.answerInvitation(ctx, id, userID, now, func(tx *sql.Tx, projectID int64) error {
		if _, err := insertProjectMember(ctx, tx, projectID, userID); err != nil {
			return err
		}
		return deleteInvitationsOf(ctx, tx, projectID, userID)
	})
}

func (r MySQLRepository) DeclineInvitation(ctx context.Context, id, userID int64, now time.Time) (int64, error) {
	return r.answerInvitation(ctx, id, userID, now, func(tx *sql.Tx, _ int64) error {
		_, err := tx.ExecContext(ctx, `UPDATE project_invitations SET declined_at=? WHERE id=?`, now.UTC(), id)
		return err
	})
}

// answerInvitation runs answer on an invitation the user can answer, and returns its project.
func (r MySQLRepository) answerInvitation(ctx context.Context, id, userID int64, now time.Time, answer func(tx *sql.Tx, projectID int64) error) (int64, error) {
	// Which project to lock. Everything else is checked again under the lock.
	var projectID int64
	if err := r.DB.QueryRowContext(ctx, `SELECT project_id FROM project_invitations WHERE id=? AND user_id=?`, id, userID).Scan(&projectID); err != nil {
		return 0, dbError(err)
	}
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if err := lockProject(ctx, tx, projectID); err != nil {
		return 0, err
	}
	var open int64
	if err := tx.QueryRowContext(ctx, `SELECT i.id`+openInvitationsSQL+` AND i.id = ? FOR UPDATE OF i`,
		userID, invitationStart(now), id).Scan(&open); err != nil {
		return 0, dbError(err)
	}
	if err := answer(tx, projectID); err != nil {
		return 0, fmt.Errorf("answer invitation %d: %w", id, err)
	}
	return projectID, tx.Commit()
}

// deleteInvitationsOf deletes the invitation of the user to the project, also one made before anyone had
// the name. A login name never changes, so it finds both. Left behind, it would let someone who was removed come back. The caller holds lockProject.
func deleteInvitationsOf(ctx context.Context, tx *sql.Tx, projectID, userID int64) error {
	if _, err := tx.ExecContext(ctx, `
DELETE i FROM project_invitations i JOIN users u ON u.id = ?
 WHERE i.project_id = ? AND i.login_name = u.login_name`, userID, projectID); err != nil {
		return fmt.Errorf("delete invitations of user %d to project %d: %w", userID, projectID, err)
	}
	return nil
}

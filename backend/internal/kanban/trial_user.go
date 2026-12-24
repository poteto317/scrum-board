package kanban

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"time"
)

const (
	trialLifetime        = 24 * time.Hour
	trialsPerNetwork     = 5   // in accountQuotaWindow; the total is TrialConfig.PerDay
	trialWriteLimit      = 500 // requests that change something, in one trial
	trialLoginPrefix     = "trial-"
	trialDisplayName     = "お試し"
	trialPasswordHash    = "!" // not a bcrypt hash: no password matches it
	trialLockName        = "scrum_board_trial"
	trialLockWaitSeconds = 5
)

var (
	ErrTrialNetworkLimit = errors.New("trial network limit")
	ErrTrialDailyLimit   = errors.New("trial daily limit")
	ErrTrialBusy         = errors.New("trial busy")
	ErrTrialWriteLimit   = errors.New("trial write limit")
)

var trialLedger = accountLedger{table: "trial_users", networkLimit: ErrTrialNetworkLimit, dailyLimit: ErrTrialDailyLimit}

// Trial marks the temporary account of someone who tries the app without signing up.
type Trial struct {
	StartedAt time.Time
	EndsAt    time.Time
}

func newTrial(now time.Time) Trial {
	start := now.UTC().Truncate(time.Second) // the page is told the end in whole seconds
	return Trial{StartedAt: start, EndsAt: start.Add(trialLifetime)}
}

func newTrialUser() (UserCreateInput, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return UserCreateInput{}, err
	}
	return UserCreateInput{LoginName: trialLoginPrefix + hex.EncodeToString(b[:]), DisplayName: trialDisplayName, Role: RoleMember}, nil
}

// StartTrial creates a temporary account. It counts inside a named lock, as the instances share the quota.
func (r MySQLRepository) StartTrial(ctx context.Context, ipBucket string, quota AccountQuota, now time.Time) (User, error) {
	in, err := newTrialUser()
	if err != nil {
		return User{}, err
	}
	trial, since := newTrial(now), accountQuotaStart(now)
	var user User
	err = withNamedLockTx(ctx, r.DB, trialLockName, trialLockWaitSeconds, func(tx *sql.Tx) error {
		if err := trialLedger.forgetNetworks(ctx, tx, since); err != nil {
			return err
		}
		if err := trialLedger.check(ctx, tx, ipBucket, quota, since); err != nil {
			return err
		}
		id, err := insertUser(ctx, tx, in, trialPasswordHash)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO trial_users (user_id, ip_bucket, created_at, expires_at) VALUES (?, ?, ?, ?)`,
			id, ipBucket, trial.StartedAt, trial.EndsAt); err != nil {
			return err
		}
		user, err = scanUser(tx.QueryRowContext(ctx, `SELECT `+userSelectCols+` FROM users WHERE id = ?`, id))
		return err
	})
	if errors.Is(err, errNamedLockBusy) {
		return User{}, ErrTrialBusy
	}
	if err != nil {
		return User{}, err
	}
	user.Trial = &trial
	return user, nil
}

// CountTrialWrite counts one request that changes something, or returns ErrTrialWriteLimit. The check
// and the count are one statement, so concurrent requests cannot exceed the limit.
func (r MySQLRepository) CountTrialWrite(ctx context.Context, userID int64) error {
	res, err := r.DB.ExecContext(ctx, `UPDATE trial_users SET writes = writes + 1 WHERE user_id = ? AND writes < ?`, userID, trialWriteLimit)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 1 {
		return err
	}
	return ErrTrialWriteLimit
}

// trialUserSQL is the condition that the user in column has a trial. On the created_by_user_id of a project
// it finds the projects of trials.
func trialUserSQL(column string) string {
	return "EXISTS (SELECT 1 FROM trial_users trial WHERE trial.user_id = " + column + ")"
}

// trialProjectsSQL selects the ids of the projects of trials.
var trialProjectsSQL = `SELECT p.id FROM projects p WHERE ` + trialUserSQL("p.created_by_user_id")

// notTrialUser returns ErrNotFound for a trial account: to everyone else there is no such user.
func notTrialUser(ctx context.Context, q backlogRowQuerier, userID int64) error {
	var trial bool
	if err := q.QueryRowContext(ctx, `SELECT `+trialUserSQL("?"), userID).Scan(&trial); err != nil {
		return err
	}
	if trial {
		return ErrNotFound
	}
	return nil
}

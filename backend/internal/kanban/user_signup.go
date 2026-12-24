package kanban

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

const (
	signUpWindow          = 24 * time.Hour
	signUpsPerNetwork     = 5 // in signUpWindow; the total is SignUpConfig.PerDay
	signUpLockName        = "scrum_board_signup"
	signUpLockWaitSeconds = 5
)

var (
	ErrSignUpNetworkLimit = errors.New("sign-up network limit")
	ErrSignUpDailyLimit   = errors.New("sign-up daily limit")
	ErrSignUpBusy         = errors.New("sign-up busy")
)

// SignUpQuota limits the accounts people create for themselves in any 24 hours.
type SignUpQuota struct {
	PerNetwork int
	PerDay     int
}

// check answers whether one more account fits, given how many there are.
func (q SignUpQuota) check(fromNetwork, total int) error {
	switch {
	case fromNetwork >= q.PerNetwork:
		return ErrSignUpNetworkLimit
	case total >= q.PerDay:
		return ErrSignUpDailyLimit
	}
	return nil
}

// signUpWindowStart is the time up to which sign-ups no longer count.
func signUpWindowStart(now time.Time) time.Time { return now.UTC().Add(-signUpWindow) }

// SignUpUser counts and compares names inside a named lock: the instances share the quota, and two
// people cannot take names that look alike at the same time.
func (r MySQLRepository) SignUpUser(ctx context.Context, in UserCreateInput, ipBucket string, quota SignUpQuota, now time.Time) (User, error) {
	since := signUpWindowStart(now)
	// Also before the lock: over the quota, nobody may make the server hash passwords.
	if err := checkSignUpQuota(ctx, r.DB, ipBucket, quota, since); err != nil {
		return User{}, err
	}
	if loginNameUnavailable(in.LoginName, nil) {
		return User{}, ErrLoginNameTaken
	}
	in.Role = RoleMember
	hash, err := HashPassword(in.Password)
	if err != nil {
		return User{}, err
	}
	// The transaction uses the connection of the lock: waiting for a second one could take them all.
	conn, err := r.DB.Conn(ctx)
	if err != nil {
		return User{}, err
	}
	defer conn.Close()
	release, err := acquireNamedLock(ctx, conn, signUpLockName, signUpLockWaitSeconds)
	if errors.Is(err, errNamedLockBusy) {
		return User{}, ErrSignUpBusy
	}
	if err != nil {
		return User{}, err
	}
	defer release()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback()
	if err := forgetOldSignUpNetworks(ctx, tx, since); err != nil {
		return User{}, err
	}
	if err := checkSignUpQuota(ctx, tx, ipBucket, quota, since); err != nil {
		return User{}, err
	}
	names, err := loginNames(ctx, tx)
	if err != nil {
		return User{}, err
	}
	if loginNameUnavailable(in.LoginName, names) {
		return User{}, ErrLoginNameTaken
	}
	id, err := insertUser(ctx, tx, in, hash)
	if err != nil {
		return User{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO user_signups (user_id, ip_bucket, created_at) VALUES (?, ?, ?)`, id, ipBucket, now.UTC()); err != nil {
		return User{}, err
	}
	user, err := scanUser(tx.QueryRowContext(ctx, `SELECT `+userSelectCols+` FROM users WHERE id = ?`, id))
	if err != nil {
		return User{}, err
	}
	if err := tx.Commit(); err != nil {
		return User{}, err
	}
	return user, nil
}

func checkSignUpQuota(ctx context.Context, q backlogRowQuerier, ipBucket string, quota SignUpQuota, since time.Time) error {
	var total, fromNetwork int
	if err := q.QueryRowContext(ctx, `
SELECT COUNT(*), COALESCE(SUM(ip_bucket = ?), 0) FROM user_signups WHERE created_at > ?`, ipBucket, since).Scan(&total, &fromNetwork); err != nil {
		return err
	}
	return quota.check(fromNetwork, total)
}

// forgetOldSignUpNetworks clears where people signed up from, once it no longer counts.
func forgetOldSignUpNetworks(ctx context.Context, e sqlExecer, since time.Time) error {
	_, err := e.ExecContext(ctx, `UPDATE user_signups SET ip_bucket = '' WHERE created_at <= ? AND ip_bucket <> ''`, since)
	return err
}

func loginNames(ctx context.Context, tx *sql.Tx) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT login_name FROM users`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, rows.Err()
}

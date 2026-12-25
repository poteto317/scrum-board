package kanban

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

const (
	signUpsPerNetwork     = 5 // in accountQuotaWindow; the total is SignUpConfig.PerDay
	signUpLockName        = "scrum_board_signup"
	signUpLockWaitSeconds = 5
)

var (
	ErrSignUpNetworkLimit = errors.New("sign-up network limit")
	ErrSignUpDailyLimit   = errors.New("sign-up daily limit")
	ErrSignUpBusy         = errors.New("sign-up busy")
)

var signUpLedger = accountLedger{table: "user_signups", networkLimit: ErrSignUpNetworkLimit, dailyLimit: ErrSignUpDailyLimit}

// SignUpUser counts and compares names inside a named lock: the instances share the quota, and two
// people cannot take names that look alike at the same time.
func (r MySQLRepository) SignUpUser(ctx context.Context, in UserCreateInput, ipBucket string, quota AccountQuota, now time.Time) (User, error) {
	since := accountQuotaStart(now)
	// Also before the lock: over the quota, nobody may make the server hash passwords.
	if err := signUpLedger.check(ctx, r.DB, ipBucket, quota, since); err != nil {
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
	var user User
	err = withNamedLockTx(ctx, r.DB, signUpLockName, signUpLockWaitSeconds, func(tx *sql.Tx) error {
		if err := signUpLedger.forgetNetworks(ctx, tx, since); err != nil {
			return err
		}
		if err := signUpLedger.check(ctx, tx, ipBucket, quota, since); err != nil {
			return err
		}
		names, err := loginNames(ctx, tx)
		if err != nil {
			return err
		}
		if loginNameUnavailable(in.LoginName, names) {
			return ErrLoginNameTaken
		}
		id, err := insertUser(ctx, tx, in, hash)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO user_signups (user_id, ip_bucket, created_at) VALUES (?, ?, ?)`, id, ipBucket, now.UTC()); err != nil {
			return err
		}
		user, err = scanUser(tx.QueryRowContext(ctx, `SELECT `+userSelectCols+` FROM users WHERE id = ?`, id))
		return err
	})
	if errors.Is(err, errNamedLockBusy) {
		return User{}, ErrSignUpBusy
	}
	if err != nil {
		return User{}, err
	}
	return user, nil
}

// SignedUpThemselves reports whether the user made the account in sign-up.
func (r MySQLRepository) SignedUpThemselves(ctx context.Context, userID int64) (bool, error) {
	var signedUp bool
	err := r.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM user_signups WHERE user_id = ?)`, userID).Scan(&signedUp)
	return signedUp, err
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

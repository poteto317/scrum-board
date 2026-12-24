package kanban

import (
	"context"
	"database/sql"
	"errors"

	"github.com/go-sql-driver/mysql"
)

// storedOAuthAccounts keeps the accounts of one provider in user_oauth_accounts.
type storedOAuthAccounts struct {
	repo     Repository
	provider string
}

func (a storedOAuthAccounts) linked(ctx context.Context, userID int64) (bool, error) {
	return a.repo.OAuthLinked(ctx, a.provider, userID)
}

func (a storedOAuthAccounts) link(ctx context.Context, userID int64, subject string) error {
	return a.repo.LinkOAuth(ctx, a.provider, userID, subject)
}

func (a storedOAuthAccounts) user(ctx context.Context, subject string) (User, error) {
	return a.repo.UserByOAuthSubject(ctx, a.provider, subject)
}

// validOAuthSubject matches the size of user_oauth_accounts.subject.
func validOAuthSubject(subject string) bool { return subject != "" && len(subject) <= 255 }

func (r MySQLRepository) OAuthLinked(ctx context.Context, provider string, userID int64) (bool, error) {
	var linked bool
	err := r.DB.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM user_oauth_accounts WHERE user_id = users.id AND provider = ?)
 FROM users WHERE id = ? AND disabled = 0`, provider, userID).Scan(&linked)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	return linked, err
}

func (r MySQLRepository) LinkOAuth(ctx context.Context, provider string, userID int64, subject string) error {
	if !validOAuthSubject(subject) {
		return ErrNotFound
	}
	res, err := r.DB.ExecContext(ctx, `INSERT INTO user_oauth_accounts (user_id, provider, subject)
 SELECT id, ?, ? FROM users WHERE id = ? AND disabled = 0 FOR SHARE`, provider, subject, userID)
	var duplicate *mysql.MySQLError
	if errors.As(err, &duplicate) && duplicate.Number == 1062 {
		return errOAuthLinkConflict
	}
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return ErrNotFound
	}
	return err
}

func (r MySQLRepository) UserByOAuthSubject(ctx context.Context, provider, subject string) (User, error) {
	u, err := scanUser(r.DB.QueryRowContext(ctx, `SELECT `+userSelectCols+`
 FROM users WHERE disabled = 0 AND id = (SELECT user_id FROM user_oauth_accounts WHERE provider = ? AND subject = ?)`, provider, subject))
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return u, err
}

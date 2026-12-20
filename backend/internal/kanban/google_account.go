package kanban

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/go-sql-driver/mysql"
)

var ErrGoogleLinkConflict = errors.New("Google account link conflict")

func validGoogleSubject(subject string) bool {
	return len(subject) <= 255 && strings.TrimSpace(subject) != ""
}

func (r MySQLRepository) GoogleLinked(ctx context.Context, id int64) (bool, error) {
	var linked bool
	err := r.DB.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM user_google_accounts WHERE user_id = users.id)
 FROM users WHERE id = ? AND disabled = 0`, id).Scan(&linked)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	return linked, err
}

func (r MySQLRepository) LinkGoogle(ctx context.Context, id int64, subject string) error {
	if !validGoogleSubject(subject) {
		return ErrNotFound
	}
	res, err := r.DB.ExecContext(ctx, `INSERT INTO user_google_accounts (user_id, subject)
 SELECT id, ? FROM users WHERE id = ? AND disabled = 0 FOR SHARE`, subject, id)
	var duplicate *mysql.MySQLError
	if errors.As(err, &duplicate) && duplicate.Number == 1062 {
		return ErrGoogleLinkConflict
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

func (r MySQLRepository) UserByGoogleSubject(ctx context.Context, subject string) (User, error) {
	if !validGoogleSubject(subject) {
		return User{}, ErrNotFound
	}
	u, err := scanUser(r.DB.QueryRowContext(ctx, `SELECT `+userSelectCols+`
 FROM users WHERE disabled = 0 AND id = (SELECT user_id FROM user_google_accounts WHERE subject = ?)`, subject))
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return u, err
}

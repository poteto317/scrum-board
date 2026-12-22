package kanban

import (
	"context"
	"database/sql"
	"errors"

	"github.com/go-sql-driver/mysql"
)

var ErrGitHubLinkConflict = errors.New("GitHub account link conflict")

func (r MySQLRepository) GitHubLinked(ctx context.Context, id int64) (bool, error) {
	var linked bool
	err := r.DB.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM user_github_accounts WHERE user_id = users.id)
 FROM users WHERE id = ? AND disabled = 0`, id).Scan(&linked)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	return linked, err
}

func (r MySQLRepository) LinkGitHub(ctx context.Context, id, githubID int64) error {
	if githubID <= 0 {
		return ErrNotFound
	}
	res, err := r.DB.ExecContext(ctx, `INSERT INTO user_github_accounts (user_id, github_id)
 SELECT id, ? FROM users WHERE id = ? AND disabled = 0 FOR SHARE`, githubID, id)
	var duplicate *mysql.MySQLError
	if errors.As(err, &duplicate) && duplicate.Number == 1062 {
		return ErrGitHubLinkConflict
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

func (r MySQLRepository) UserByGitHubID(ctx context.Context, githubID int64) (User, error) {
	u, err := scanUser(r.DB.QueryRowContext(ctx, `SELECT `+userSelectCols+`
 FROM users WHERE disabled = 0 AND id = (SELECT user_id FROM user_github_accounts WHERE github_id = ?)`, githubID))
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return u, err
}

package kanban

import (
	"context"
	"database/sql"
	"errors"
)

const (
	// maxAPIKeysPerPerson is how many keys that are not revoked someone who is not an admin may have, keys for all
	// projects and for one project together.
	maxAPIKeysPerPerson = 20
	// keptRevokedAPIKeys is how many revoked keys of a person stay in the table. Nothing reads them; issuing a key
	// deletes the older ones, so that issuing and revoking in turn does not fill the table.
	keptRevokedAPIKeys = 20
	// maxPrunedAPIKeys bounds the work of one request for someone who has many revoked keys from before the limit.
	maxPrunedAPIKeys = 100
)

var ErrAPIKeyLimit = errors.New("API key limit")

const msgAPIKeyLimit = "API キーは、1人20本までです。使っていないキーを失効してください。"

// checkAPIKeyRoom answers whether someone with that role and that many active keys may have one more.
func checkAPIKeyRoom(role string, active int) error {
	if role == RoleAdmin {
		return nil
	}
	return roomForOne(active, maxAPIKeysPerPerson, ErrAPIKeyLimit)
}

// lockAPIKeyRoom locks the users row, which keeps out the others that issue keys for the person, and returns
// ErrAPIKeyLimit when there is no room for one more. It must be the first statement of tx: a read without a lock
// before it would fix what tx sees, and the count would miss a key added during the wait. Users before
// user_api_keys is also the order of revokeCredentialsForUser.
func lockAPIKeyRoom(ctx context.Context, tx *sql.Tx, userID int64) error {
	var role string
	err := tx.QueryRowContext(ctx, `SELECT role FROM users WHERE id = ? FOR UPDATE`, userID).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	var active int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_api_keys WHERE user_id = ? AND revoked_at IS NULL`, userID).Scan(&active); err != nil {
		return err
	}
	return checkAPIKeyRoom(role, active)
}

// pruneRevokedAPIKeys deletes the revoked keys of the person but the newest keptRevokedAPIKeys. It deletes them one
// by one by primary key, to lock no rows of others: a condition on user_id locks the gaps of the index, and a list
// of many ids can make MySQL read, and lock, the whole table.
func pruneRevokedAPIKeys(ctx context.Context, tx *sql.Tx, userID int64) error {
	ids, err := queryIDs(ctx, tx, `
SELECT id FROM user_api_keys WHERE user_id = ? AND revoked_at IS NOT NULL
 ORDER BY revoked_at DESC, id DESC LIMIT ? OFFSET ?`, userID, maxPrunedAPIKeys, keptRevokedAPIKeys)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, `DELETE FROM user_api_keys WHERE id = ?`, id); err != nil {
			return err
		}
	}
	return nil
}

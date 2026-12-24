package kanban

import "context"

// AIDailyKind is what a daily AI use counts as. Each kind has its own limit.
type AIDailyKind string

const (
	AIDailyChat   AIDailyKind = "chat"   // a message to the project chat or the item chat
	AIDailyFormat AIDailyKind = "format" // proofreading, or filing an item with the AI
	aiTrial       AIDailyKind = "trial"  // any of them, in a trial; see aiAllowance
)

// The table keeps one row per user and kind, holding the uses of the last day the user used the AI.
// A day is a date in Asia/Tokyo written as 2006-01-02: the connection is in UTC, so a time.Time
// would become the day before.

// ReserveAIDailyUse counts one use on day and reports whether it is within limit (1 or more).
// The check and the count are one statement, so concurrent requests cannot exceed the limit.
func (r MySQLRepository) ReserveAIDailyUse(ctx context.Context, userID int64, kind AIDailyKind, day string, limit int) (bool, error) {
	ok, err := r.takeAIDailyUse(ctx, userID, kind, day, limit)
	if ok || err != nil {
		return ok, err
	}
	// Either the limit is reached or there is no row yet: make sure there is one and try once more.
	if _, err := r.DB.ExecContext(ctx, `INSERT INTO user_ai_daily_usage (user_id, kind, usage_date, used) VALUES (?, ?, ?, 0)
 ON DUPLICATE KEY UPDATE user_id = VALUES(user_id)`, userID, kind, day); err != nil {
		return false, err
	}
	return r.takeAIDailyUse(ctx, userID, kind, day, limit)
}

func (r MySQLRepository) takeAIDailyUse(ctx context.Context, userID int64, kind AIDailyKind, day string, limit int) (bool, error) {
	// MySQL assigns from left to right: used is decided by usage_date as it was before.
	// The date never goes back, so an instance whose clock is behind cannot restart the count.
	res, err := r.DB.ExecContext(ctx, `UPDATE user_ai_daily_usage
 SET used = IF(usage_date < ?, 1, used + 1), usage_date = GREATEST(usage_date, CAST(? AS DATE))
 WHERE user_id = ? AND kind = ? AND (usage_date < ? OR used < ?)`, day, day, userID, kind, day, limit)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// ReleaseAIDailyUse gives back a use reserved on day. It does nothing once another day has started.
func (r MySQLRepository) ReleaseAIDailyUse(ctx context.Context, userID int64, kind AIDailyKind, day string) error {
	_, err := r.DB.ExecContext(ctx, `UPDATE user_ai_daily_usage SET used = used - 1
 WHERE user_id = ? AND kind = ? AND usage_date = ? AND used > 0`, userID, kind, day)
	return err
}

// AIDailyUses is how many uses of each kind the user has on day, or on a later day that
// was already counted (an instance whose clock is behind sees the newer day). A kind without a use may be missing.
func (r MySQLRepository) AIDailyUses(ctx context.Context, userID int64, day string) (map[AIDailyKind]int, error) {
	rows, err := r.DB.QueryContext(ctx, `SELECT kind, used FROM user_ai_daily_usage WHERE user_id = ? AND usage_date >= ?`, userID, day)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	uses := map[AIDailyKind]int{}
	for rows.Next() {
		var kind AIDailyKind
		var used int
		if err := rows.Scan(&kind, &used); err != nil {
			return nil, err
		}
		uses[kind] = used
	}
	return uses, rows.Err()
}

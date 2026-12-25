package kanban

import "context"

// Sign-ups and trials (everyone an admin did not add) share one count of AI uses a day. It has a
// table of its own: the uses of a person go away with the person, and trials are deleted all the time.
// Days are written as in ai_daily_usage.go.

// ReserveSharedAIUse counts one use on day unless limit (1 or more) is reached, and returns how many
// that makes. The check and the count are one statement, so concurrent requests cannot exceed the limit.
func (r MySQLRepository) ReserveSharedAIUse(ctx context.Context, day string, limit int) (int, bool, error) {
	// used and usage_date work as in takeAIDailyUse; LAST_INSERT_ID(x) hands x back with the result.
	res, err := r.DB.ExecContext(ctx, `UPDATE ai_self_signup_usage
 SET used = LAST_INSERT_ID(IF(usage_date < ?, 1, used + 1)), usage_date = GREATEST(usage_date, CAST(? AS DATE))
 WHERE id = 1 AND (usage_date < ? OR used < ?)`, day, day, day, limit)
	if err != nil {
		return 0, false, err
	}
	n, err := res.RowsAffected()
	if err != nil || n == 0 {
		return 0, false, err
	}
	used, err := res.LastInsertId()
	return int(used), err == nil, err
}

// ReleaseSharedAIUse gives back a use reserved on day. It does nothing once another day has started.
func (r MySQLRepository) ReleaseSharedAIUse(ctx context.Context, day string) error {
	_, err := r.DB.ExecContext(ctx, `UPDATE ai_self_signup_usage SET used = used - 1 WHERE id = 1 AND usage_date = ? AND used > 0`, day)
	return err
}

// SharedAIUses is how many uses were counted on day, or on a later day that was already counted.
func (r MySQLRepository) SharedAIUses(ctx context.Context, day string) (int, error) {
	var used int
	err := r.DB.QueryRowContext(ctx, `SELECT IF(usage_date >= ?, used, 0) FROM ai_self_signup_usage WHERE id = 1`, day).Scan(&used)
	return used, err
}

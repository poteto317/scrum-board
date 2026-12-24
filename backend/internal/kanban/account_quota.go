package kanban

import (
	"context"
	"time"
)

// accountQuotaWindow is how long a new account counts against an AccountQuota.
const accountQuotaWindow = 24 * time.Hour

// AccountQuota limits the accounts people create for themselves in any 24 hours.
type AccountQuota struct {
	PerNetwork int
	PerDay     int
}

// accountQuotaStart is the time up to which new accounts no longer count.
func accountQuotaStart(now time.Time) time.Time { return now.UTC().Add(-accountQuotaWindow) }

// accountLedger is a table of accounts people created themselves. It has a row per account with
// ip_bucket (the network it came from) and created_at.
type accountLedger struct {
	table        string
	networkLimit error
	dailyLimit   error
}

// fits answers whether one more account fits the quota, given how many there are.
func (l accountLedger) fits(quota AccountQuota, fromNetwork, total int) error {
	switch {
	case fromNetwork >= quota.PerNetwork:
		return l.networkLimit
	case total >= quota.PerDay:
		return l.dailyLimit
	}
	return nil
}

func (l accountLedger) check(ctx context.Context, q backlogRowQuerier, ipBucket string, quota AccountQuota, since time.Time) error {
	var total, fromNetwork int
	if err := q.QueryRowContext(ctx, `
SELECT COUNT(*), COALESCE(SUM(ip_bucket = ?), 0) FROM `+l.table+` WHERE created_at > ?`, ipBucket, since).Scan(&total, &fromNetwork); err != nil {
		return err
	}
	return l.fits(quota, fromNetwork, total)
}

// forgetNetworks clears where the accounts came from, once it no longer counts.
func (l accountLedger) forgetNetworks(ctx context.Context, e sqlExecer, since time.Time) error {
	_, err := e.ExecContext(ctx, `UPDATE `+l.table+` SET ip_bucket = '' WHERE created_at <= ? AND ip_bucket <> ''`, since)
	return err
}

package kanban

import (
	"context"
	"slices"
	"time"
)

// ended mirrors the conditions in SQL (UserBySessionID, PurgeTrials), whose limits the MySQL tests check.
func (t Trial) ended(now time.Time) bool { return !t.EndsAt.After(now) }

type memoryTrial struct {
	ipBucket string
	writes   int
}

func (m *memoryRepo) madeByTrial(p Project) bool {
	return p.CreatedByUserID != nil && slices.ContainsFunc(m.users, func(u User) bool { return u.ID == *p.CreatedByUserID && u.Trial != nil })
}

func (m *memoryRepo) StartTrial(_ context.Context, ipBucket string, quota AccountQuota, now time.Time) (User, error) {
	m.memberIDs() // from now on it matters who is in which project
	total, fromNetwork := 0, 0
	for _, u := range m.users {
		if u.Trial != nil && u.Trial.StartedAt.After(accountQuotaStart(now)) {
			total++
			if m.trials[u.ID].ipBucket == ipBucket {
				fromNetwork++
			}
		}
	}
	if err := trialLedger.fits(quota, fromNetwork, total); err != nil {
		return User{}, err
	}
	in, err := newTrialUser()
	if err != nil {
		return User{}, err
	}
	trial := newTrial(now)
	u := User{
		ID: m.nextUserID, LoginName: in.LoginName, DisplayName: in.DisplayName, PasswordHash: trialPasswordHash, Role: in.Role,
		PasswordChangedAt: now, CreatedAt: now, UpdatedAt: now, Trial: &trial,
	}
	m.nextUserID++
	m.users = append(m.users, u)
	if m.trials == nil {
		m.trials = map[int64]*memoryTrial{}
	}
	m.trials[u.ID] = &memoryTrial{ipBucket: ipBucket}
	return u, nil
}

func (m *memoryRepo) CountTrialWrite(_ context.Context, userID int64) error {
	t := m.trials[userID]
	if t == nil || t.writes >= trialWriteLimit {
		return ErrTrialWriteLimit
	}
	t.writes++
	return nil
}

// PurgeTrials deletes only the accounts; what goes with them is tested with MySQL.
func (m *memoryRepo) PurgeTrials(_ context.Context, endedBy *time.Time, max int) (int64, error) {
	var n int64
	m.users = slices.DeleteFunc(m.users, func(u User) bool {
		if u.Trial == nil || (endedBy != nil && !u.Trial.ended(*endedBy)) || (max > 0 && n == int64(max)) {
			return false
		}
		n++
		return true
	})
	return n, nil
}

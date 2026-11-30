package kanban

import (
	"context"
	"time"
)

const DefaultPasswordMaxAgeDays = 90

// UserPasswordExpired reports whether maxAgeDays>0 and the password is older than that window.
func UserPasswordExpired(u User, maxAgeDays int, now time.Time) bool {
	if maxAgeDays <= 0 {
		return false
	}
	changed := u.PasswordChangedAt
	if changed.IsZero() {
		changed = u.CreatedAt
	}
	deadline := changed.UTC().Add(time.Duration(maxAgeDays) * 24 * time.Hour)
	return !now.UTC().Before(deadline)
}

func (u User) PublicWithPolicy(maxAgeDays int, now time.Time) UserPublic {
	pub := u.Public()
	pub.PasswordExpired = UserPasswordExpired(u, maxAgeDays, now)
	return pub
}

func (h handler) userPublic(ctx context.Context, u User) (UserPublic, error) {
	meta, err := h.repo.BoardMeta(ctx)
	if err != nil {
		return UserPublic{}, err
	}
	return u.PublicWithPolicy(meta.Settings.PasswordMaxAgeDays, time.Now().UTC()), nil
}

func (h handler) userPublics(ctx context.Context, users []User) ([]UserPublic, error) {
	meta, err := h.repo.BoardMeta(ctx)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	maxAge := meta.Settings.PasswordMaxAgeDays
	out := make([]UserPublic, 0, len(users))
	for _, u := range users {
		out = append(out, u.PublicWithPolicy(maxAge, now))
	}
	return out, nil
}
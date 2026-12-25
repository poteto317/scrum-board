package kanban

import (
	"errors"
	"time"
)

const (
	invitationTTL         = 14 * 24 * time.Hour
	maxProjectInvitations = 20 // that have not run out, in one project; declined ones count
)

var (
	ErrAlreadyMember   = errors.New("already a project member")
	ErrInvitationLimit = errors.New("project invitation limit")
)

// ProjectInvitation is an invitation as those who manage the project see it. Nothing in the JSON may
// tell whether anyone has the login name, or that the invitation was declined.
type ProjectInvitation struct {
	ID        int64     `json:"id"`
	LoginName string    `json:"loginName"` // as it was typed
	ExpiresAt time.Time `json:"expiresAt"`

	userID int64 // 0 when nobody has the name, or only a trial; only for the audit log
}

// ReceivedInvitation is an invitation as the invited person sees it.
type ReceivedInvitation struct {
	ID          int64     `json:"id"`
	ProjectName string    `json:"projectName"`
	InvitedBy   Inviter   `json:"invitedBy"`
	ExpiresAt   time.Time `json:"expiresAt"`
}

type Inviter struct {
	LoginName   string `json:"loginName"`
	DisplayName string `json:"displayName"`
}

// invitationStart is the time after which an invitation must have been made to count at now.
func invitationStart(now time.Time) time.Time { return now.UTC().Add(-invitationTTL) }

func invitationEnd(createdAt time.Time) time.Time { return createdAt.UTC().Add(invitationTTL) }

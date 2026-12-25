package kanban

import (
	"context"
	"slices"
	"strings"
	"time"
)

// memoryInvitation is a row of project_invitations.
type memoryInvitation struct {
	id, projectID, userID, inviterID int64
	loginName                        string
	createdAt                        time.Time
	declined                         bool
}

func (i memoryInvitation) view() ProjectInvitation {
	return ProjectInvitation{ID: i.id, LoginName: i.loginName, ExpiresAt: invitationEnd(i.createdAt), userID: i.userID}
}

func (m *memoryRepo) userWhere(f func(User) bool) (User, bool) {
	i := slices.IndexFunc(m.users, f)
	if i < 0 {
		return User{}, false
	}
	return m.users[i], true
}

func (m *memoryRepo) InviteToProject(_ context.Context, projectID, inviterID int64, loginName string, now time.Time) (ProjectInvitation, bool, error) {
	if !m.validProject(projectID) {
		return ProjectInvitation{}, false, ErrNotFound
	}
	invited, found := m.userWhere(func(u User) bool { return strings.EqualFold(u.LoginName, loginName) })
	if found && slices.Contains(m.memberIDs()[invited.ID], projectID) {
		return ProjectInvitation{}, false, ErrAlreadyMember
	}
	if invited.Trial != nil {
		invited = User{}
	}
	m.invitations = slices.DeleteFunc(m.invitations, func(i memoryInvitation) bool {
		return i.projectID == projectID && !i.createdAt.After(invitationStart(now))
	})
	n := 0
	for k, i := range m.invitations {
		if i.projectID != projectID {
			continue
		}
		n++
		if !strings.EqualFold(i.loginName, loginName) {
			continue
		}
		if i.userID == 0 {
			i.userID = invited.ID
		}
		i.inviterID = inviterID
		m.invitations[k] = i
		return i.view(), false, nil
	}
	if n >= maxProjectInvitations {
		return ProjectInvitation{}, false, ErrInvitationLimit
	}
	m.nextInvitationID++
	i := memoryInvitation{id: m.nextInvitationID, projectID: projectID, userID: invited.ID, inviterID: inviterID, loginName: loginName, createdAt: now}
	m.invitations = append(m.invitations, i)
	return i.view(), true, nil
}

func (m *memoryRepo) ListProjectInvitations(_ context.Context, projectID int64, now time.Time) ([]ProjectInvitation, error) {
	list := []ProjectInvitation{}
	for _, i := range m.invitations {
		if i.projectID == projectID && i.createdAt.After(invitationStart(now)) {
			list = append(list, i.view())
		}
	}
	return list, nil
}

func (m *memoryRepo) CancelProjectInvitation(_ context.Context, projectID, id int64) error {
	before := len(m.invitations)
	m.invitations = slices.DeleteFunc(m.invitations, func(i memoryInvitation) bool { return i.id == id && i.projectID == projectID })
	if len(m.invitations) == before {
		return ErrNotFound
	}
	return nil
}

// openInvitation mirrors openInvitationsSQL.
func (m *memoryRepo) openInvitation(i memoryInvitation, userID int64, now time.Time) (ReceivedInvitation, bool) {
	inviter, found := m.userWhere(func(u User) bool { return u.ID == i.inviterID && !u.Disabled })
	p := slices.IndexFunc(m.projects, func(p Project) bool { return p.ID == i.projectID })
	if i.userID != userID || i.declined || !i.createdAt.After(invitationStart(now)) || p < 0 || !found || !inviter.canManageProject(m.projects[p]) {
		return ReceivedInvitation{}, false
	}
	return ReceivedInvitation{
		ID: i.id, ProjectName: m.projects[p].Name, ExpiresAt: invitationEnd(i.createdAt),
		InvitedBy: Inviter{LoginName: inviter.LoginName, DisplayName: inviter.DisplayName},
	}, true
}

func (m *memoryRepo) ListReceivedInvitations(_ context.Context, userID int64, now time.Time) ([]ReceivedInvitation, error) {
	list := []ReceivedInvitation{}
	for _, i := range m.invitations {
		if inv, ok := m.openInvitation(i, userID, now); ok {
			list = append(list, inv)
		}
	}
	return list, nil
}

func (m *memoryRepo) answerable(id, userID int64, now time.Time) (*memoryInvitation, error) {
	for k, i := range m.invitations {
		if _, ok := m.openInvitation(i, userID, now); ok && i.id == id {
			return &m.invitations[k], nil
		}
	}
	return nil, ErrNotFound
}

func (m *memoryRepo) AcceptInvitation(ctx context.Context, id, userID int64, now time.Time) (int64, error) {
	i, err := m.answerable(id, userID, now)
	if err != nil {
		return 0, err
	}
	projectID := i.projectID // AddProjectMember deletes the invitation
	_, err = m.AddProjectMember(ctx, projectID, userID)
	return projectID, err
}

func (m *memoryRepo) DeclineInvitation(_ context.Context, id, userID int64, now time.Time) (int64, error) {
	i, err := m.answerable(id, userID, now)
	if err != nil {
		return 0, err
	}
	i.declined = true
	return i.projectID, nil
}

func (m *memoryRepo) deleteInvitationsOf(projectID, userID int64) {
	u, _ := m.userWhere(func(u User) bool { return u.ID == userID })
	m.invitations = slices.DeleteFunc(m.invitations, func(i memoryInvitation) bool {
		return i.projectID == projectID && strings.EqualFold(i.loginName, u.LoginName)
	})
}

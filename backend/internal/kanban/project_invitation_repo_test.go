package kanban

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// invitationWorld is one project, its creator and an admin, on either repository.
type invitationWorld struct {
	*testing.T
	r              Repository
	admin, creator User
	project        int64
	now            time.Time
}

func newInvitationWorld(t *testing.T, r Repository) *invitationWorld {
	w := &invitationWorld{T: t, r: r, now: signUpTestNow}
	w.admin, w.creator = w.user("boss", RoleAdmin), w.user("creator", RoleMember)
	w.project = w.newProject("shared")
	return w
}

func (w *invitationWorld) user(login, role string) User {
	w.Helper()
	u, err := w.r.CreateUser(w.Context(), UserCreateInput{LoginName: login, DisplayName: strings.ToUpper(login), Password: apiKeyTestPassword, Role: role})
	if err != nil {
		w.Fatal(err)
	}
	return u
}

func (w *invitationWorld) newProject(name string) int64 {
	w.Helper()
	p, err := w.r.CreateProject(withUser(w.Context(), w.creator), name)
	if err != nil {
		w.Fatal(err)
	}
	return p.ID
}

func (w *invitationWorld) invite(by User, login string) ProjectInvitation {
	w.Helper()
	inv, _, err := w.r.InviteToProject(w.Context(), w.project, by.ID, login, w.now)
	if err != nil {
		w.Fatalf("invite %s: %v", login, err)
	}
	return inv
}

func (w *invitationWorld) refuses(login string, want error) {
	w.Helper()
	if inv, _, err := w.r.InviteToProject(w.Context(), w.project, w.creator.ID, login, w.now); !errors.Is(err, want) || inv != (ProjectInvitation{}) {
		w.Errorf("inviting %s = %+v, %v, want %v", login, inv, err, want)
	}
}

// sent is what the creator sees, as "name name".
func (w *invitationWorld) sent() string {
	w.Helper()
	list, err := w.r.ListProjectInvitations(w.Context(), w.project, w.now)
	if err != nil {
		w.Fatal(err)
	}
	var names []string
	for _, inv := range list {
		names = append(names, inv.LoginName)
	}
	return strings.Join(names, " ")
}

// received is what u sees, as "project by inviter".
func (w *invitationWorld) received(u User) string {
	w.Helper()
	list, err := w.r.ListReceivedInvitations(w.Context(), u.ID, w.now)
	if err != nil {
		w.Fatal(err)
	}
	var lines []string
	for _, inv := range list {
		lines = append(lines, inv.ProjectName+" by "+inv.InvitedBy.LoginName+"/"+inv.InvitedBy.DisplayName)
	}
	return strings.Join(lines, ", ")
}

func (w *invitationWorld) expect(u User, received string) {
	w.Helper()
	if got := w.received(u); got != received {
		w.Errorf("%s received %q, want %q", u.LoginName, got, received)
	}
}

func (w *invitationWorld) expectSent(want string) {
	w.Helper()
	if got := w.sent(); got != want {
		w.Errorf("sent %q, want %q", got, want)
	}
}

func (w *invitationWorld) isMember(u User) bool {
	w.Helper()
	users, err := w.r.ListProjectMembers(w.Context(), w.project)
	if err != nil {
		w.Fatal(err)
	}
	return slices.Contains(userIDs(users), u.ID)
}

// refusesAnswer checks that u can neither accept nor decline the invitation.
func (w *invitationWorld) refusesAnswer(id int64, u User) {
	w.Helper()
	was := w.isMember(u)
	_, accept := w.r.AcceptInvitation(w.Context(), id, u.ID, w.now)
	_, decline := w.r.DeclineInvitation(w.Context(), id, u.ID, w.now)
	if !errors.Is(accept, ErrNotFound) || !errors.Is(decline, ErrNotFound) || w.isMember(u) != was {
		w.Errorf("%s answers invitation %d: accept = %v, decline = %v, member = %v", u.LoginName, id, accept, decline, w.isMember(u))
	}
}

func (w *invitationWorld) must(err error) {
	w.Helper()
	if err != nil {
		w.Fatal(err)
	}
}

const byCreator, byBoss = "shared by creator/CREATOR", "shared by boss/BOSS"

// invitationCases are what both the MySQL repository and the in-memory one of the tests must do.
var invitationCases = map[string]func(w *invitationWorld){
	"accept": func(w *invitationWorld) {
		guest, other := w.user("guest", RoleMember), w.user("other", RoleMember)
		inv := w.invite(w.creator, "Guest")
		if inv.LoginName != "Guest" || !inv.ExpiresAt.Equal(w.now.Add(14*24*time.Hour)) || inv.userID != guest.ID {
			w.Errorf("invitation = %+v", inv)
		}
		w.expect(guest, byCreator)
		w.expect(other, "")
		w.expect(w.creator, "")
		w.refusesAnswer(inv.ID, other)
		if w.isMember(guest) {
			w.Error("a member before accepting")
		}
		if id, err := w.r.AcceptInvitation(w.Context(), inv.ID, guest.ID, w.now); err != nil || id != w.project || !w.isMember(guest) {
			w.Errorf("accept = %d, %v, member = %v", id, err, w.isMember(guest))
		}
		w.expect(guest, "")
		w.expectSent("")
		w.refusesAnswer(inv.ID, guest)
		w.refuses("GUEST", ErrAlreadyMember)
		// Whoever is removed cannot come back with the old invitation.
		w.must(w.r.RemoveProjectMember(w.Context(), w.project, guest.ID))
		w.refusesAnswer(inv.ID, guest)
	},
	"same name again": func(w *invitationWorld) {
		guest := w.user("guest", RoleMember)
		first := w.invite(w.creator, "guest")
		w.now = w.now.Add(24 * time.Hour)
		again, created, err := w.r.InviteToProject(w.Context(), w.project, w.creator.ID, "GUEST", w.now)
		if err != nil || created || again.ID != first.ID || !again.ExpiresAt.Equal(first.ExpiresAt) || again.LoginName != "guest" {
			w.Errorf("again = %+v, %v, %v, want %+v", again, created, err, first)
		}
		w.expectSent("guest")
		w.expect(guest, byCreator)
	},
	"nobody has the name": func(w *invitationWorld) {
		w.invite(w.creator, "later")
		w.expectSent("later")
		later := w.user("later", RoleMember)
		w.expect(later, "") // whoever takes the name is not invited by an old invitation
		w.invite(w.creator, "later")
		w.expect(later, byCreator)
	},
	"trial": func(w *invitationWorld) {
		trial, err := w.r.StartTrial(w.Context(), "a", AccountQuota{5, 5}, w.now)
		w.must(err)
		if inv := w.invite(w.creator, trial.LoginName); inv.userID != 0 {
			w.Errorf("a trial was invited: %+v", inv)
		}
		w.invite(w.creator, trial.LoginName)
		w.expect(trial, "")
		w.expectSent(trial.LoginName)
	},
	"decline": func(w *invitationWorld) {
		guest := w.user("guest", RoleMember)
		inv := w.invite(w.creator, "guest")
		if id, err := w.r.DeclineInvitation(w.Context(), inv.ID, guest.ID, w.now); err != nil || id != w.project || w.isMember(guest) {
			w.Errorf("decline = %d, %v", id, err)
		}
		w.expect(guest, "")
		w.expectSent("guest") // the creator is not told
		w.refusesAnswer(inv.ID, guest)
		if again := w.invite(w.creator, "guest"); again != inv {
			w.Errorf("again = %+v, want %+v", again, inv)
		}
		w.expect(guest, "")
		w.must(w.r.CancelProjectInvitation(w.Context(), w.project, inv.ID))
		w.invite(w.creator, "guest")
		w.expect(guest, byCreator)
	},
	"cancel": func(w *invitationWorld) {
		guest := w.user("guest", RoleMember)
		inv := w.invite(w.creator, "guest")
		other := w.newProject("other")
		if err := w.r.CancelProjectInvitation(w.Context(), other, inv.ID); !errors.Is(err, ErrNotFound) {
			w.Errorf("through another project = %v", err)
		}
		w.expect(guest, byCreator)
		w.must(w.r.CancelProjectInvitation(w.Context(), w.project, inv.ID))
		if err := w.r.CancelProjectInvitation(w.Context(), w.project, inv.ID); !errors.Is(err, ErrNotFound) {
			w.Errorf("twice = %v", err)
		}
		w.refusesAnswer(inv.ID, guest)
		w.expectSent("")
	},
	"runs out": func(w *invitationWorld) {
		guest, shy := w.user("guest", RoleMember), w.user("shy", RoleMember)
		inv, declined := w.invite(w.creator, "guest"), w.invite(w.creator, "shy")
		_, err := w.r.DeclineInvitation(w.Context(), declined.ID, shy.ID, w.now)
		w.must(err)
		w.now = w.now.Add(14*24*time.Hour - time.Microsecond)
		w.expect(guest, byCreator)
		w.expectSent("guest shy")
		w.now = w.now.Add(time.Microsecond)
		w.expect(guest, "")
		w.expectSent("")
		w.refusesAnswer(inv.ID, guest)
		for _, u := range []User{guest, shy} {
			if again, created, err := w.r.InviteToProject(w.Context(), w.project, w.creator.ID, u.LoginName, w.now); err != nil || !created || !again.ExpiresAt.Equal(w.now.Add(14*24*time.Hour)) {
				w.Errorf("again = %+v, %v, %v", again, created, err)
			}
			w.expect(u, byCreator)
		}
	},
	"inviter": func(w *invitationWorld) {
		guest := w.user("guest", RoleMember)
		set := func(u User, patch UserPatch) {
			_, err := w.r.UpdateUser(w.Context(), u.ID, patch, 1)
			w.must(err)
		}
		inv := w.invite(w.creator, "guest")
		set(w.creator, UserPatch{Disabled: new(true)})
		w.expect(guest, "")
		w.refusesAnswer(inv.ID, guest)
		set(w.creator, UserPatch{Disabled: new(false)})
		w.expect(guest, byCreator)
		w.invite(w.admin, "guest") // inviting again makes it an invitation of the admin
		w.expect(guest, byBoss)
		set(w.admin, UserPatch{Role: new(RoleMember)}) // who did not create the project
		w.expect(guest, "")
		w.refusesAnswer(inv.ID, guest)
		w.invite(w.creator, "guest")
		w.expect(guest, byCreator)
	},
	"limit": func(w *invitationWorld) {
		guest := w.user("n0", RoleMember)
		first := w.invite(w.creator, "n0")
		for i := range 19 {
			w.invite(w.creator, fmt.Sprint("n", i+1))
		}
		_, err := w.r.DeclineInvitation(w.Context(), first.ID, guest.ID, w.now)
		w.must(err)
		w.refuses("one-more", ErrInvitationLimit)
		w.invite(w.creator, "n7") // is there already
		shared := w.project
		w.project = w.newProject("other")
		w.invite(w.creator, "one-more") // every project has its own
		w.project = shared
		w.must(w.r.CancelProjectInvitation(w.Context(), w.project, first.ID))
		w.invite(w.creator, "one-more")
		w.refuses("two-more", ErrInvitationLimit)
		w.now = w.now.Add(invitationTTL)
		w.invite(w.creator, "two-more")
	},
	"member changes": func(w *invitationWorld) {
		w.invite(w.creator, "Guest")
		guest := w.user("guest", RoleMember)
		w.invite(w.creator, "other")
		_, err := w.r.AddProjectMember(w.Context(), w.project, guest.ID)
		w.must(err)
		w.expectSent("other")
	},
	"unknown project": func(w *invitationWorld) {
		w.project = 9999
		w.refuses("guest", ErrNotFound)
		if err := w.r.CancelProjectInvitation(w.Context(), 9999, 1); !errors.Is(err, ErrNotFound) {
			w.Errorf("cancel = %v", err)
		}
	},
	"deleted project": func(w *invitationWorld) {
		guest := w.user("guest", RoleMember)
		inv := w.invite(w.creator, "guest")
		w.must(w.r.DeleteProject(w.Context(), w.project))
		w.expect(guest, "")
		w.refusesAnswer(inv.ID, guest)
	},
}

func TestProjectInvitationsMemory(t *testing.T) {
	t.Parallel()
	for name, check := range invitationCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m := fresh()
			m.members = map[int64][]int64{}
			check(newInvitationWorld(t, m))
		})
	}
}

func TestProjectInvitationsMySQL(t *testing.T) {
	for name, check := range invitationCases {
		t.Run(name, func(t *testing.T) {
			r := MySQLRepository{DB: mysqlTestDB(t, "")}
			mustInit(t, r)
			check(newInvitationWorld(t, r))
		})
	}
}

// Rows an older version left behind: it adds and removes members without knowing of the invitations.
func TestOldInvitationDoesNotOutliveTheMembershipMySQL(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	mustInit(t, r)
	w := newInvitationWorld(t, r)
	guest := w.user("guest", RoleMember)
	inv := w.invite(w.creator, "guest")
	join := func() {
		mustExec(t, r.DB, `INSERT INTO project_members(project_id, user_id) VALUES(?, ?)`, w.project, guest.ID)
	}
	join()
	if _, err := r.AcceptInvitation(t.Context(), inv.ID, guest.ID, w.now); err != nil || w.received(guest) != "" { // is a member already
		t.Errorf("accept as a member = %v, left %q", err, w.received(guest))
	}
	w.must(r.RemoveProjectMember(t.Context(), w.project, guest.ID))
	inv = w.invite(w.creator, "guest")
	join()
	w.must(r.RemoveProjectMember(t.Context(), w.project, guest.ID))
	w.refusesAnswer(inv.ID, guest)
	inv = w.invite(w.creator, "guest")
	if err := r.RemoveProjectMember(t.Context(), w.project, guest.ID); !errors.Is(err, ErrNotFound) || w.received(guest) != byCreator {
		t.Errorf("removing someone who is no member = %v, invitation %q", err, w.received(guest))
	}
}

func TestInitializeProjectInvitationsMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	want := tableShape(t, db, "project_invitations")
	mustExec(t, db, `DROP TABLE project_invitations`)
	for i := range 2 {
		if err := r.InitializeProjectInvitations(t.Context()); err != nil {
			t.Fatal(err)
		}
		if got := tableShape(t, db, "project_invitations"); got != want {
			t.Errorf("start %d =\n%s\nwant\n%s", i+1, got, want)
		}
	}
	w := newInvitationWorld(t, r)
	guest := w.user("guest", RoleMember)
	w.invite(w.creator, "guest")
	mustExec(t, db, `DELETE FROM users WHERE id=?`, guest.ID)
	if n := scalar[int](t, db, `SELECT COUNT(*) FROM project_invitations WHERE user_id IS NULL`); n != 1 {
		t.Errorf("%d invitations of the deleted user, want the row without them", n)
	}
	w.invite(w.admin, "guest")
	mustExec(t, db, `DELETE FROM users WHERE id=?`, w.admin.ID)
	w.expectSent("")
}

// Two projects next to each other must not wait for each other. The table is empty at the start: with
// rows in it the gaps are apart, and the default isolation level would pass too.
func TestInviteToManyProjectsAtOnceMySQL(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	w := newInvitationWorld(t, r)
	projects := make([]int64, 30)
	for i := range projects {
		projects[i] = insertProject(t, r, fmt.Sprint("p", i), w.creator.ID)
	}
	if n := together(t, len(projects), nil, func(i int) error {
		_, _, err := r.InviteToProject(t.Context(), projects[i], w.creator.ID, "guest", w.now)
		return err
	}); n != len(projects) {
		t.Errorf("%d of %d invited", n, len(projects))
	}
}

// insertProject adds a project without the limit there is for one person.
func insertProject(t *testing.T, r MySQLRepository, name string, creator int64) int64 {
	t.Helper()
	res, err := r.DB.Exec(`INSERT INTO projects(name, position, created_by_user_id) VALUES(?, 0, ?)`, name, creator)
	if err != nil {
		t.Fatal(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestInvitationLimitHoldsAtOnceMySQL(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	w := newInvitationWorld(t, r)
	if n := together(t, 30, ErrInvitationLimit, func(i int) error {
		_, _, err := r.InviteToProject(t.Context(), w.project, w.creator.ID, fmt.Sprint("n", i), w.now)
		return err
	}); n != maxProjectInvitations {
		t.Errorf("%d invited, want %d", n, maxProjectInvitations)
	}
}

// Everything that changes the members or invitations of one project, at once: no deadlock.
func TestProjectInvitationsAtOnceMySQL(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	mustInit(t, r)
	w := newInvitationWorld(t, r)
	guest, other := w.user("guest", RoleMember), w.user("other", RoleMember)
	ctx := t.Context()
	for round := range 40 {
		w.project = insertProject(t, r, fmt.Sprint("p", round), w.creator.ID)
		inv := w.invite(w.creator, "guest")
		calls := map[string]func() error{
			"accept":       func() error { _, err := r.AcceptInvitation(ctx, inv.ID, guest.ID, w.now); return err },
			"add another":  func() error { _, err := r.AddProjectMember(ctx, w.project, other.ID); return err },
			"remove other": func() error { return r.RemoveProjectMember(ctx, w.project, other.ID) },
			"invite":       func() error { _, _, err := r.InviteToProject(ctx, w.project, w.admin.ID, "third", w.now); return err },
		}
		if round%2 == 1 {
			calls["cancel"] = func() error { return r.CancelProjectInvitation(ctx, w.project, inv.ID) }
			calls["add"] = func() error { _, err := r.AddProjectMember(ctx, w.project, guest.ID); return err }
			calls["remove"] = func() error { return r.RemoveProjectMember(ctx, w.project, guest.ID) }
			calls["decline"] = func() error { _, err := r.DeclineInvitation(ctx, inv.ID, guest.ID, w.now); return err }
		}
		if round%4 == 3 {
			calls["delete"] = func() error { return r.DeleteProject(ctx, w.project) }
		}
		var wg sync.WaitGroup
		for name, call := range calls {
			wg.Go(func() {
				if err := call(); err != nil && !errors.Is(err, ErrNotFound) {
					t.Errorf("round %d: %s: %v", round, name, err)
				}
			})
		}
		wg.Wait()
		if round%2 == 0 && !w.isMember(guest) {
			t.Errorf("round %d: the guest accepted but is no member", round)
		}
		if t.Failed() {
			return
		}
	}
}

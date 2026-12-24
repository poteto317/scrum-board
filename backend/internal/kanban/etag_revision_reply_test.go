package kanban

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

// revisionFixture is a handler over a memory repository with one item and one member user.
type revisionFixture struct {
	repo       *memoryRepo
	h          http.Handler
	item       Item
	memberSess string
}

func newRevisionFixture(t *testing.T) revisionFixture {
	t.Helper()
	m := fresh()
	hash, _ := HashPassword("x")
	m.users = append(m.users, User{ID: 2, LoginName: "mem", DisplayName: "mem", PasswordHash: hash, Role: RoleMember})
	item, err := m.CreateItem(t.Context(), ItemInput{ColumnID: 1, Title: "first", Description: "d"})
	if err != nil {
		t.Fatal(err)
	}
	sess := Session{ID: "mem-revision", UserID: 2, ExpiresAt: time.Now().UTC().Add(time.Hour)}
	m.putSession(sess)
	return revisionFixture{repo: m, h: NewHandler(m), item: item, memberSess: sess.ID}
}

func (f revisionFixture) get(path, ifNoneMatch, session string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, path, nil)
	r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: session})
	if ifNoneMatch != "" {
		r.Header.Set("If-None-Match", ifNoneMatch)
	}
	f.h.ServeHTTP(w, r)
	return w
}

func (f revisionFixture) getAdmin(path, ifNoneMatch string) *httptest.ResponseRecorder {
	return f.get(path, ifNoneMatch, HandlerTestSessionID)
}

// bodyReads is what a request has to pay for when the shortcut does not apply.
type bodyReads func(*memoryRepo) int64

func (f revisionFixture) endpoints() map[string]struct {
	path  string
	reads bodyReads
} {
	id := strconv.FormatInt(f.item.ID, 10)
	n := strconv.FormatInt(f.item.Number, 10)
	return map[string]struct {
		path  string
		reads bodyReads
	}{
		"board":                 {"/api/board", func(m *memoryRepo) int64 { return m.boardCalls.Load() }},
		"board for a project":   {"/api/board?projectId=1", func(m *memoryRepo) int64 { return m.boardForProjectCalls.Load() }},
		"board meta":            {"/api/board/meta", func(m *memoryRepo) int64 { return m.boardMetaCalls.Load() }},
		"backlog":               {"/api/backlog", func(m *memoryRepo) int64 { return m.backlogCalls.Load() }},
		"item by id":            {"/api/items/" + id, func(m *memoryRepo) int64 { return m.getItemCalls.Load() }},
		"item by number":        {"/api/items/by-number/" + n + "?projectId=1", func(m *memoryRepo) int64 { return m.getItemByNumberCalls.Load() }},
		"item by number active": {"/api/items/by-number/" + n, func(m *memoryRepo) int64 { return m.getItemByNumberCalls.Load() }},
	}
}

func TestRevisionShortcutAnswers304WithoutReadingTheBody(t *testing.T) {
	f := newRevisionFixture(t)
	for name, ep := range f.endpoints() {
		t.Run(name, func(t *testing.T) {
			first := f.getAdmin(ep.path, "")
			if first.Code != 200 || first.Header().Get("ETag") == "" {
				t.Fatalf("first: %d etag=%q", first.Code, first.Header().Get("ETag"))
			}
			etag := first.Header().Get("ETag")
			readsBefore, revisionReadsBefore := ep.reads(f.repo), f.repo.revisionReads.Load()

			second := f.getAdmin(ep.path, etag)
			if second.Code != 304 || second.Body.Len() != 0 {
				t.Fatalf("second: %d body=%q", second.Code, second.Body.String())
			}
			if second.Header().Get("ETag") != etag || second.Header().Get("Content-Type") != "" {
				t.Fatalf("304 headers: etag=%q content-type=%q", second.Header().Get("ETag"), second.Header().Get("Content-Type"))
			}
			if got := ep.reads(f.repo); got != readsBefore {
				t.Fatalf("the body was read again: %d -> %d", readsBefore, got)
			}
			if got := f.repo.revisionReads.Load(); got != revisionReadsBefore+1 {
				t.Fatalf("revision reads %d -> %d, want exactly one more", revisionReadsBefore, got)
			}
		})
	}
}

func TestRevisionShortcutWithoutAMatchingETagStillReturnsTheBody(t *testing.T) {
	f := newRevisionFixture(t)
	f.getAdmin("/api/board", "")
	again := f.getAdmin("/api/board", "")
	if again.Code != 200 || again.Body.Len() == 0 {
		t.Fatalf("a client without an ETag must get the body: %d", again.Code)
	}
}

// Membership is read before the revision, so a removal in between must not be answered from the memo.
func TestRevisionShortcutDependsOnTheProjectsOfTheViewer(t *testing.T) {
	f := newRevisionFixture(t)
	path := "/api/items/" + strconv.FormatInt(f.item.ID, 10)
	etag := f.get(path, "", f.memberSess).Header().Get("ETag")
	if again := f.get(path, etag, f.memberSess); etag == "" || again.Code != 304 {
		t.Fatalf("before: etag=%q, %d, want 304", etag, again.Code)
	}
	f.repo.members = map[int64][]int64{} // without moving the revision
	if after := f.get(path, etag, f.memberSess); after.Code != 404 {
		t.Errorf("after losing the project at the same revision: %d, want 404", after.Code)
	}
}

// Every kind of write moves the revision, so the next poll reads the body again.
func TestRevisionShortcutIsDroppedAfterAnyWrite(t *testing.T) {
	id := func(f revisionFixture) string { return strconv.FormatInt(f.item.ID, 10) }
	attempt := 0 // makes every call a real change (a new label name, the other layout)
	writes := map[string]func(f revisionFixture) *httptest.ResponseRecorder{
		"item update": func(f revisionFixture) *httptest.ResponseRecorder {
			return request(f.h, "PATCH", "/api/items/"+id(f), `{"title":"second"}`)
		},
		"board settings": func(f revisionFixture) *httptest.ResponseRecorder {
			attempt++
			layout := map[bool]string{true: "free", false: "pack"}[attempt%2 == 0]
			return request(f.h, "PATCH", "/api/board/settings", `{"cardLayout":"`+layout+`"}`)
		},
		"label create": func(f revisionFixture) *httptest.ResponseRecorder {
			attempt++
			return request(f.h, "POST", "/api/labels", `{"name":"bug-`+strconv.Itoa(attempt)+`","color":"#ff0000"}`)
		},
		"item acl": func(f revisionFixture) *httptest.ResponseRecorder {
			return request(f.h, "PATCH", "/api/items/"+id(f)+"/acl",
				`{"viewAccess":"restricted","editAccess":"restricted","viewUserIds":[1],"editUserIds":[1]}`)
		},
		"user update": func(f revisionFixture) *httptest.ResponseRecorder {
			return request(f.h, "PATCH", "/api/users/2", `{"displayName":"renamed"}`)
		},
	}
	for name, write := range writes {
		t.Run(name, func(t *testing.T) {
			f := newRevisionFixture(t)
			for _, ep := range []string{"/api/board", "/api/board/meta", "/api/backlog"} {
				etag := f.getAdmin(ep, "").Header().Get("ETag")
				if w := write(f); w.Code >= 300 {
					t.Fatalf("write: %d %s", w.Code, w.Body)
				}
				boardReads, metaReads, backlogReads := f.repo.boardCalls.Load(), f.repo.boardMetaCalls.Load(), f.repo.backlogCalls.Load()
				f.getAdmin(ep, etag)
				if f.repo.boardCalls.Load()+f.repo.boardMetaCalls.Load()+f.repo.backlogCalls.Load() == boardReads+metaReads+backlogReads {
					t.Fatalf("%s: the poll after a write did not read the body: the memo answered from before the write", ep)
				}
			}
		})
	}
}

func TestRevisionShortcutNeverHidesTheCallersOwnWrite(t *testing.T) {
	f := newRevisionFixture(t)
	etag := f.getAdmin("/api/board", "").Header().Get("ETag")
	if w := request(f.h, "PATCH", "/api/items/"+strconv.FormatInt(f.item.ID, 10), `{"title":"renamed-by-me"}`); w.Code != 200 {
		t.Fatalf("write: %d %s", w.Code, w.Body)
	}
	after := f.getAdmin("/api/board", etag)
	if after.Code != 200 || after.Header().Get("ETag") == etag || !strings.Contains(after.Body.String(), "renamed-by-me") {
		t.Fatalf("own write not visible right away: %d etag-same=%v", after.Code, after.Header().Get("ETag") == etag)
	}
}

func TestRevisionShortcutIsPerViewer(t *testing.T) {
	f := newRevisionFixture(t)
	// The item is visible to the admin only, so the two views really differ.
	if w := request(f.h, "PATCH", "/api/items/"+strconv.FormatInt(f.item.ID, 10)+"/acl",
		`{"viewAccess":"restricted","editAccess":"restricted","viewUserIds":[1],"editUserIds":[1]}`); w.Code != 200 {
		t.Fatalf("acl: %d %s", w.Code, w.Body)
	}
	adminETag := f.getAdmin("/api/board", "").Header().Get("ETag")
	readsBefore := f.repo.boardCalls.Load()
	member := f.get("/api/board", adminETag, f.memberSess)
	if member.Code != 200 || member.Header().Get("ETag") == adminETag {
		t.Fatalf("a viewer must not be answered from another viewer's memo entry: %d", member.Code)
	}
	if f.repo.boardCalls.Load() == readsBefore {
		t.Fatal("the member's request must read the body for the member's own view")
	}
	// the member's own repeat is answered from the member's own entry
	memberETag := member.Header().Get("ETag")
	readsBefore = f.repo.boardCalls.Load()
	if again := f.get("/api/board", memberETag, f.memberSess); again.Code != 304 || f.repo.boardCalls.Load() != readsBefore {
		t.Fatalf("member repeat: %d reads %d->%d", again.Code, readsBefore, f.repo.boardCalls.Load())
	}
}

func TestRevisionShortcutNeverAnswersAnonymousRequestsFromTheMemo(t *testing.T) {
	f := newRevisionFixture(t)
	path := "/api/items/" + strconv.FormatInt(f.item.ID, 10)
	etag := f.getAdmin(path, "").Header().Get("ETag")
	revisionReads := f.repo.revisionReads.Load()
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, path, nil)
	r.Header.Set("If-None-Match", etag)
	f.h.ServeHTTP(w, r)
	if w.Code == 304 {
		t.Fatal("an anonymous request must never be answered from a signed-in viewer's memo")
	}
	if f.repo.revisionReads.Load() != revisionReads {
		t.Fatal("an anonymous request must not use the memo at all")
	}
}

// Losing access must not leave the client on 304 (L-1121: access is checked before 304 there;
// here the memo skips that check, so the revision has to carry every access change).
func TestRevisionShortcutDoesNotOutliveALossOfAccess(t *testing.T) {
	restrictToMember := func(f revisionFixture, t *testing.T) string {
		body := `{"viewAccess":"restricted","editAccess":"restricted","viewUserIds":[1,2],"editUserIds":[1]}`
		if w := request(f.h, "PATCH", "/api/items/"+strconv.FormatInt(f.item.ID, 10)+"/acl", body); w.Code != 200 {
			t.Fatalf("acl: %d %s", w.Code, w.Body)
		}
		return "/api/items/" + strconv.FormatInt(f.item.ID, 10)
	}
	revokers := map[string]struct {
		revoke func(f revisionFixture) *httptest.ResponseRecorder
		want   int
	}{
		"acl revoked": {func(f revisionFixture) *httptest.ResponseRecorder {
			return request(f.h, "PATCH", "/api/items/"+strconv.FormatInt(f.item.ID, 10)+"/acl",
				`{"viewAccess":"restricted","editAccess":"restricted","viewUserIds":[1],"editUserIds":[1]}`)
		}, http.StatusForbidden},
		"item deleted": {func(f revisionFixture) *httptest.ResponseRecorder {
			return request(f.h, "DELETE", "/api/items/"+strconv.FormatInt(f.item.ID, 10), "")
		}, http.StatusNotFound},
		"user disabled": {func(f revisionFixture) *httptest.ResponseRecorder {
			return request(f.h, "PATCH", "/api/users/2", `{"disabled":true}`)
		}, http.StatusUnauthorized},
		"left the project": {func(f revisionFixture) *httptest.ResponseRecorder {
			return request(f.h, "DELETE", "/api/projects/1/members/2", "")
		}, http.StatusNotFound},
	}
	// Every way to ask for the item goes through its own memo check, in its own place.
	itemPaths := map[string]func(f revisionFixture) string{
		"by id":     func(f revisionFixture) string { return "/api/items/" + strconv.FormatInt(f.item.ID, 10) },
		"by number": func(f revisionFixture) string { return "/api/items/by-number/" + strconv.FormatInt(f.item.Number, 10) },
		"by number and project": func(f revisionFixture) string {
			return "/api/items/by-number/" + strconv.FormatInt(f.item.Number, 10) + "?projectId=1"
		},
	}
	for pathName, pathOf := range itemPaths {
		for name, tc := range revokers {
			t.Run(pathName+"/"+name, func(t *testing.T) {
				f := newRevisionFixture(t)
				restrictToMember(f, t)
				path := pathOf(f)
				first := f.get(path, "", f.memberSess)
				if first.Code != 200 {
					t.Fatalf("the member should see the item first: %d %s", first.Code, first.Body)
				}
				etag := first.Header().Get("ETag")
				if again := f.get(path, etag, f.memberSess); again.Code != 304 {
					t.Fatalf("precondition: the memo should answer 304 before access is lost, got %d", again.Code)
				}
				if w := tc.revoke(f); w.Code >= 300 {
					t.Fatalf("revoke: %d %s", w.Code, w.Body)
				}
				after := f.get(path, etag, f.memberSess)
				want := tc.want
				if name == "left the project" && strings.Contains(path, "projectId") {
					want = http.StatusBadRequest // the answer for an unknown project
				}
				if after.Code != want {
					t.Fatalf("after losing access: %d, want %d (never 304)", after.Code, want)
				}
			})
		}
	}
	t.Run("role demoted", func(t *testing.T) {
		f := newRevisionFixture(t)
		f.repo.users[1].Role = RoleAdmin // the second user starts as an admin
		path := restrictToMember(f, t)
		// the item is restricted to users 1 and 2, so drop 2 from the ACL list and rely on the admin role
		if w := request(f.h, "PATCH", path+"/acl", `{"viewAccess":"restricted","editAccess":"restricted","viewUserIds":[1],"editUserIds":[1]}`); w.Code != 200 {
			t.Fatalf("acl: %d %s", w.Code, w.Body)
		}
		first := f.get(path, "", f.memberSess)
		if first.Code != 200 {
			t.Fatalf("an admin sees everything: %d", first.Code)
		}
		etag := first.Header().Get("ETag")
		if w := request(f.h, "PATCH", "/api/users/2", `{"role":"member"}`); w.Code != 200 {
			t.Fatalf("demote: %d %s", w.Code, w.Body)
		}
		if after := f.get(path, etag, f.memberSess); after.Code != http.StatusForbidden {
			t.Fatalf("after demotion: %d, want 403", after.Code)
		}
	})
}

func TestRevisionShortcutExpiresAfterItsLifetime(t *testing.T) {
	f := newRevisionFixture(t)
	now := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	f.h = NewHandler(f.repo, withETagMemoClock(func() time.Time { return now }))

	etag := f.getAdmin("/api/board", "").Header().Get("ETag")
	now = now.Add(etagMemoTTL - time.Second)
	reads := f.repo.boardCalls.Load()
	if w := f.getAdmin("/api/board", etag); w.Code != 304 || f.repo.boardCalls.Load() != reads {
		t.Fatalf("still fresh: %d reads %d->%d", w.Code, reads, f.repo.boardCalls.Load())
	}
	now = now.Add(2 * time.Second) // the hit above did not extend the lifetime
	if w := f.getAdmin("/api/board", etag); w.Code != 304 || f.repo.boardCalls.Load() == reads {
		t.Fatalf("expired: still a 304 by content hash, but the body must have been read again (%d, reads %d)", w.Code, f.repo.boardCalls.Load())
	}
}

func TestRevisionShortcutFallsBackWhenTheRevisionCannotBeRead(t *testing.T) {
	f := newRevisionFixture(t)
	etag := f.getAdmin("/api/board", "").Header().Get("ETag")
	f.repo.revisionReadFail.Store(true)
	reads := f.repo.boardCalls.Load()
	w := f.getAdmin("/api/board", etag)
	if w.Code != 304 {
		t.Fatalf("the old path still answers 304 from the content hash: %d", w.Code)
	}
	if f.repo.boardCalls.Load() == reads {
		t.Fatal("without a readable revision the body must be read")
	}
}

// withETagMemoClock replaces the memo's clock so a test can cross its lifetime without sleeping.
func withETagMemoClock(now func() time.Time) Option {
	return func(h *handler) { h.etagMemo.now = now }
}

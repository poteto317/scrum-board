package kanban

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func member(id int64) User { return User{ID: id, Role: RoleMember} }

// take asks n times and returns how often it was allowed.
func take(l *titleFetchLimit, u User, clock *fakeClock, n int) int {
	allowed := 0
	allow := l.allowFor(withUser(context.Background(), u), clock.now)
	for range n {
		if _, ok := allow(); ok {
			allowed++
		}
	}
	return allowed
}

func TestTitleFetchesPerPerson(t *testing.T) {
	clock, l := newFakeClock(), newTitleFetchLimit("link")
	if got := take(l, member(1), clock, 61); got != 60 {
		t.Errorf("first hour: %d", got)
	}
	if got := take(l, member(2), clock, 61); got != 60 {
		t.Errorf("someone else: %d", got)
	}
	if got := take(l, User{ID: 3, Role: RoleAdmin}, clock, 100); got != 100 {
		t.Errorf("admin: %d", got)
	}
	clock.advance(time.Hour - time.Nanosecond)
	if got := take(l, member(1), clock, 1); got != 0 {
		t.Errorf("right before the hour: %d", got)
	}
	clock.advance(time.Nanosecond)
	if got := take(l, member(1), clock, 61); got != 60 {
		t.Errorf("after the hour: %d", got)
	}
}

func TestPRTitleFetchesTogether(t *testing.T) {
	clock, l := newFakeClock(), newPRTitleFetchLimit()
	admin := User{ID: 1000, Role: RoleAdmin}
	take(l, admin, clock, 100)
	total := 0
	for id := int64(1); id <= 17; id++ {
		total += take(l, member(id), clock, 60)
	}
	if total != 1000 {
		t.Errorf("together: %d", total)
	}
	if got := take(l, admin, clock, 1); got != 1 {
		t.Error("an admin is refused")
	}
	// Refusals by the shared limit do not use up the limit of the person.
	clock.advance(30 * time.Minute)
	if got := take(l, member(18), clock, 60); got != 0 {
		t.Errorf("above the shared limit: %d", got)
	}
	clock.advance(31 * time.Minute)
	if got := take(l, member(18), clock, 60); got != 60 {
		t.Errorf("after the shared limit: %d", got)
	}
}

func TestTitleFetchRefund(t *testing.T) {
	clock, l := newFakeClock(), newPRTitleFetchLimit()
	refund, ok := l.allowFor(withUser(t.Context(), member(1)), clock.now)()
	if !ok {
		t.Fatal("refused")
	}
	clock.advance(time.Second)
	refund()
	if len(l.person.hits[1]) != 0 || len(l.shared.hits[sharedLimitKey]) != 0 {
		t.Errorf("left: %v, %v", l.person.hits, l.shared.hits)
	}
}

func TestTitleFetchLimitLogs(t *testing.T) {
	var out bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&out, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	const person, shared = "person limit reached", "shared limit reached"
	check := func(name string, wantPerson, wantShared int) {
		t.Helper()
		if p, s := strings.Count(out.String(), person), strings.Count(out.String(), shared); p != wantPerson || s != wantShared {
			t.Errorf("%s: person %d, shared %d\n%s", name, p, s, out.String())
		}
	}
	clock, l := newFakeClock(), newPRTitleFetchLimit()
	take(l, member(7), clock, 65)
	check("one person", 1, 0)
	if !strings.Contains(out.String(), "kind=pr user_id=7") {
		t.Error(out.String())
	}
	for id := int64(8); id <= 24; id++ {
		take(l, member(id), clock, 60)
	}
	check("together", 1, 1)
	take(l, member(8), clock, 1)
	check("another person", 2, 1)
	clock.advance(time.Hour)
	take(l, member(7), clock, 61)
	check("the next hour", 3, 1)

	// A caller without a user has ID 0, which must not be mixed up with the shared limit.
	out.Reset()
	l = newPRTitleFetchLimit()
	take(l, member(0), clock, 61)
	for id := int64(1); id <= 17; id++ {
		take(l, member(id), clock, 60)
	}
	check("nobody", 1, 1)
}

func TestOnlyPRTitlesHaveASharedLimit(t *testing.T) {
	NewHandler(fresh(), func(h *handler) {
		if h.prTitleLimit.shared == nil || h.linkTitleLimit.shared != nil {
			t.Errorf("PR %v, links %v", h.prTitleLimit.shared, h.linkTitleLimit.shared)
		}
	})
}

func TestConcurrentFetchesStayWithinTheLimit(t *testing.T) {
	var requests atomic.Int32
	r := NewPRTitleResolver(roundTripFunc(func(*http.Request) (*http.Response, error) {
		requests.Add(1)
		return titleResponse("T"), nil
	}), "")
	clock, l := newFakeClock(), newPRTitleFetchLimit()
	allow := l.allowFor(withUser(t.Context(), member(1)), clock.now)
	resolve := func(url func(i int) string) {
		var wg sync.WaitGroup
		for i := range 100 {
			wg.Go(func() { r.Resolve(t.Context(), url(i), allow) })
		}
		wg.Wait()
		eventually(t, "the requests", r.idle)
	}
	resolve(func(int) string { return "https://github.com/o/r/pull/1" })
	if n := len(l.person.hits[1]); n != 1 || requests.Load() != 1 {
		t.Fatalf("one URL: counted %d, %d requests", n, requests.Load())
	}
	resolve(func(i int) string { return fmt.Sprintf("https://github.com/o/r/pull/%d", i+2) })
	if requests.Load() != 60 {
		t.Errorf("%d requests", requests.Load())
	}
}

func TestTitleLimitsOverHTTP(t *testing.T) {
	var prs, pages atomic.Int32
	m := fresh()
	m.users[0].Role = RoleMember
	h := NewHandler(m,
		WithPRTitleResolver(NewPRTitleResolver(roundTripFunc(func(*http.Request) (*http.Response, error) {
			prs.Add(1)
			return titleResponse("PR title"), nil
		}), "")),
		WithLinkPreviewResolver(newLinkPreviewResolverWithClient(&http.Client{Transport: linkPreviewRoundTripFunc(func(*http.Request) (*http.Response, error) {
			pages.Add(1)
			return htmlResponse(`<title>Page title</title>`, ""), nil
		})}, publicLookup)))
	project := int64(1)
	urls := func(from, n int) (list []string) {
		for i := range n {
			list = append(list, fmt.Sprintf("https://github.com/o/r/pull/%d", from+i))
		}
		return list
	}
	var last Item
	for i := range 7 {
		item, err := m.CreateItem(t.Context(), ItemInput{ColumnID: 1, CreatedByUserID: &m.users[0].ID, ProjectID: &project, Title: "t", PRURLs: urls(1+10*i, 10)})
		if err != nil {
			t.Fatal(err)
		}
		last = item
		if w := request(h, "GET", fmt.Sprintf("/api/items/%d", item.ID), ""); w.Code != 200 {
			t.Fatal(w.Code, w.Body)
		}
	}
	if prs.Load() != 60 {
		t.Fatalf("%d PR requests", prs.Load())
	}
	for _, path := range []string{fmt.Sprintf("/api/items/%d", last.ID), fmt.Sprintf("/api/items/by-number/%d?projectId=1", last.Number)} {
		if w := request(h, "GET", path, ""); w.Code != 200 || !strings.Contains(w.Body.String(), "o/r#61") {
			t.Errorf("%s: %d %s", path, w.Code, w.Body)
		}
	}
	if w := request(h, "PATCH", fmt.Sprintf("/api/items/%d/acl", last.ID), `{"viewAccess":"open","editAccess":"open","viewUserIds":[],"editUserIds":[]}`); w.Code != 200 ||
		!strings.Contains(w.Body.String(), "o/r#61") {
		t.Errorf("acl: %d %s", w.Code, w.Body)
	}
	if w := request(h, "POST", "/api/pr-titles", `{"urls":["https://github.com/o/r/pull/61","https://github.com/o/r/pull/1"]}`); w.Code != 200 ||
		!strings.Contains(w.Body.String(), `"o/r#61"`) || !strings.Contains(w.Body.String(), `"PR title"`) {
		t.Errorf("pr-titles: %d %s", w.Code, w.Body)
	}
	if prs.Load() != 60 {
		t.Errorf("%d PR requests above the limit", prs.Load())
	}
	// Links count on their own.
	for i := range 4 {
		var body []string
		for j := range 20 {
			body = append(body, fmt.Sprintf(`"https://example.com/%d"`, 20*i+j))
		}
		w := request(h, "POST", "/api/link-previews", `{"urls":[`+strings.Join(body, ",")+`]}`)
		want := `"ok":true`
		if i == 3 {
			want = `"ok":false`
		}
		if w.Code != 200 || strings.Count(w.Body.String(), want) != 20 {
			t.Errorf("batch %d: %d %s", i, w.Code, w.Body)
		}
	}
	if pages.Load() != 60 {
		t.Errorf("%d pages", pages.Load())
	}
	m.users[0].Role = RoleAdmin
	if w := request(h, "GET", fmt.Sprintf("/api/items/%d", last.ID), ""); !strings.Contains(w.Body.String(), "PR title") || prs.Load() != 70 {
		t.Errorf("admin: %s, %d requests", w.Body, prs.Load())
	}
}

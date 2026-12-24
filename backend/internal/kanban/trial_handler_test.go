package kanban

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// trialRepo has the five columns every new project gets; the ones of fresh() are fewer.
func trialRepo() *memoryRepo {
	m := fresh()
	m.columns = nil
	for i, name := range defaultColumnNames {
		m.columns = append(m.columns, Column{ID: int64(i + 1), Name: name, Position: i})
	}
	return m
}

func openTrials(r Repository, opts ...Option) http.Handler {
	return NewHandler(r, append([]Option{WithTrial(TrialConfig{Enabled: true, PerDay: 50})}, opts...)...)
}

func trialFrom(h http.Handler, ip, body string) *httptest.ResponseRecorder {
	return trialWith(context.Background(), h, ip, body)
}

func trialWith(ctx context.Context, h http.Handler, ip, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r := httptest.NewRequestWithContext(ctx, "POST", "/api/auth/trial", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Real-IP", ip)
	h.ServeHTTP(w, r)
	return w
}

type startedTrial struct {
	session string
	user    UserPublic
	project int64
}

func mustStartTrial(t *testing.T, h http.Handler, ip string) startedTrial {
	t.Helper()
	w := trialFrom(h, ip, `{}`)
	s := startedTrial{session: sessionCookieOf(w)}
	if w.Code != 201 || s.session == "" || json.Unmarshal(w.Body.Bytes(), &s.user) != nil {
		t.Fatal(w.Code, w.Body)
	}
	var projects []Project
	list := requestWithCookie(h, "GET", "/api/projects", "", s.session)
	var body struct{ Projects []Project }
	if json.Unmarshal(list.Body.Bytes(), &projects) != nil {
		if err := json.Unmarshal(list.Body.Bytes(), &body); err != nil {
			t.Fatal(list.Code, list.Body)
		}
		projects = body.Projects
	}
	if len(projects) != 1 || projects[0].Name != trialProjectName {
		t.Fatalf("projects of the trial: %s", list.Body)
	}
	s.project = projects[0].ID
	return s
}

func TestTrialIsOffByDefault(t *testing.T) {
	m := trialRepo()
	users := len(m.users)
	h := NewHandler(m)
	wantRefusal(t, trialFrom(h, "192.0.2.1", `not json`), 403, "trial_disabled")
	if len(m.users) != users {
		t.Fatal("a user was created")
	}
	if w := requestAnon(h, "GET", "/api/public-config", ""); strings.Contains(w.Body.String(), "trial") {
		t.Fatal(w.Body)
	}
	if w := requestAnon(openTrials(m), "GET", "/api/public-config", ""); !strings.Contains(w.Body.String(), `"trial":true`) {
		t.Fatal(w.Body)
	}
}

func TestTrialStartsWithTheSample(t *testing.T) {
	log := withAuditLog(t)
	m := trialRepo()
	now := time.Now().UTC()
	h := openTrials(m, WithClock(func() time.Time { return now }))
	s := mustStartTrial(t, h, "192.0.2.1")
	ends := now.Add(24 * time.Hour).Format(time.RFC3339)
	if s.user.TrialEndsAt != ends || s.user.Role != RoleMember || s.user.DisplayName != "お試し" || !strings.HasPrefix(s.user.LoginName, "trial-") {
		t.Fatalf("%+v", s.user)
	}
	if n := m.revisionBumps.Load(); n != 0 {
		t.Errorf("the start bumped the board revision %d times", n)
	}
	if me := requestWithCookie(h, "GET", "/api/auth/me", "", s.session); me.Code != 200 || !strings.Contains(me.Body.String(), `"trialEndsAt":"`+ends+`"`) {
		t.Fatal(me.Code, me.Body)
	}
	if me := request(h, "GET", "/api/auth/me", ""); strings.Contains(me.Body.String(), "trialEndsAt") {
		t.Errorf("an admin has an end: %s", me.Body)
	}
	if got := len(m.cards); got != len(trialItems) {
		t.Errorf("%d items", got)
	}
	board := requestWithCookie(h, "GET", fmt.Sprintf("/api/board?projectId=%d", s.project), "", s.session)
	if board.Code != 200 || !strings.Contains(board.Body.String(), trialItems[0].title) {
		t.Error("the sample is not on the board", board.Code)
	}
	if list := requestWithCookie(h, "GET", "/api/users", "", s.session); !strings.Contains(list.Body.String(), s.user.LoginName) {
		t.Errorf("the trial does not see itself: %s", list.Body)
	}
	if list := request(h, "GET", "/api/users", ""); list.Code != 200 || strings.Contains(list.Body.String(), "trial-") {
		t.Errorf("an admin sees the trial: %s", list.Body)
	}
	if countAuditEvent(log.String(), "auth.trial", "success") != 1 || !strings.Contains(log.String(), `"auth_method":"trial"`) {
		t.Errorf("log: %s", log)
	}
}

func TestTrialRefusals(t *testing.T) {
	log := withAuditLog(t)
	wantMessage := func(w *httptest.ResponseRecorder, status int, code, message string) {
		t.Helper()
		wantRefusal(t, w, status, code)
		if got := decodeError(t, w).Message; got != message {
			t.Errorf("message %q", got)
		}
	}
	m := trialRepo()
	h := NewHandler(m, WithTrial(TrialConfig{Enabled: true, PerDay: 6}))
	for range 6 { // not counted
		if w := trialFrom(h, "2001:db8::1", `{"role":"admin"}`); w.Code != 400 {
			t.Fatal(w.Code, w.Body)
		}
	}
	for i := range 5 {
		mustStartTrial(t, h, fmt.Sprintf("2001:db8::%d", i+1))
	}
	wantMessage(trialFrom(h, "2001:db8::99", `{}`), 429, "trial_network_limit", "このネットワークからのお試しは、1日の上限に達しました。明日以降にお試しください。")
	mustStartTrial(t, h, "192.0.2.1")
	wantMessage(trialFrom(h, "192.0.2.2", `{}`), 429, "trial_daily_limit", "本日のお試しの受け付けは終了しました。明日以降にお試しください。")
	busy := openTrials(trialRepo(), func(h *handler) { h.trials.begin(rateLimitIPBucket("192.0.2.3")) })
	wantMessage(trialFrom(busy, "192.0.2.3", `{}`), 503, "trial_busy", "お試しの準備が混み合っています。少し待ってから、もう一度お試しください。")
	mustStartTrial(t, busy, "192.0.2.4")
	wantRefusal(t, trialFrom(openTrials(trialSpy{memoryRepo: trialRepo(), startErr: fmt.Errorf("wrapped: %w", ErrTrialBusy)}), "192.0.2.1", `{}`), 503, "trial_busy")
	for _, code := range []string{"trial_network_limit", "trial_daily_limit", "trial_busy"} {
		if !strings.Contains(log.String(), `"reason":"`+code+`"`) {
			t.Errorf("%s is not logged", code)
		}
	}
}

func TestTrialFromAnotherOriginIsRefused(t *testing.T) {
	m := trialRepo()
	users := len(m.users)
	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/api/auth/trial", strings.NewReader(`{}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "https://evil.example")
	openTrials(m).ServeHTTP(w, r)
	if w.Code != 403 || len(m.users) != users || len(w.Result().Cookies()) != 0 {
		t.Fatal(w.Code, w.Body, len(m.users))
	}
}

// trialSpy fails the steps of a start as told and looks at the context they get.
type trialSpy struct {
	*memoryRepo
	startErr, purgeErr, sprintErr error
	entered, release              chan struct{} // the start waits for release, when set
	left                          *atomic.Int64 // time left for the last step
}

func (s trialSpy) StartTrial(ctx context.Context, bucket string, quota AccountQuota, now time.Time) (User, error) {
	if s.entered != nil {
		close(s.entered)
		<-s.release
	}
	if err := errors.Join(s.startErr, ctx.Err()); err != nil {
		return User{}, err
	}
	return s.memoryRepo.StartTrial(ctx, bucket, quota, now)
}

func (s trialSpy) PurgeTrials(ctx context.Context, endedBy *time.Time, max int) (int64, error) {
	if s.purgeErr != nil {
		return 0, s.purgeErr
	}
	return s.memoryRepo.PurgeTrials(ctx, endedBy, max)
}

func (s trialSpy) CreateSprint(ctx context.Context, in SprintCreateInput) (Sprint, error) {
	if s.left != nil {
		until, _ := ctx.Deadline()
		s.left.Store(int64(time.Until(until)))
	}
	if err := errors.Join(s.sprintErr, ctx.Err()); err != nil {
		return Sprint{}, err
	}
	return s.memoryRepo.CreateSprint(ctx, in)
}

func TestTrialsOfOneNetworkDoNotStartTogether(t *testing.T) {
	spy := trialSpy{memoryRepo: trialRepo(), entered: make(chan struct{}), release: make(chan struct{})}
	h := openTrials(spy)
	first := make(chan *httptest.ResponseRecorder)
	go func() { first <- trialFrom(h, "2001:db8::1", `{}`) }()
	<-spy.entered
	wantRefusal(t, trialFrom(h, "2001:db8::2", `{}`), 503, "trial_busy")
	close(spy.release)
	if w := <-first; w.Code != 201 {
		t.Fatal(w.Code, w.Body)
	}
}

// Hanging up must not be a way around the limits.
func TestTrialGoesOnWithoutTheClient(t *testing.T) {
	left := new(atomic.Int64)
	m := trialRepo()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	trialWith(ctx, openTrials(trialSpy{memoryRepo: m, left: left}), "192.0.2.1", `{}`)
	if len(m.trials) != 1 || len(m.cards) != len(trialItems) || len(m.sprints) != 1 {
		t.Errorf("%d trials, %d items, %d sprints", len(m.trials), len(m.cards), len(m.sprints))
	}
	if d := time.Duration(left.Load()); d <= 0 || d > 20*time.Second {
		t.Errorf("time left %v", d)
	}
}

func TestTrialWithoutItsSampleCounts(t *testing.T) {
	m := trialRepo()
	h := NewHandler(trialSpy{memoryRepo: m, sprintErr: errors.New("down")}, WithTrial(TrialConfig{Enabled: true, PerDay: 1}))
	if w := trialFrom(h, "192.0.2.1", `{}`); w.Code != 500 || len(w.Result().Cookies()) != 0 {
		t.Fatal(w.Code, w.Body)
	}
	if len(m.trials) != 1 {
		t.Fatal("the account is gone")
	}
	wantRefusal(t, trialFrom(h, "192.0.2.2", `{}`), 429, "trial_daily_limit")
}

func TestTrialStartsThoughThePurgeFails(t *testing.T) {
	log := withAuditLog(t)
	if w := trialFrom(openTrials(trialSpy{memoryRepo: trialRepo(), purgeErr: errors.New("down")}), "192.0.2.1", `{}`); w.Code != 201 {
		t.Fatal(w.Code, w.Body)
	}
	if !strings.Contains(log.String(), "purge trials before a new one") {
		t.Error("the failure is not logged")
	}
}

func TestTrialEnds(t *testing.T) {
	m := trialRepo()
	start := time.Now().UTC().Truncate(time.Second)
	now := start
	h := openTrials(m, WithClock(func() time.Time { return now }))
	s := mustStartTrial(t, h, "192.0.2.1")
	for _, tc := range []struct {
		after time.Duration
		want  int
	}{{24*time.Hour - time.Microsecond, 200}, {24 * time.Hour, 401}} {
		now = start.Add(tc.after)
		if w := requestWithCookie(h, "GET", "/api/projects", "", s.session); w.Code != tc.want {
			t.Errorf("after %v: %d, want %d", tc.after, w.Code, tc.want)
		}
	}
}

func TestTurningTrialsOffStopsThem(t *testing.T) {
	m := trialRepo()
	s := mustStartTrial(t, openTrials(m), "192.0.2.1")
	off := NewHandler(m)
	for _, path := range []string{"/api/projects", "/api/auth/me"} {
		if w := requestWithCookie(off, "GET", path, "", s.session); w.Code != 401 {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
	if w := request(off, "GET", "/api/projects", ""); w.Code != 200 {
		t.Errorf("an admin is stopped too: %d", w.Code)
	}
}

func TestPurgeTrialsRoute(t *testing.T) {
	m := trialRepo()
	now := time.Now().UTC()
	m.putSession(Session{ID: HandlerTestSessionID, UserID: 1, ExpiresAt: now.AddDate(1, 0, 0)})
	clock := WithClock(func() time.Time { return now })
	on := openTrials(m, clock)
	mustStartTrial(t, on, "192.0.2.1")
	now = now.Add(23 * time.Hour)
	s := mustStartTrial(t, on, "192.0.2.2")
	now = now.Add(time.Hour)
	const path = "/api/trials/purge"
	if w := requestAnon(on, "POST", path, ""); w.Code != 403 {
		t.Errorf("anyone may purge: %d", w.Code)
	}
	if w := requestWithCookie(on, "POST", path, "", s.session); w.Code != 403 {
		t.Errorf("a trial may purge: %d", w.Code)
	}
	want := func(w *httptest.ResponseRecorder, body string) {
		t.Helper()
		if w.Code != 200 || strings.TrimSpace(w.Body.String()) != body {
			t.Fatal(w.Code, w.Body)
		}
	}
	want(requestScheduler(on, "POST", path, ""), `{"purged":1}`)
	want(request(on, "POST", path, ""), `{"purged":0}`)
	want(requestScheduler(NewHandler(m, clock), "POST", path, ""), `{"purged":1}`) // off: also those that have time left
	if w := requestScheduler(openTrials(trialSpy{memoryRepo: m, purgeErr: errors.New("down")}), "POST", path, ""); w.Code != 500 {
		t.Errorf("a failure answers %d", w.Code)
	}
}

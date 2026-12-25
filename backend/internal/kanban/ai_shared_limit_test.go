package kanban

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const (
	sharedRefusedTrial = "今日は、会員登録した人とお試しの人が使える AI の件数（全員の合計）に達しました。"
	sharedRefused      = sharedRefusedTrial + "12月25日0時（日本時間）から、また使えます。"
)

// withDailyLimits sets the daily limits and leaves the rate limiter of the fixture alone.
func withDailyLimits(own, shared int) Option {
	return func(h *handler) {
		h.aiDailyLimits = map[AIDailyKind]int{AIDailyChat: own, AIDailyFormat: own}
		h.sharedAILimit = shared
	}
}

// Who is who in sharedFixture. The session of the sign-up is that of the dailyFixture.
const (
	sharedSignUp int64 = 2
	sharedTrial  int64 = 3
	sharedAdded  int64 = 4
)

// sharedFixture is a dailyFixture whose member signed up, with a trial and a member an admin added beside them.
type sharedFixture struct {
	*dailyFixture
	sessions map[int64]string
}

func newSharedFixture(t *testing.T, own, shared int, opts ...Option) sharedFixture {
	t.Helper()
	mem := fresh()
	return newSharedFixtureOn(t, mem, mem, own, shared, opts...)
}

func newSharedFixtureOn(t *testing.T, repo Repository, mem *memoryRepo, own, shared int, opts ...Option) sharedFixture {
	t.Helper()
	d := newDailyFixture(t, repo, mem, append([]Option{withDailyLimits(own, shared), WithTrial(TrialConfig{Enabled: true, PerDay: 50})}, opts...)...)
	f := sharedFixture{d, map[int64]string{1: HandlerTestSessionID, sharedSignUp: d.session}}
	for id, name := range map[int64]string{sharedTrial: "trial", sharedAdded: "added"} {
		mem.users = append(mem.users, User{ID: id, LoginName: name, DisplayName: name, Role: RoleMember})
		mem.putSession(Session{ID: name, UserID: id, ExpiresAt: dailyNoon.AddDate(1, 0, 0)})
		f.sessions[id] = name
	}
	asTrial(mem, sharedTrial, dailyNoon)
	mem.signups = append(mem.signups, memorySignUp{userID: sharedSignUp})
	return f
}

func (f sharedFixture) postAs(user int64, rt dailyRoute) *httptest.ResponseRecorder {
	return requestWithCookie(f.h, "POST", rt.path, rt.body, f.sessions[user])
}

func (f sharedFixture) shared() int {
	used, _ := f.repo.SharedAIUses(context.Background(), tokyoDay(f.now))
	return used
}

// ownUses is how many uses the user has in their own limits today, all kinds together.
func (f sharedFixture) ownUses(user int64) (n int) {
	uses, _ := f.repo.AIDailyUses(context.Background(), user, tokyoDay(f.now))
	for _, used := range uses {
		n += used
	}
	return n
}

func wantLimitRefusal(t *testing.T, w *httptest.ResponseRecorder, code, message string) {
	t.Helper()
	if got := decodeError(t, w); w.Code != 429 || got.Code != code || got.Message != message {
		t.Fatalf("got %d %s, want %s %q", w.Code, w.Body, code, message)
	}
}

func TestSharedAILimitStopsOnlyThoseWhoCameByThemselves(t *testing.T) {
	for i := range 4 {
		for first, second := range map[int64]int64{sharedSignUp: sharedTrial, sharedTrial: sharedSignUp} {
			f := newSharedFixture(t, 20, 1)
			rt := f.routes()[i]
			t.Run(fmt.Sprintf("%s, user %d first", rt.name, first), func(t *testing.T) {
				if w := f.postAs(first, rt); w.Code != rt.ok || f.shared() != 1 {
					t.Fatalf("first use: %d %s, counted %d", w.Code, w.Body, f.shared())
				}
				calls := f.modelCalls()
				messages := map[int64]string{sharedSignUp: sharedRefused, sharedTrial: sharedRefusedTrial}
				wantLimitRefusal(t, f.postAs(second, rt), "ai_shared_daily_limit", messages[second])
				wantLimitRefusal(t, f.postAs(first, rt), "ai_shared_daily_limit", messages[first])
				if f.modelCalls() != calls {
					t.Fatal("the model was called")
				}
				for _, user := range []int64{1, sharedAdded} {
					if w := f.postAs(user, rt); w.Code != rt.ok {
						t.Fatalf("user %d: %d %s", user, w.Code, w.Body)
					}
				}
				if f.shared() != 1 {
					t.Fatalf("counted %d", f.shared())
				}
			})
		}
	}
}

func TestSharedAILimitWithoutLimitsOfTheirOwn(t *testing.T) {
	for i := range 4 {
		f := newSharedFixture(t, 0, 1)
		rt := f.routes()[i]
		if w := f.postAs(sharedSignUp, rt); w.Code != rt.ok {
			t.Fatalf("%s: %d %s", rt.name, w.Code, w.Body)
		}
		wantLimitRefusal(t, f.postAs(sharedSignUp, rt), "ai_shared_daily_limit", sharedRefused)
	}
}

func TestNoSharedAILimit(t *testing.T) {
	f := newSharedFixture(t, 0, 0)
	f.repo.signedUpErr = errors.New("asked for nothing")
	for range 2 {
		for _, rt := range f.routes() {
			if w := f.postAs(sharedSignUp, rt); w.Code != rt.ok || f.shared() != 0 {
				t.Fatalf("%s: %d %s, counted %d", rt.name, w.Code, w.Body, f.shared())
			}
		}
	}
}

func TestSharedAILimitComesAfterTheirOwn(t *testing.T) {
	f := newSharedFixture(t, 1, 1)
	chat := f.routes()[0]
	f.postAs(sharedSignUp, chat)
	wantLimitRefusal(t, f.postAs(sharedSignUp, chat), "ai_daily_limit", dailyChatRefused)

	f = newSharedFixture(t, 1, 5)
	f.postAs(sharedSignUp, chat)
	wantCode(t, f.postAs(sharedSignUp, chat), 429, "ai_daily_limit")
	if f.shared() != 1 {
		t.Fatalf("a use refused by their own limit was counted: %d", f.shared())
	}
}

func TestSharedAILimitRefusalKeepsTheOtherCounts(t *testing.T) {
	f := newSharedFixture(t, 5, 2)
	for i, rt := range f.routes() {
		f.repo.aiDaily, f.repo.aiShared = nil, aiDailyRow{}
		f.postAs(sharedSignUp, rt)
		f.postAs(sharedTrial, rt)
		_, before := f.limiter.counts()
		for range 2 {
			wantCode(t, f.postAs(sharedSignUp, rt), 429, "ai_shared_daily_limit")
			if f.ownUses(sharedSignUp) != 1 || f.shared() != 2 {
				t.Fatalf("route %d: own %d, shared %d", i, f.ownUses(sharedSignUp), f.shared())
			}
		}
		if _, released := f.limiter.counts(); released != before+2 {
			t.Fatalf("route %d: %d rate limit slots given back, want 2", i, released-before)
		}
	}
}

func TestSharedAILimitGivesBackUsesThatNeverReachTheModel(t *testing.T) {
	for _, own := range []int{5, 0} {
		for i := range 4 {
			f := newSharedFixture(t, own, 5, func(h *handler) { h.slots = make(chan struct{}) })
			wantCode(t, f.postAs(sharedSignUp, f.routes()[i]), 429, "ai_busy")
			if f.shared() != 0 || f.ownUses(sharedSignUp) != 0 {
				t.Errorf("own limit %d, route %d: own %d, shared %d", own, i, f.ownUses(sharedSignUp), f.shared())
			}
		}
		mem := fresh()
		f := newSharedFixtureOn(t, &errRepo{memoryRepo: mem, colErr: errors.New("db")}, mem, own, 5)
		if w := f.postAs(sharedSignUp, f.routes()[3]); w.Code != 500 || f.shared() != 0 {
			t.Errorf("own limit %d, no column: %d, shared %d", own, w.Code, f.shared())
		}
	}
}

func TestSharedAILimitCountsFailedModelCalls(t *testing.T) {
	f := newSharedFixture(t, 5, 5)
	f.formatter.fn = func(context.Context, Draft) (RefinedItem, int64, int64, error) {
		return RefinedItem{}, 0, 0, errors.New("upstream")
	}
	wantCode(t, f.postAs(sharedSignUp, f.routes()[2]), 502, "ai_failed")
	if f.shared() != 1 {
		t.Fatalf("counted %d", f.shared())
	}
}

// oneReleaseFails fails to give back the use of one of the two limits.
type oneReleaseFails struct {
	*memoryRepo
	shared bool
}

func (r oneReleaseFails) ReleaseAIDailyUse(ctx context.Context, user int64, kind AIDailyKind, day string) error {
	if !r.shared {
		return errors.New("db")
	}
	return r.memoryRepo.ReleaseAIDailyUse(ctx, user, kind, day)
}

func (r oneReleaseFails) ReleaseSharedAIUse(ctx context.Context, day string) error {
	if r.shared {
		return errors.New("db")
	}
	return r.memoryRepo.ReleaseSharedAIUse(ctx, day)
}

func TestSharedAILimitReleasesEachLimitOnItsOwnAndAfterTheClientIsGone(t *testing.T) {
	mem := fresh()
	mem.signups = []memorySignUp{{userID: 2}}
	for name, c := range map[string]struct {
		repo              Repository
		ownUse, sharedUse int
	}{
		"both":         {mem, 0, 0},
		"own fails":    {oneReleaseFails{mem, false}, 1, 0},
		"shared fails": {oneReleaseFails{mem, true}, 0, 1},
	} {
		t.Run(name, func(t *testing.T) {
			mem.aiDaily, mem.aiShared = nil, aiDailyRow{}
			h := handler{repo: c.repo, aiDailyLimits: map[AIDailyKind]int{AIDailyChat: 5}, sharedAILimit: 5}
			r := admissionRequest(2)
			ctx, cancel := context.WithCancel(r.Context())
			use, ok := h.reserveAIUse(httptest.NewRecorder(), r.WithContext(ctx), AIDailyChat, aiChatError)
			if !ok || mem.aiShared.used != 1 {
				t.Fatalf("not reserved: %+v", mem.aiShared)
			}
			cancel()
			use.release()
			if own := mem.aiDaily[aiDailyKey{2, AIDailyChat}].used; own != c.ownUse || mem.aiShared.used != c.sharedUse {
				t.Fatalf("left: own %d, shared %d", own, mem.aiShared.used)
			}
		})
	}
}

func TestSharedAILimitCountsTheDayOfTheUse(t *testing.T) {
	late := time.Date(2026, 12, 23, 23, 0, 0, 0, tokyo)
	start := func(slots chan struct{}) sharedFixture {
		f := newSharedFixture(t, 5, 5, func(h *handler) { h.slots = slots })
		asTrial(f.repo, sharedTrial, late)
		f.now = late.Add(2 * time.Hour)
		return f
	}
	f := start(make(chan struct{}, 1))
	if w := f.postAs(sharedTrial, f.routes()[0]); w.Code != 200 || f.shared() != 1 || f.repo.aiShared.day != "2026-12-24" {
		t.Fatalf("%d %s, counted %+v", w.Code, w.Body, f.repo.aiShared)
	}
	f = start(make(chan struct{})) // no slot: the use is given back
	wantCode(t, f.postAs(sharedTrial, f.routes()[0]), 429, "ai_busy")
	if f.shared() != 0 {
		t.Fatalf("counted %+v", f.repo.aiShared)
	}

	// The day starts at midnight in Tokyo, not in UTC.
	f = newSharedFixture(t, 5, 1)
	chat := f.routes()[0]
	f.postAs(sharedSignUp, chat)
	f.now = time.Date(2026, 12, 24, 14, 59, 59, 0, time.UTC)
	wantLimitRefusal(t, f.postAs(sharedSignUp, chat), "ai_shared_daily_limit", sharedRefused)
	f.now = f.now.Add(time.Second)
	if w := f.postAs(sharedSignUp, chat); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	f.now = time.Date(2026, 12, 31, 23, 0, 0, 0, tokyo)
	f.postAs(sharedSignUp, chat)
	wantLimitRefusal(t, f.postAs(sharedSignUp, chat), "ai_shared_daily_limit", sharedRefusedTrial+"1月1日0時（日本時間）から、また使えます。")
}

func TestSharedAILimitLeavesOutASignUpWhoBecameAdmin(t *testing.T) {
	f := newSharedFixture(t, 5, 1)
	chat := f.routes()[0]
	f.postAs(sharedTrial, chat)
	for i := range f.repo.users {
		if f.repo.users[i].ID == sharedSignUp {
			f.repo.users[i].Role = RoleAdmin
		}
	}
	if w := f.postAs(sharedSignUp, chat); w.Code != 200 || f.shared() != 1 {
		t.Fatalf("%d %s, counted %d", w.Code, w.Body, f.shared())
	}
	if got := f.creditsDaily(t, f.session); got != `null` {
		t.Error(got)
	}
}

func TestSharedAILimitStorageFailures(t *testing.T) {
	for name, breakIt := range map[string]func(*memoryRepo){
		"who the caller is": func(m *memoryRepo) { m.signedUpErr = errors.New("db") },
		"the count":         func(m *memoryRepo) { m.aiSharedErr = errors.New("db") },
	} {
		t.Run(name, func(t *testing.T) {
			f := newSharedFixture(t, 5, 5)
			breakIt(f.repo)
			for _, rt := range f.routes() {
				if w := f.postAs(sharedSignUp, rt); w.Code != 500 {
					t.Errorf("%s: %d %s", rt.name, w.Code, w.Body)
				}
			}
			if _, released := f.limiter.counts(); released != 4 || f.modelCalls() != 0 || f.ownUses(sharedSignUp) != 0 {
				t.Errorf("rate limit slots back %d, model calls %d, own uses %d", released, f.modelCalls(), f.ownUses(sharedSignUp))
			}
			if w := requestWithCookie(f.h, "GET", "/api/ai/credits", "", f.session); w.Code != 500 {
				t.Errorf("credits: %d %s", w.Code, w.Body)
			}
		})
	}
	// Nobody asks whether an admin or a trial signed up.
	f := newSharedFixture(t, 5, 5)
	f.repo.signedUpErr = errors.New("db")
	for _, user := range []int64{1, sharedTrial} {
		if w := f.postAs(user, f.routes()[0]); w.Code != 200 {
			t.Errorf("user %d: %d %s", user, w.Code, w.Body)
		}
	}
	f.repo.signedUpErr, f.repo.aiSharedErr = nil, errors.New("db")
	if w := requestWithCookie(f.h, "GET", "/api/ai/credits", "", HandlerTestSessionID); w.Code != 500 {
		t.Errorf("credits of the admin: %d %s", w.Code, w.Body)
	}
}

func TestSharedAIUseIsWorthAWarning(t *testing.T) {
	for limit, want := range map[int][]int{1: {1}, 3: {3}, 10: {8, 10}, 11: {9, 11}, 200: {160, 200}} {
		var got []int
		for used := 1; used <= limit; used++ {
			if sharedAIUseIsWorthAWarning(used, limit) {
				got = append(got, used)
			}
		}
		if len(got) != len(want) || got[0] != want[0] || got[len(got)-1] != want[len(want)-1] {
			t.Errorf("limit %d: %v, want %v", limit, got, want)
		}
	}
}

func TestSharedAILimitWarnsTheAdmin(t *testing.T) {
	logs := captureLogs(t)
	f := newSharedFixture(t, 0, 5)
	for range 7 {
		f.postAs(sharedSignUp, f.routes()[0])
	}
	var lines []string
	for line := range strings.Lines(logs.String()) {
		if strings.Contains(line, "shared ai daily limit") {
			lines = append(lines, line)
		}
	}
	if len(lines) != 2 || !strings.Contains(lines[0], `level=WARN msg="shared ai daily limit" used=4 limit=5`) || !strings.Contains(lines[1], "used=5 limit=5") {
		t.Fatalf("%q", lines)
	}
}

func TestAICreditsSharedLimit(t *testing.T) {
	const reset = `"resetAt":"2026-12-25T00:00:00+09:00"`
	f := newSharedFixture(t, 0, 2)
	want := func(user int64, want string) {
		t.Helper()
		if got := f.creditsDaily(t, f.sessions[user]); got != want {
			t.Errorf("user %d\ngot  %s\nwant %s", user, got, want)
		}
	}
	f.postAs(sharedSignUp, f.routes()[0])
	want(sharedSignUp, `{`+reset+`,"chat":null,"format":null,"sharedUsedUp":false}`)
	f.postAs(sharedSignUp, f.routes()[0])
	want(sharedSignUp, `{`+reset+`,"chat":null,"format":null,"sharedUsedUp":true}`)
	want(sharedTrial, `{"resetAt":"","chat":{"limit":3,"used":0,"remaining":3},"format":{"limit":3,"used":0,"remaining":3},"sharedUsedUp":true}`)
	want(sharedAdded, `null`)
	want(1, `null`)

	f = newSharedFixture(t, 5, 1)
	f.postAs(sharedTrial, f.routes()[0])
	want(sharedAdded, `{`+reset+`,"chat":{"limit":5,"used":0,"remaining":5},"format":{"limit":5,"used":0,"remaining":5},"sharedUsedUp":false}`)
}

func TestAICreditsSelfSignUpDaily(t *testing.T) {
	quota := func(w *httptest.ResponseRecorder) string {
		t.Helper()
		return creditsField(t, w, "selfSignUpDaily")
	}
	credits := func(f sharedFixture, user int64) string {
		t.Helper()
		return quota(requestWithCookie(f.h, "GET", "/api/ai/credits", "", f.sessions[user]))
	}
	closed := []Option{WithTrial(TrialConfig{})}
	for name, c := range map[string]struct {
		limit, used int
		opts        []Option
		want        string
	}{
		"only trials are open":           {200, 0, nil, `{"limit":200,"used":0,"remaining":200}`},
		"only sign-up is open":           {200, 0, append(closed, WithSignUp(SignUpConfig{Enabled: true, PerDay: 1})), `{"limit":200,"used":0,"remaining":200}`},
		"closed, nobody came":            {200, 0, closed, `null`},
		"closed, but someone is there":   {200, 1, closed, `{"limit":200,"used":1,"remaining":199}`},
		"no limit":                       {0, 1, nil, `null`},
		"the limit was lowered in a day": {2, 3, nil, `{"limit":2,"used":3,"remaining":0}`},
	} {
		t.Run(name, func(t *testing.T) {
			f := newSharedFixture(t, 5, c.limit, c.opts...)
			f.repo.aiShared = aiDailyRow{day: "2026-12-24", used: c.used}
			if got := credits(f, 1); got != c.want {
				t.Errorf("admin: %s, want %s", got, c.want)
			}
			if got := quota(request(f.h, "PUT", "/api/ai/credits", `{"limitTokens":null}`)); got != c.want {
				t.Errorf("admin, after a change: %s, want %s", got, c.want)
			}
			for _, user := range []int64{sharedSignUp, sharedAdded} {
				if got := credits(f, user); got != `null` {
					t.Errorf("user %d sees %s", user, got)
				}
			}
		})
	}
	if got := credits(newSharedFixture(t, 5, 5), sharedTrial); got != `null` {
		t.Errorf("a trial sees %s", got)
	}
}

func TestSharedAILimitFollowsAILimits(t *testing.T) {
	selfSignUpDaily := func(opts ...Option) string {
		t.Helper()
		opts = append(opts, WithTrial(TrialConfig{Enabled: true, PerDay: 1}))
		return creditsField(t, request(NewHandler(fresh(), opts...), "GET", "/api/ai/credits", ""), "selfSignUpDaily")
	}
	if got := selfSignUpDaily(); got != `{"limit":200,"used":0,"remaining":200}` {
		t.Errorf("default: %s", got)
	}
	limits := DefaultAILimits()
	limits.SelfSignUpPerDay = 7
	if got := selfSignUpDaily(WithAILimits(limits)); got != `{"limit":7,"used":0,"remaining":7}` {
		t.Errorf("from the environment: %s", got)
	}
}

func TestSharedAILimitOnAStreamAndWithAnAPIKey(t *testing.T) {
	f := newSharedFixture(t, 20, 1)
	chat := f.routes()[1]
	key, _ := seedAPIKey(t, f.repo, sharedSignUp, "key")
	if w := requestWithAPIKey(f.h, "POST", chat.path, chat.body, key); w.Code != chat.ok || f.shared() != 1 {
		t.Fatalf("with a key: %d %s, counted %d", w.Code, w.Body, f.shared())
	}
	calls := f.modelCalls()
	wantLimitRefusal(t, requestWithAPIKey(f.h, "POST", chat.path, chat.body, key), "ai_shared_daily_limit", sharedRefused)
	stream := requestWithCookie(f.h, "POST", chat.path+"?stream=1", chat.body, f.sessions[sharedSignUp])
	wantLimitRefusal(t, stream, "ai_shared_daily_limit", sharedRefused)
	if ct := stream.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("content type %q", ct)
	}
	if f.modelCalls() != calls {
		t.Error("the model was called")
	}
}

// leaveOnReserve makes the caller leave while the shared count is being taken. As MySQL does, it
// finishes the count anyway, and a caller that stopped waiting only gets the error.
type leaveOnReserve struct {
	*memoryRepo
	leave context.CancelFunc
}

func (r leaveOnReserve) ReserveSharedAIUse(ctx context.Context, day string, limit int) (int, bool, error) {
	r.leave()
	used, ok, err := r.memoryRepo.ReserveSharedAIUse(context.Background(), day, limit)
	if ctx.Err() != nil {
		return 0, false, ctx.Err()
	}
	return used, ok, err
}

// chatAsSignUp is a chat request of the sign-up that ends with ctx.
func (f sharedFixture) chatAsSignUp(ctx context.Context) *http.Request {
	chat := f.routes()[1]
	r := httptest.NewRequestWithContext(ctx, "POST", chat.path, strings.NewReader(chat.body))
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: f.sessions[sharedSignUp]})
	return r
}

func TestSharedAILimitKeepsNoUseOfAClientThatLeft(t *testing.T) {
	mem := fresh()
	ctx, leave := context.WithCancel(t.Context())
	defer leave()
	f := newSharedFixtureOn(t, leaveOnReserve{mem, leave}, mem, 5, 5)
	f.h.ServeHTTP(httptest.NewRecorder(), f.chatAsSignUp(ctx))
	if ctx.Err() == nil {
		t.Fatal("the shared count was never taken")
	}
	tries, releases := f.limiter.counts()
	if f.shared() != 0 || f.ownUses(sharedSignUp) != 0 || tries != 1 || releases != 1 || f.modelCalls() != 0 {
		t.Fatalf("shared %d, own %d, rate %d/%d, model calls %d", f.shared(), f.ownUses(sharedSignUp), tries, releases, f.modelCalls())
	}
}

// sharedCountInMySQL keeps the shared count in MySQL and everything else in memory.
type sharedCountInMySQL struct {
	*memoryRepo
	db       MySQLRepository
	reserved chan struct{} // gets a value when a reservation starts
}

func (r sharedCountInMySQL) ReserveSharedAIUse(ctx context.Context, day string, limit int) (int, bool, error) {
	r.reserved <- struct{}{}
	return r.db.ReserveSharedAIUse(ctx, day, limit)
}

func (r sharedCountInMySQL) ReleaseSharedAIUse(ctx context.Context, day string) error {
	return r.db.ReleaseSharedAIUse(ctx, day)
}

// MySQL finishes an UPDATE whose client is gone, so a request that is cancelled while it waits for the
// row must not leave a use behind that nobody gives back.
func TestSharedAILimitKeepsNoUseOfAClientThatLeftMySQL(t *testing.T) {
	mem := fresh()
	db := MySQLRepository{DB: mysqlTestDB(t, "")}
	repo := sharedCountInMySQL{mem, db, make(chan struct{}, 1)}
	f := newSharedFixtureOn(t, repo, mem, 5, 5)
	lock, err := db.DB.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Rollback()
	const lockRow = `SELECT used FROM ai_self_signup_usage WHERE id = 1 FOR UPDATE`
	var used int
	if err := lock.QueryRow(lockRow).Scan(&used); err != nil {
		t.Fatal(err)
	}

	ctx, leave := context.WithCancel(t.Context())
	defer leave()
	r := f.chatAsSignUp(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		f.h.ServeHTTP(httptest.NewRecorder(), r)
	}()
	<-repo.reserved
	time.Sleep(200 * time.Millisecond) // the UPDATE now waits for the row
	leave()
	time.Sleep(200 * time.Millisecond)
	if err := lock.Commit(); err != nil {
		t.Fatal(err)
	}
	<-done
	// Waits for its turn after an UPDATE that is still queued.
	if err := db.DB.QueryRowContext(t.Context(), lockRow).Scan(&used); err != nil {
		t.Fatal(err)
	}
	if used != 0 || f.ownUses(sharedSignUp) != 0 || f.modelCalls() != 0 {
		t.Fatalf("shared %d, own %d, model calls %d", used, f.ownUses(sharedSignUp), f.modelCalls())
	}
}

package kanban

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

var dailyNoon = time.Date(2026, 12, 24, 12, 0, 0, 0, tokyo)

const (
	dailyChatRefused   = "AIに聞くのは1日1件までです。12月25日0時（日本時間）から、また使えます。"
	dailyFormatRefused = "AIでの校正と起票は、合わせて1日1件までです。12月25日0時（日本時間）から、また使えます。"
)

// dailyFixture is a server with a member, a limit of one use per kind, and models that count their calls.
type dailyFixture struct {
	repo      *memoryRepo
	h         http.Handler
	session   string
	now       time.Time
	limiter   *countingAIRateLimiter
	chatter   *fakeChatter
	project   *fakeProjectChatter
	formatter *fakeFormatter
	number    int64
}

func newDailyFixture(t *testing.T, repo Repository, mem *memoryRepo, opts ...Option) *dailyFixture {
	t.Helper()
	f := &dailyFixture{repo: mem, now: dailyNoon, limiter: &countingAIRateLimiter{allow: true}}
	f.session = memberSession(t, mem)
	mem.putSession(Session{ID: f.session, UserID: 2, ExpiresAt: dailyNoon.AddDate(1, 0, 0)})
	mem.putSession(Session{ID: HandlerTestSessionID, UserID: 1, ExpiresAt: dailyNoon.AddDate(1, 0, 0)})
	card, err := mem.CreateItem(t.Context(), ItemInput{ColumnID: 1, Title: "t", Description: "d"})
	if err != nil {
		t.Fatal(err)
	}
	f.number = card.Number
	f.chatter = &fakeChatter{fn: func(context.Context, string, []ChatTurn) (string, int64, int64, error) { return "ok", 1, 1, nil }}
	f.project = &fakeProjectChatter{fn: answers("ok", 1, 1)}
	f.formatter = &fakeFormatter{fn: ok("題名", "説明")}
	limits := DefaultAILimits()
	limits.ChatPerDay, limits.FormatPerDay = 1, 1
	f.h = NewHandler(repo, append([]Option{
		WithAILimits(limits), WithAIRateLimiter(f.limiter), WithItemFormatter(f.formatter),
		WithClock(func() time.Time { return f.now }),
		WithAIChat(f.chatter),
		WithProjectChatModels(ProjectChatModel{Provider: AIProviderClaude, Model: "claude-test", Chatter: f.project}),
	}, opts...)...)
	return f
}

func dailyMemory(t *testing.T, opts ...Option) *dailyFixture {
	t.Helper()
	mem := fresh()
	return newDailyFixture(t, mem, mem, opts...)
}

func (f *dailyFixture) modelCalls() int {
	f.chatter.mu.Lock()
	defer f.chatter.mu.Unlock()
	return f.chatter.calls + f.project.callCount() + f.formatter.callCount()
}

func (f *dailyFixture) used(kind AIDailyKind) int {
	uses, _ := f.repo.AIDailyUses(context.Background(), 2, tokyoDay(f.now))
	return uses[kind]
}

type dailyRoute struct {
	name, path, body, refused string
	kind                      AIDailyKind
	ok                        int
}

func (f *dailyFixture) routes() []dailyRoute {
	return []dailyRoute{
		{"item chat", aiChatPath(f.number), `{"message":"hi"}`, dailyChatRefused, AIDailyChat, 200},
		{"project chat", projectChatPath(1), `{"message":"hi"}`, dailyChatRefused, AIDailyChat, 200},
		{"proofread", "/api/items/proofread", `{"title":"下書きタイトルです"}`, dailyFormatRefused, AIDailyFormat, 200},
		{"refined", "/api/items/refined", `{"title":"下書きタイトルです"}`, dailyFormatRefused, AIDailyFormat, 201},
	}
}

func (f *dailyFixture) post(rt dailyRoute) *httptest.ResponseRecorder {
	return requestWithCookie(f.h, "POST", rt.path, rt.body, f.session)
}

func wantCode(t *testing.T, w *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if w.Code != status || decodeError(t, w).Code != code {
		t.Fatalf("got %d %s, want %d %s", w.Code, w.Body, status, code)
	}
}

// Every pair of routes of the same kind shares the limit; the other kind is not affected.
func TestAIDailyLimitRefusesEveryRoute(t *testing.T) {
	for first := range 4 {
		for second := range 4 {
			f := dailyMemory(t)
			a, b := f.routes()[first], f.routes()[second]
			t.Run(a.name+" then "+b.name, func(t *testing.T) {
				if w := f.post(a); w.Code != a.ok {
					t.Fatalf("first: %d %s", w.Code, w.Body)
				}
				w := f.post(b)
				if a.kind != b.kind {
					if w.Code != b.ok || f.modelCalls() != 2 {
						t.Fatalf("other kind: %d %s", w.Code, w.Body)
					}
					return
				}
				if msg := decodeError(t, w).Message; msg != b.refused {
					t.Errorf("message %q", msg)
				}
				wantCode(t, w, 429, "ai_daily_limit")
				if f.modelCalls() != 1 || f.used(b.kind) != 1 {
					t.Errorf("model calls %d, used %d", f.modelCalls(), f.used(b.kind))
				}
				if tries, releases := f.limiter.counts(); tries != 2 || releases != 1 {
					t.Errorf("rate reservation not given back: tries=%d releases=%d", tries, releases)
				}
			})
		}
	}
}

func TestAIDailyLimitStartsAgainAtMidnightInTokyo(t *testing.T) {
	f := dailyMemory(t)
	chat := f.routes()[1]
	f.now = time.Date(2026, 12, 31, 14, 59, 59, 0, time.UTC)
	if w := f.post(chat); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	w := f.post(chat)
	if msg := decodeError(t, w).Message; msg != "AIに聞くのは1日1件までです。1月1日0時（日本時間）から、また使えます。" {
		t.Fatalf("%d %q", w.Code, msg)
	}
	f.now = f.now.Add(time.Second)
	if w := f.post(chat); w.Code != 200 {
		t.Fatalf("after midnight: %d %s", w.Code, w.Body)
	}
}

func TestAIDailyLimitDoesNotCountRequestsThatNeverReachTheModel(t *testing.T) {
	full := func(h *handler) { h.slots = make(chan struct{}) }
	running := func(h *handler) { h.projectChats.begin(2) }
	for i := range 4 {
		t.Run("no free slot", func(t *testing.T) {
			f := dailyMemory(t, full)
			rt := f.routes()[i]
			wantCode(t, f.post(rt), 429, "ai_busy")
			if f.used(rt.kind) != 0 {
				t.Fatal("counted")
			}
		})
		t.Run("rate limit", func(t *testing.T) {
			f := dailyMemory(t)
			f.limiter.allow = false
			rt := f.routes()[i]
			wantCode(t, f.post(rt), 429, "ai_rate_limit")
			if f.used(rt.kind) != 0 {
				t.Fatal("counted")
			}
		})
		t.Run("shared credit limit comes first", func(t *testing.T) {
			f := dailyMemory(t)
			rt := f.routes()[i]
			f.post(rt)
			if err := f.repo.SetAICreditLimit(t.Context(), new(int64)); err != nil {
				t.Fatal(err)
			}
			wantCode(t, f.post(rt), 429, "ai_credit_limit")
			if f.used(rt.kind) != 1 {
				t.Fatal("counted")
			}
		})
		t.Run("no time left", func(t *testing.T) {
			f := dailyMemory(t)
			rt := f.routes()[i]
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			r := httptest.NewRequestWithContext(ctx, "POST", rt.path, strings.NewReader(rt.body))
			r.Header.Set("Content-Type", "application/json")
			r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: f.session})
			w := httptest.NewRecorder()
			f.h.ServeHTTP(w, r)
			wantCode(t, w, 502, "ai_failed")
			if f.used(rt.kind) != 0 || f.modelCalls() != 0 {
				t.Fatal("counted")
			}
		})
	}
	t.Run("the user's project chat still runs", func(t *testing.T) {
		f := dailyMemory(t, running)
		wantCode(t, f.post(f.routes()[1]), 429, "ai_busy")
		if f.used(AIDailyChat) != 0 {
			t.Fatal("counted")
		}
	})
	t.Run("column lookup fails", func(t *testing.T) {
		mem := fresh()
		f := newDailyFixture(t, &errRepo{memoryRepo: mem, colErr: errors.New("db")}, mem)
		if w := f.post(f.routes()[3]); w.Code != 500 || f.used(AIDailyFormat) != 0 {
			t.Fatalf("%d, used %d", w.Code, f.used(AIDailyFormat))
		}
	})
	t.Run("history lookup fails", func(t *testing.T) {
		mem := fresh()
		f := newDailyFixture(t, dailyHistoryFailRepo{mem}, mem)
		if w := f.post(f.routes()[0]); w.Code != 500 || f.used(AIDailyChat) != 0 {
			t.Fatalf("%d, used %d", w.Code, f.used(AIDailyChat))
		}
	})
}

type dailyHistoryFailRepo struct{ *memoryRepo }

func (dailyHistoryFailRepo) ListAIMessages(context.Context, int64) ([]AIMessage, error) {
	return nil, errors.New("db")
}

func TestAIDailyLimitCountsFailedModelCalls(t *testing.T) {
	f := dailyMemory(t)
	fail := errors.New("upstream")
	f.chatter.fn = func(context.Context, string, []ChatTurn) (string, int64, int64, error) { return "", 0, 0, fail }
	f.project.fn = func(context.Context, string, []ChatTurn, ToolRunner) (string, int64, int64, error) {
		return "", 0, 0, fail
	}
	f.formatter.fn = func(context.Context, Draft) (RefinedItem, int64, int64, error) { return RefinedItem{}, 0, 0, fail }
	for i := range 4 {
		rt := f.routes()[i]
		f.repo.aiDaily = nil
		wantCode(t, f.post(rt), 502, "ai_failed")
		if f.used(rt.kind) != 1 {
			t.Errorf("%s: used %d", rt.name, f.used(rt.kind))
		}
	}
}

// A refused project chat must not leave the user marked as having a running chat.
func TestAIDailyLimitFreesTheRunningProjectChat(t *testing.T) {
	f := dailyMemory(t)
	chat := f.routes()[1]
	f.post(chat)
	for range 2 {
		wantCode(t, f.post(chat), 429, "ai_daily_limit")
	}
}

func TestAIDailyLimitReleasesAfterTheClientIsGone(t *testing.T) {
	repo := fresh()
	h := handler{repo: repo, aiDailyLimits: map[AIDailyKind]int{AIDailyChat: 1}}
	r := admissionRequest(2)
	ctx, cancel := context.WithCancel(r.Context())
	use, ok := h.reserveAIUse(httptest.NewRecorder(), r.WithContext(ctx), AIDailyChat, aiChatError)
	if !ok || len(repo.aiDaily) != 1 {
		t.Fatalf("not reserved: %v", repo.aiDaily)
	}
	cancel()
	use.release()
	if uses, _ := repo.AIDailyUses(t.Context(), 2, tokyoDay(time.Now())); uses[AIDailyChat] != 0 {
		t.Fatalf("still counted: %v", uses)
	}
}

func TestAIDailyLimitExemptions(t *testing.T) {
	f := dailyMemory(t)
	for range 2 {
		for _, rt := range f.routes() {
			if w := request(f.h, "POST", rt.path, rt.body); w.Code != rt.ok {
				t.Fatalf("admin %s: %d %s", rt.name, w.Code, w.Body)
			}
		}
	}
	if len(f.repo.aiDaily) != 0 {
		t.Fatalf("admin counted: %v", f.repo.aiDaily)
	}

	f = dailyMemory(t, WithAILimits(AILimits{}))
	for range 2 {
		for _, rt := range f.routes() {
			if w := f.post(rt); w.Code != rt.ok {
				t.Fatalf("no limit %s: %d %s", rt.name, w.Code, w.Body)
			}
		}
	}
}

func TestAIDailyLimitCountsAPIKeysForTheirOwner(t *testing.T) {
	f := dailyMemory(t)
	key, _ := seedAPIKey(t, f.repo, 2, "cli")
	chat := f.routes()[0]
	if w := requestWithAPIKey(f.h, "POST", chat.path, chat.body, key); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	wantCode(t, f.post(chat), 429, "ai_daily_limit")
}

func TestAIDailyLimitStorageFailureDoesNotCallTheModel(t *testing.T) {
	f := dailyMemory(t)
	f.repo.aiDailyErr = errors.New("db")
	for _, rt := range f.routes() {
		if w := f.post(rt); w.Code != 500 {
			t.Errorf("%s: %d %s", rt.name, w.Code, w.Body)
		}
	}
	if f.modelCalls() != 0 {
		t.Fatal("model called")
	}
}

// creditsDaily is the daily part of GET /api/ai/credits, as JSON.
func (f *dailyFixture) creditsDaily(t *testing.T, session string) string {
	t.Helper()
	w := requestWithCookie(f.h, "GET", "/api/ai/credits", "", session)
	return dailyJSON(t, w)
}

func dailyJSON(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	return creditsField(t, w, "daily")
}

func creditsField(t *testing.T, w *httptest.ResponseRecorder, name string) string {
	t.Helper()
	var body map[string]json.RawMessage
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || w.Code != 200 {
		t.Fatalf("%d %s %v", w.Code, w.Body, err)
	}
	return string(body[name])
}

func TestAICreditsShowWhatIsLeftToday(t *testing.T) {
	want := func(got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
	}
	limits := DefaultAILimits()
	limits.ChatPerDay = 2
	f := dailyMemory(t, WithAILimits(limits))
	want(f.creditsDaily(t, f.session), `{"resetAt":"2026-12-25T00:00:00+09:00","chat":{"limit":2,"used":0,"remaining":2},"format":{"limit":20,"used":0,"remaining":20},"sharedUsedUp":false}`)
	f.post(f.routes()[0])
	want(f.creditsDaily(t, f.session), `{"resetAt":"2026-12-25T00:00:00+09:00","chat":{"limit":2,"used":1,"remaining":1},"format":{"limit":20,"used":0,"remaining":20},"sharedUsedUp":false}`)
	want(f.creditsDaily(t, HandlerTestSessionID), `null`)
	want(dailyJSON(t, request(f.h, "PUT", "/api/ai/credits", `{"limitTokens":null}`)), `null`)

	// The day starts at midnight in Tokyo, not in UTC.
	f.now = time.Date(2026, 12, 24, 14, 59, 59, 0, time.UTC)
	want(f.creditsDaily(t, f.session), `{"resetAt":"2026-12-25T00:00:00+09:00","chat":{"limit":2,"used":1,"remaining":1},"format":{"limit":20,"used":0,"remaining":20},"sharedUsedUp":false}`)
	f.now = f.now.Add(time.Second)
	want(f.creditsDaily(t, f.session), `{"resetAt":"2026-12-26T00:00:00+09:00","chat":{"limit":2,"used":0,"remaining":2},"format":{"limit":20,"used":0,"remaining":20},"sharedUsedUp":false}`)
	f.now = time.Date(2026, 12, 31, 23, 0, 0, 0, tokyo)
	want(f.creditsDaily(t, f.session), `{"resetAt":"2027-01-01T00:00:00+09:00","chat":{"limit":2,"used":0,"remaining":2},"format":{"limit":20,"used":0,"remaining":20},"sharedUsedUp":false}`)
}

func TestAICreditsDailyWithOtherLimits(t *testing.T) {
	f := dailyMemory(t, WithAILimits(AILimits{ChatPerDay: 1}))
	for range 3 { // used under a higher limit before
		if _, err := f.repo.ReserveAIDailyUse(t.Context(), 2, AIDailyChat, "2026-12-24", 5); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.creditsDaily(t, f.session); got != `{"resetAt":"2026-12-25T00:00:00+09:00","chat":{"limit":1,"used":3,"remaining":0},"format":null,"sharedUsedUp":false}` {
		t.Error(got)
	}
	f = dailyMemory(t, WithAILimits(AILimits{}))
	if got := f.creditsDaily(t, f.session); got != `null` {
		t.Error(got)
	}
	f = dailyMemory(t)
	f.repo.aiDailyErr = errors.New("db")
	if w := requestWithCookie(f.h, "GET", "/api/ai/credits", "", f.session); w.Code != 500 {
		t.Fatal(w.Code, w.Body)
	}
}

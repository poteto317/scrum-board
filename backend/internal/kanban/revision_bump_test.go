package kanban

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

// serveThrough runs one request through withRevisionBump around a handler that writes status.
func serveThrough(t *testing.T, repo *memoryRepo, method, path string, inner http.HandlerFunc) *httptest.ResponseRecorder {
	t.Helper()
	h := handler{repo: repo}
	w := httptest.NewRecorder()
	h.withRevisionBump(inner).ServeHTTP(w, httptest.NewRequest(method, path, nil))
	return w
}

func statusHandler(code int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(code) }
}

func TestRevisionBumpOnlyForUnsafeMethods(t *testing.T) {
	for _, tc := range []struct {
		method string
		bumps  int64
	}{
		{http.MethodGet, 0}, {http.MethodHead, 0}, {http.MethodOptions, 0},
		{http.MethodPost, 2}, {http.MethodPut, 2}, {http.MethodPatch, 2}, {http.MethodDelete, 2},
	} {
		repo := fresh()
		serveThrough(t, repo, tc.method, "/api/items/1", statusHandler(http.StatusOK))
		if got := repo.revisionBumps.Load(); got != tc.bumps {
			t.Errorf("%s: bumps=%d, want %d", tc.method, got, tc.bumps)
		}
	}
}

func TestRevisionBumpByStatus(t *testing.T) {
	for _, tc := range []struct {
		status int
		bumps  int64
	}{
		{http.StatusOK, 2}, {http.StatusCreated, 2}, {http.StatusNoContent, 2},
		{http.StatusInternalServerError, 2}, {http.StatusServiceUnavailable, 2},
		{http.StatusBadRequest, 0}, {http.StatusNotFound, 0}, {http.StatusConflict, 0},
		{http.StatusUnprocessableEntity, 0},
		{http.StatusUnauthorized, 0}, {http.StatusForbidden, 0}, {http.StatusTooManyRequests, 0},
		{http.StatusUnsupportedMediaType, 0},
	} {
		repo := fresh()
		serveThrough(t, repo, http.MethodPatch, "/api/items/1", statusHandler(tc.status))
		if got := repo.revisionBumps.Load(); got != tc.bumps {
			t.Errorf("status %d: bumps=%d, want %d", tc.status, got, tc.bumps)
		}
	}
}

func TestRevisionBumpHappensBeforeTheStatusIsSent(t *testing.T) {
	repo := fresh()
	var bumpsWhenSent int64 = -1
	serveThrough(t, repo, http.MethodPatch, "/api/items/1", func(w http.ResponseWriter, r *http.Request) {
		// A recorder keeps the status, so look at the counter at the moment the handler writes.
		w.WriteHeader(http.StatusOK)
		bumpsWhenSent = repo.revisionBumps.Load()
	})
	if bumpsWhenSent < 1 {
		t.Fatalf("bumps right after WriteHeader=%d, want >= 1: the writer's own GET would see a stale revision", bumpsWhenSent)
	}
}

func TestRevisionBumpForEveryWayOfStartingTheResponse(t *testing.T) {
	cases := map[string]struct {
		inner http.HandlerFunc
		bumps int64
	}{
		"implicit 200 from Write": {func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("x")) }, 2},
		"Flush before any header": {func(w http.ResponseWriter, r *http.Request) { w.(http.Flusher).Flush() }, 2},
		"nothing written":         {func(w http.ResponseWriter, r *http.Request) {}, 1},
		"second WriteHeader is ignored": {func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			w.WriteHeader(http.StatusInternalServerError)
		}, 2},
		"a rejected status then another status is not bumped": {func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusForbidden)
			w.WriteHeader(http.StatusOK)
		}, 0},
		"1xx is not the final status": {func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusEarlyHints)
			w.WriteHeader(http.StatusOK)
		}, 2},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			repo := fresh()
			serveThrough(t, repo, http.MethodPost, "/api/items", tc.inner)
			if got := repo.revisionBumps.Load(); got != tc.bumps {
				t.Fatalf("bumps=%d, want %d", got, tc.bumps)
			}
		})
	}
}

func TestRevisionBumpFlushBeforeHeaderBumpsBeforeSending(t *testing.T) {
	repo := fresh()
	var atFlush int64 = -1
	serveThrough(t, repo, http.MethodPost, "/api/items", func(w http.ResponseWriter, r *http.Request) {
		w.(http.Flusher).Flush()
		atFlush = repo.revisionBumps.Load()
	})
	if atFlush < 1 {
		t.Fatalf("bumps after the first Flush=%d, want >= 1", atFlush)
	}
}

func TestRevisionBumpOnPanicStillBumpsAndPanicsAgain(t *testing.T) {
	for name, v := range map[string]any{"error": "boom", "abort": http.ErrAbortHandler} {
		t.Run(name, func(t *testing.T) {
			repo := fresh()
			defer func() {
				if got := recover(); got != v {
					t.Fatalf("recovered %v, want the original panic %v re-raised", got, v)
				}
				if repo.revisionBumps.Load() < 1 {
					t.Fatal("a panic after a write must still leave the revision ahead")
				}
			}()
			serveThrough(t, repo, http.MethodPatch, "/api/items/1", func(w http.ResponseWriter, r *http.Request) { panic(v) })
			t.Fatal("the panic must propagate")
		})
	}
}

func TestRevisionBumpFailureDoesNotChangeTheAnswer(t *testing.T) {
	repo := fresh()
	repo.revisionBumpFail.Store(true)
	w := serveThrough(t, repo, http.MethodPost, "/api/items", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("ok"))
	})
	if w.Code != http.StatusCreated || w.Body.String() != "ok" {
		t.Fatalf("answer changed: %d %q", w.Code, w.Body.String())
	}
}

func TestRevisionBumpUsesAContextThatSurvivesTheClientLeaving(t *testing.T) {
	repo := fresh()
	h := handler{repo: repo}
	ctx, cancel := contextWithCancel(t)
	req := httptest.NewRequest(http.MethodPatch, "/api/items/1", nil).WithContext(ctx)
	h.withRevisionBump(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cancel() // the client disconnects while the handler is working
		w.WriteHeader(http.StatusOK)
	})).ServeHTTP(httptest.NewRecorder(), req)
	if repo.revisionBumps.Load() != 2 {
		t.Fatalf("bumps=%d, want 2 although the request context was canceled", repo.revisionBumps.Load())
	}
}

func TestRevisionBumpLeavesAWrappedWriterUsable(t *testing.T) {
	repo := fresh()
	serveThrough(t, repo, http.MethodPost, "/api/items", func(w http.ResponseWriter, r *http.Request) {
		rc := http.NewResponseController(w)
		if err := rc.Flush(); err != nil {
			t.Errorf("ResponseController.Flush through Unwrap: %v", err)
		}
		// httptest.ResponseRecorder has no write deadline support: the point is that the call
		// is routed to the real writer (ErrNotSupported) instead of failing on the wrapper.
		if err := rc.SetWriteDeadline(time0()); err != nil && !errors.Is(err, http.ErrNotSupported) {
			t.Errorf("SetWriteDeadline: %v", err)
		}
	})
}

func TestRevisionBumpIsSkippedWithoutACounter(t *testing.T) {
	h := handler{repo: struct{ Repository }{}}
	w := httptest.NewRecorder()
	h.withRevisionBump(statusHandler(http.StatusOK)).ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/items", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d", w.Code)
	}
}

func TestRevisionBumpExclusionsAreRealRoutes(t *testing.T) {
	router := routes(handler{repo: fresh()})
	for _, pattern := range revisionBumpExclusions {
		method, path, _ := splitPattern(pattern)
		req := httptest.NewRequest(method, path, nil)
		if _, got := router.Handler(req); got != pattern {
			t.Errorf("excluded pattern %q is not registered in the real router (matched %q)", pattern, got)
		}
		if bumpsRevisionFor(req) {
			t.Errorf("%s must not bump the revision", pattern)
		}
	}
}

func TestRevisionBumpDoesNotExcludeNeighbours(t *testing.T) {
	for _, tc := range []struct{ method, path string }{
		{http.MethodPost, "/api/items"},
		{http.MethodPatch, "/api/items/1"},
		{http.MethodPost, "/api/comments"},
		{http.MethodPut, "/api/command-template-defaults"},
		{http.MethodPatch, "/api/users/1"},
		{http.MethodPost, "/api/users"},
		{http.MethodPost, "/api/items/by-number/7/attachments/from-ai-chat-images"},
		{http.MethodPatch, "/api/projects/1/ai-proposals/2"},
		{http.MethodPost, "/api/projects/1/ai-proposals/2"},
	} {
		if !bumpsRevisionFor(httptest.NewRequest(tc.method, tc.path, nil)) {
			t.Errorf("%s %s must bump the revision", tc.method, tc.path)
		}
	}
	for _, path := range []string{"/api/projects/1/ai-chat", "/api/items/by-number/7/ai-chat"} {
		if bumpsRevisionFor(httptest.NewRequest(http.MethodPost, path, nil)) {
			t.Errorf("POST %s is excluded and must not bump", path)
		}
	}
}

// The job routes write item by item without a transaction, so a failure part-way (a 4xx
// from a foreign-key error, say) leaves the earlier rows written. They keep bumping on those
// statuses; only the rejections decided before any work (auth, media type, rate limit) are neutral.
//
// The list is spelled out here on purpose: iterating revisionBumpJobPatterns alone would shrink
// the check together with the list, and dropping a job route would go unnoticed.
var wantJobRoutes = []string{
	"POST /api/trash/purge", "POST /api/recurring/run", "POST /api/sprints/run-weekly",
	"POST /api/archive/auto-archive", "POST /api/admin/repair-doubled-text",
}

func TestRevisionBumpJobRoutesBumpOnRejections(t *testing.T) {
	for _, pattern := range wantJobRoutes {
		_, path, _ := splitPattern(pattern)
		for _, tc := range []struct {
			status int
			bumps  int64
		}{
			{http.StatusBadRequest, 2}, {http.StatusNotFound, 2}, {http.StatusConflict, 2},
			{http.StatusInternalServerError, 2}, {http.StatusOK, 2},
			{http.StatusUnauthorized, 0}, {http.StatusForbidden, 0}, {http.StatusTooManyRequests, 0},
			{http.StatusUnsupportedMediaType, 0},
		} {
			repo := fresh()
			serveThrough(t, repo, http.MethodPost, path, statusHandler(tc.status))
			if got := repo.revisionBumps.Load(); got != tc.bumps {
				t.Errorf("POST %s status %d: bumps=%d, want %d", path, tc.status, got, tc.bumps)
			}
		}
	}
}

func TestRevisionBumpJobRoutesAreRealRoutes(t *testing.T) {
	if got := slices.Sorted(slices.Values(revisionBumpJobPatterns)); !slices.Equal(got, slices.Sorted(slices.Values(wantJobRoutes))) {
		t.Errorf("revisionBumpJobPatterns=%v, want %v", got, wantJobRoutes)
	}
	router := routes(handler{repo: fresh()})
	for _, pattern := range wantJobRoutes {
		method, path, _ := splitPattern(pattern)
		req := httptest.NewRequest(method, path, nil)
		if _, got := router.Handler(req); got != pattern {
			t.Errorf("job pattern %q is not registered in the real router (matched %q)", pattern, got)
		}
		if !bumpsRevisionFor(req) {
			t.Errorf("%s is a job route and must still bump the revision", pattern)
		}
		if !isRevisionBumpJob(req) {
			t.Errorf("%s must be recognised as a job route", pattern)
		}
	}
}

func contextWithCancel(t *testing.T) (context.Context, context.CancelFunc) {
	t.Helper()
	return context.WithCancel(t.Context())
}

func time0() time.Time { return time.Time{} }

// splitPattern turns "POST /api/items/{id}/x" into a method and a concrete path.
func splitPattern(pattern string) (method, path string, ok bool) {
	method, path, ok = strings.Cut(pattern, " ")
	path = strings.NewReplacer("{id}", "1", "{number}", "7").Replace(path)
	return method, path, ok
}

func TestBumpBoardRevisionBestEffort(t *testing.T) {
	t.Run("bumps once", func(t *testing.T) {
		repo := fresh()
		BumpBoardRevisionBestEffort(t.Context(), repo)
		if repo.revisionBumps.Load() != 1 {
			t.Fatalf("bumps=%d, want 1", repo.revisionBumps.Load())
		}
	})
	t.Run("a failed bump is swallowed", func(t *testing.T) {
		repo := fresh()
		repo.revisionBumpFail.Store(true)
		BumpBoardRevisionBestEffort(t.Context(), repo) // must not panic
		if repo.revisionBumps.Load() != 0 {
			t.Fatalf("bumps=%d, want 0", repo.revisionBumps.Load())
		}
	})
	t.Run("a canceled request context does not stop the bump", func(t *testing.T) {
		repo := fresh()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		BumpBoardRevisionBestEffort(ctx, repo)
		if repo.revisionBumps.Load() != 1 {
			t.Fatalf("bumps=%d, want 1 even after the client went away", repo.revisionBumps.Load())
		}
	})
}

// ResponseController.Flush stops at the first of FlushError / Flush it finds, so the wrapper
// has to pass the inner writer's error on (the SSE chat relies on it to notice a gone client).
func TestBumpingWriterFlushErrorReachesTheResponseController(t *testing.T) {
	want := errors.New("flush failed")
	bw := &bumpingWriter{ResponseWriter: flushErrorWriter{httptest.NewRecorder(), want}, bump: func() {}}
	if err := http.NewResponseController(bw).Flush(); !errors.Is(err, want) {
		t.Fatalf("err=%v, want %v", err, want)
	}
	plain := &bumpingWriter{ResponseWriter: httptest.NewRecorder(), bump: func() {}}
	if err := http.NewResponseController(plain).Flush(); err != nil {
		t.Fatalf("a plain Flusher is not an error: %v", err)
	}
}

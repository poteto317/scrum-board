package kanban

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"
)

// revisionBumpExclusions lists the routes that never change what the board endpoints
// return (reads, sessions, AI conversations, per-user settings, records kept beside the board).
// Every other non-safe request bumps the revision, so a route added later is covered without
// anyone remembering to touch this file.
//
// A route belongs here only if no response that is answered from the ETag memo (backlog, board,
// board meta, item by id, item by number: see tryRevisionNotModified) shows what it writes.
// Each of the settings and records below is read back only by its own GET.
var revisionBumpExclusions = []string{
	"POST /api/items/proofread", "POST /api/item-search", "POST /api/pr-titles", "POST /api/link-previews",
	"POST /api/auth/google", "POST /api/users/me/google", "POST /api/users/me/github/start", "POST /api/users/me/apple/start",
	"POST /api/users/me/x/start",
	// a trial sees only its own data, and nobody else sees that
	"POST /api/auth/trial", "POST /api/trials/purge",
	"POST /api/auth/signup", "POST /api/auth/login", "POST /api/auth/firebase", "POST /api/auth/logout",
	"POST /api/auth/logout-all", "POST /api/auth/change-password", "POST /api/sessions/purge",
	"POST /api/projects/{id}/ai-chat", "DELETE /api/projects/{id}/ai-chat",
	"POST /api/projects/{id}/ai-chat-images",
	"POST /api/items/by-number/{number}/ai-chat", "DELETE /api/items/by-number/{number}/ai-chat",
	"POST /api/ai-chat-images/purge",
	// per-user and per-project settings, read back only by their own GETs
	"PUT /api/ai/chat-models", "PUT /api/header-menu", "PUT /api/list-filter", "PUT /api/weekly-reports", "PUT /api/projects/{id}/hidden",
	"PUT /api/projects/{id}/tech-doc",
	// measurement records
	"POST /api/perf-records", "DELETE /api/perf-records/{id}",
	"POST /api/coverage-records", "DELETE /api/coverage-records/{id}",
	"POST /api/code-line-records", "DELETE /api/code-line-records/{id}",
	// the key list never appears in a board response, and the 304 check runs after authentication
	"PUT /api/ai/claude-key", "PUT /api/ai/openai-key", "POST /api/users/me/api-keys", "POST /api/users/me/api-keys/projects/{projectId}", "DELETE /api/users/me/api-keys/{id}",
}

// revisionBumpJobPatterns lists the routes that write many rows one at a time without one
// transaction (the scheduler and admin jobs). A failure part-way leaves the earlier rows
// written, so these keep bumping on 400/404/409/422 too; only revisionNeutralStatus applies.
var revisionBumpJobPatterns = []string{
	"POST /api/trash/purge", "POST /api/recurring/run", "POST /api/sprints/run-weekly",
	"POST /api/archive/auto-archive", "POST /api/admin/repair-doubled-text",
}

// newPatternMatcher answers "does this request match one of the patterns?" with the same
// rules as the real router (wildcards, methods), by registering only those patterns in a
// ServeMux of its own.
func newPatternMatcher(patterns []string) func(*http.Request) bool {
	mux := http.NewServeMux()
	for _, pattern := range patterns {
		mux.HandleFunc(pattern, func(http.ResponseWriter, *http.Request) {})
	}
	return func(r *http.Request) bool {
		_, pattern := mux.Handler(r)
		return pattern != ""
	}
}

var (
	isRevisionBumpExcluded = newPatternMatcher(revisionBumpExclusions)
	isRevisionBumpJob      = newPatternMatcher(revisionBumpJobPatterns)
)

func bumpsRevisionFor(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	}
	return !isRevisionBumpExcluded(r)
}

// revisionNeutralStatus reports statuses that are decided before any handler work:
// authentication, authorization, rate-limit and media-type rejections. They hold for every
// route, the job routes included: those (exempt from the session) answer an unauthenticated
// POST with 415 before they check the token, and an anonymous caller must not be able to move
// the revision for everyone.
func revisionNeutralStatus(code int) bool {
	switch code {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusTooManyRequests, http.StatusUnsupportedMediaType:
		return true
	}
	return false
}

// withRevisionBump bumps the board revision for every request that may have changed the
// data, so the 304 shortcut (etagMemo) never answers from before that change.
//
// It bumps twice: just before the status reaches the client (so the client that wrote can
// read its own write right away) and again once the handler has returned (so a handler that
// answered before its last write, or panicked after writing, still leaves the revision ahead).
func (h handler) withRevisionBump(next http.Handler) http.Handler {
	counter, ok := h.repo.(BoardRevisioner)
	if !ok {
		return next // a repository without a counter: nothing to move, and nothing is memoized either
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !bumpsRevisionFor(r) {
			next.ServeHTTP(w, r)
			return
		}
		bump := func() { BumpBoardRevisionBestEffort(r.Context(), counter) }
		bw := &bumpingWriter{ResponseWriter: w, bump: bump, partialWrites: isRevisionBumpJob(r)}
		defer func() {
			// Runs on a panic too: the status is unknown then, so lean towards bumping.
			if bw.status == 0 || !bw.skipsBump(bw.status) {
				bw.bump()
			}
		}()
		next.ServeHTTP(bw, r)
	})
}

// bumpingWriter bumps the revision before the first final status leaves the server.
// It deliberately implements only Flush, FlushError and Unwrap: ReadFrom, Push and Hijack are not
// offered (only non-GET requests are wrapped, and the handlers that use those are GETs),
// and http.NewResponseController reaches the real writer through Unwrap.
type bumpingWriter struct {
	http.ResponseWriter
	bump          func()
	partialWrites bool // a job route (isRevisionBumpJob): it can write and then fail with 400/404/409/422, so those still bump
	status        int  // first final status; 0 until the handler writes one
}

func (b *bumpingWriter) WriteHeader(code int) {
	if code >= 100 && code < 200 && code != http.StatusSwitchingProtocols {
		b.ResponseWriter.WriteHeader(code) // informational: not the final status
		return
	}
	b.settle(code)
	b.ResponseWriter.WriteHeader(code)
}

func (b *bumpingWriter) Write(p []byte) (int, error) {
	b.settle(http.StatusOK) // an implicit 200
	return b.ResponseWriter.Write(p)
}

func (b *bumpingWriter) Flush() { _ = b.FlushError() }

// FlushError is what http.ResponseController.Flush looks for first; Flush above is a thin call
// to it. With only Flush the controller would stop here and never see the inner writer's error
// (the SSE chat uses it to notice a gone client).
func (b *bumpingWriter) FlushError() error {
	b.settle(http.StatusOK) // Flush before any header sends an implicit 200
	err := http.NewResponseController(b.ResponseWriter).Flush()
	if errors.Is(err, http.ErrNotSupported) {
		return nil
	}
	return err
}

func (b *bumpingWriter) Unwrap() http.ResponseWriter { return b.ResponseWriter }

// skipsBump reports whether a request that ended with code needs no bump.
func (b *bumpingWriter) skipsBump(code int) bool {
	return revisionNeutralStatus(code) || (!b.partialWrites && revisionRejectedStatus(code))
}

// settle records the first final status and bumps once before it is sent.
func (b *bumpingWriter) settle(code int) {
	if b.status != 0 {
		return
	}
	b.status = code
	if !b.skipsBump(code) {
		b.bump()
	}
}

// revisionRejectedStatus reports statuses a handler answers when it refuses the request
// before writing anything: a body that does not parse or validate (400), a row that is not
// there (404), a conflict with what exists (409), and 422 should one ever be used.
//
// This holds only while no handler writes and then answers with one of these: a failure after
// a write must be a 5xx (which still bumps). The job routes are the exception (see
// revisionBumpJobPatterns). One narrow race remains: a handler that commits and then re-reads
// the row (ReplaceItemACL, CreateSprint) can answer 404 if a concurrent delete removed it; the
// delete ends with a 2xx that bumps after its own commit, so the revision stays ahead.
func revisionRejectedStatus(code int) bool {
	switch code {
	case http.StatusBadRequest, http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity:
		return true
	}
	return false
}

const bumpBoardRevisionTimeout = 5 * time.Second

// BumpBoardRevisionBestEffort bumps the counter. The bump runs on a context detached from
// ctx's cancellation: a client that disconnects after its write committed must not leave the
// counter behind. A failure is logged and never returned, because the write it follows has
// already happened.
func BumpBoardRevisionBestEffort(ctx context.Context, b BoardRevisioner) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), bumpBoardRevisionTimeout)
	defer cancel()
	if err := b.BumpBoardRevision(ctx); err != nil {
		slog.Error("board revision bump failed", "err", err)
	}
}

package kanban

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"
)

// revisionBumpExclusions lists the routes that never change what the board endpoints
// return (reads, sessions, AI conversations). Every other non-safe request bumps the
// revision, so a route added later is covered without anyone remembering to touch this file.
var revisionBumpExclusions = []string{
	"POST /api/pr-titles", "POST /api/link-previews",
	"POST /api/auth/login", "POST /api/auth/firebase", "POST /api/auth/logout",
	"POST /api/auth/logout-all", "POST /api/auth/change-password", "POST /api/sessions/purge",
	"POST /api/projects/{id}/ai-chat", "DELETE /api/projects/{id}/ai-chat",
	"POST /api/projects/{id}/ai-chat-images",
	"POST /api/items/by-number/{number}/ai-chat", "DELETE /api/items/by-number/{number}/ai-chat",
	"POST /api/ai-chat-images/purge",
}

// revisionBumpExcluded answers "is this route excluded?" with the same matching rules as
// the real router (wildcards, methods), by registering only the excluded patterns in a
// ServeMux of its own.
var revisionBumpExcluded = func() *http.ServeMux {
	mux := http.NewServeMux()
	for _, pattern := range revisionBumpExclusions {
		mux.HandleFunc(pattern, func(http.ResponseWriter, *http.Request) {})
	}
	return mux
}()

func bumpsRevisionFor(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	}
	_, pattern := revisionBumpExcluded.Handler(r)
	return pattern == ""
}

// revisionNeutralStatus reports statuses that are decided before anything is written:
// authentication, authorization, rate-limit and media-type rejections. The last one matters:
// the job routes (exempt from the session) answer an unauthenticated POST with 415 before they
// check the token, and an anonymous caller must not be able to move the revision for everyone.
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
		bw := &bumpingWriter{ResponseWriter: w, bump: func() { BumpBoardRevisionBestEffort(r.Context(), counter) }}
		defer func() {
			// Runs on a panic too: the status is unknown then, so lean towards bumping.
			if bw.status == 0 || !revisionNeutralStatus(bw.status) {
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
	bump   func()
	status int // first final status; 0 until the handler writes one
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

// settle records the first final status and bumps once before it is sent.
func (b *bumpingWriter) settle(code int) {
	if b.status != 0 {
		return
	}
	b.status = code
	if !revisionNeutralStatus(code) {
		b.bump()
	}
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

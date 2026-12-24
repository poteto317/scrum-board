package kanban

import "net/http"

// revisionTicket is what a handler needs to remember its answer in the memo after replying:
// the memo, the key, and the revision that was read BEFORE the body was read.
// Reading the revision first is what makes the shortcut safe: a body can only be newer than
// the revision it is filed under, never older.
type revisionTicket struct {
	memo *etagMemo
	key  memoKey
	rev  int64
}

// remember files etag under the ticket's revision. A nil ticket or an empty etag (no reply
// was built) does nothing.
func (t *revisionTicket) remember(etag string) {
	if t != nil && etag != "" {
		t.memo.put(t.key, t.rev, etag)
	}
}

// tryRevisionNotModified answers 304 without reading the body when the memo already holds
// the ETag the client sent, for this viewer and URL, at the current revision. It returns
// done=true when it answered. Otherwise it returns a ticket to pass to
// replyJSONWithETag + ticket.remember (nil when the shortcut does not apply: no viewer, a repository
// without a revision counter, or a failed revision read).
//
// Call it before reading the body. For item detail that is before requireView: the memo
// only holds answers this viewer was allowed to see, and any change to access (ACL,
// deletion, user role or state) is a write that moves the revision. Project membership is read
// before the revision, so it is part of the key.
func (h handler) tryRevisionNotModified(w http.ResponseWriter, r *http.Request) (ticket *revisionTicket, done bool) {
	user := requestUserPtr(r)
	// The memo key has no credential scope. Never reuse a session response for a limited key.
	if user == nil || h.etagMemo == nil || scopedProjectID(r.Context()) != 0 {
		return nil, false
	}
	counter, ok := h.repo.(BoardRevisioner)
	if !ok {
		return nil, false
	}
	rev, err := counter.BoardRevision(r.Context())
	if err != nil {
		return nil, false
	}
	key := memoKey{viewerID: user.ID, projects: user.projects().key(), path: r.URL.Path, rawQuery: r.URL.RawQuery}
	if etag, hit := h.etagMemo.matches(key, rev, r.Header.Get("If-None-Match")); hit {
		w.Header().Set("ETag", etag)
		w.WriteHeader(http.StatusNotModified)
		return nil, true
	}
	return &revisionTicket{memo: h.etagMemo, key: key, rev: rev}, false
}

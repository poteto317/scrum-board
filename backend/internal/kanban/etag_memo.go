package kanban

import (
	"sync"
	"time"
)

const (
	// etagMemoTTL counts from the time an entry is stored and is never renewed by a hit.
	// It bounds how stale a 304 can be when a change is not announced through the revision
	// (a bump that failed, a direct database edit, a GitHub PR title that changed).
	etagMemoTTL = 60 * time.Second
	// etagMemoMaxEntries caps the memo; a full memo drops its oldest entry.
	etagMemoMaxEntries = 1024
)

// memoKey identifies one answer: the same viewer, with the same projects, asking the same URL.
// The raw query is used as is, so a parameter that starts to change the answer later
// cannot make two different answers share a key.
type memoKey struct {
	viewerID int64
	projects string // projectAccess.key
	path     string
	rawQuery string
}

type memoEntry struct {
	revision int64
	etag     string
	storedAt time.Time
}

// etagMemo remembers, per viewer and URL, the ETag that was sent at a given board revision.
// While the revision has not moved, a client that already holds that ETag can be answered
// with 304 without reading the body again. It lives in the process; the revision it is
// checked against lives in the database, so every instance sees the other's writes.
type etagMemo struct {
	mu      sync.Mutex
	entries map[memoKey]memoEntry
	now     func() time.Time
}

func newETagMemo() *etagMemo {
	return &etagMemo{entries: make(map[memoKey]memoEntry), now: time.Now}
}

// matches reports whether key was stored at revision rev, is still fresh, and its ETag
// satisfies ifNoneMatch (the same comparison as replyJSONWithETag).
func (m *etagMemo) matches(k memoKey, rev int64, ifNoneMatch string) (etag string, ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, found := m.entries[k]
	if !found || e.revision != rev || m.now().Sub(e.storedAt) >= etagMemoTTL {
		return "", false
	}
	if !ifNoneMatchSatisfied(ifNoneMatch, e.etag) {
		return "", false
	}
	return e.etag, true
}

// put stores etag for key at revision rev. An entry for a newer revision that is already
// there is kept (a slow request that read an older revision finishes last). When the memo
// is full the entry stored longest ago is dropped.
func (m *etagMemo) put(k memoKey, rev int64, etag string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if old, found := m.entries[k]; found && old.revision > rev {
		return
	}
	if _, found := m.entries[k]; !found && len(m.entries) >= etagMemoMaxEntries {
		m.dropOldest()
	}
	m.entries[k] = memoEntry{revision: rev, etag: etag, storedAt: m.now()}
}

func (m *etagMemo) dropOldest() {
	var oldestKey memoKey
	var oldest time.Time
	first := true
	for k, e := range m.entries {
		if first || e.storedAt.Before(oldest) {
			oldestKey, oldest, first = k, e.storedAt, false
		}
	}
	if !first {
		delete(m.entries, oldestKey)
	}
}

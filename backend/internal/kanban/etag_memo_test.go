package kanban

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

func newTestMemo() (*etagMemo, *time.Time) {
	now := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	m := newETagMemo()
	m.now = func() time.Time { return now }
	return m, &now
}

var memoKeyA = memoKey{viewerID: 1, projects: "[1]", path: "/api/board", rawQuery: "projectId=1"}

func TestETagMemoMatchesOnlyTheSameKeyRevisionAndETag(t *testing.T) {
	m, _ := newTestMemo()
	m.put(memoKeyA, 5, `"abc"`)

	if etag, ok := m.matches(memoKeyA, 5, `"abc"`); !ok || etag != `"abc"` {
		t.Fatalf("same key, revision and etag must match: %q %v", etag, ok)
	}
	for name, c := range map[string]struct {
		key memoKey
		rev int64
		inm string
	}{
		"other revision": {memoKeyA, 6, `"abc"`},
		"other viewer":   {memoKey{viewerID: 2, projects: "[1]", path: memoKeyA.path, rawQuery: memoKeyA.rawQuery}, 5, `"abc"`},
		"other path":     {memoKey{viewerID: 1, projects: "[1]", path: "/api/backlog", rawQuery: memoKeyA.rawQuery}, 5, `"abc"`},
		"other projects": {memoKey{viewerID: 1, projects: "[]", path: memoKeyA.path, rawQuery: memoKeyA.rawQuery}, 5, `"abc"`},
		"other query":    {memoKey{viewerID: 1, projects: "[1]", path: memoKeyA.path, rawQuery: "projectId=2"}, 5, `"abc"`},
		"other etag":     {memoKeyA, 5, `"zzz"`},
		"no etag":        {memoKeyA, 5, ``},
	} {
		if _, ok := m.matches(c.key, c.rev, c.inm); ok {
			t.Errorf("%s: matched, want a miss", name)
		}
	}
}

func TestETagMemoAcceptsWeakAndListedValidators(t *testing.T) {
	m, _ := newTestMemo()
	m.put(memoKeyA, 1, `"abc"`)
	for _, inm := range []string{`W/"abc"`, `"x", "abc"`, `*`} {
		if _, ok := m.matches(memoKeyA, 1, inm); !ok {
			t.Errorf("If-None-Match %q should match like ifNoneMatchSatisfied", inm)
		}
	}
}

func TestETagMemoExpiresFromStoreTimeAndHitsDoNotExtendIt(t *testing.T) {
	m, now := newTestMemo()
	m.put(memoKeyA, 1, `"abc"`)

	*now = now.Add(etagMemoTTL - time.Second)
	if _, ok := m.matches(memoKeyA, 1, `"abc"`); !ok {
		t.Fatal("just before the TTL it must still match")
	}
	*now = now.Add(2 * time.Second) // now past store time + TTL; the hit above must not have renewed it
	if _, ok := m.matches(memoKeyA, 1, `"abc"`); ok {
		t.Fatal("a hit must not extend the lifetime")
	}
}

func TestETagMemoKeepsANewerRevisionOverAnOlderPut(t *testing.T) {
	m, _ := newTestMemo()
	m.put(memoKeyA, 6, `"new"`)
	m.put(memoKeyA, 5, `"old"`) // a slow request that read revision 5 finishes last
	if _, ok := m.matches(memoKeyA, 6, `"new"`); !ok {
		t.Fatal("the older put must not overwrite the newer entry")
	}
	m.put(memoKeyA, 7, `"newer"`)
	if _, ok := m.matches(memoKeyA, 7, `"newer"`); !ok {
		t.Fatal("a newer revision replaces the entry")
	}
}

func TestETagMemoDropsOnlyTheOldestEntryWhenFull(t *testing.T) {
	m, now := newTestMemo()
	for i := 0; i < etagMemoMaxEntries; i++ {
		*now = now.Add(time.Millisecond)
		m.put(memoKey{viewerID: int64(i), path: "/p"}, 1, `"e"`)
	}
	*now = now.Add(time.Millisecond)
	m.put(memoKey{viewerID: -1, path: "/p"}, 1, `"e"`)

	if _, ok := m.matches(memoKey{viewerID: 0, path: "/p"}, 1, `"e"`); ok {
		t.Error("the oldest entry should have been dropped")
	}
	if _, ok := m.matches(memoKey{viewerID: 1, path: "/p"}, 1, `"e"`); !ok {
		t.Error("only one entry may be dropped, not the whole memo")
	}
	if _, ok := m.matches(memoKey{viewerID: -1, path: "/p"}, 1, `"e"`); !ok {
		t.Error("the new entry must be stored")
	}
}

func TestETagMemoIsSafeForConcurrentUse(t *testing.T) {
	m := newETagMemo()
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range 500 {
				k := memoKey{viewerID: int64(i), path: fmt.Sprintf("/p%d", j%7)}
				m.put(k, int64(j), `"e"`)
				m.matches(k, int64(j), `"e"`)
			}
		}()
	}
	wg.Wait()
}

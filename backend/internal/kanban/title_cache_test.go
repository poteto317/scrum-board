package kanban

import (
	"context"
	"testing"
	"time"
)

// titleWorld is a cache with a clock, a server that answers with outcome, and a count of its requests.
type titleWorld struct {
	*titleCache
	clock   *fakeClock
	outcome titleOutcome
	calls   int
}

func newTitleWorld() *titleWorld {
	c := newTitleCache(titleCacheOptions{slotWait: time.Second, fetchTimeout: time.Second, firstWait: time.Second})
	w := &titleWorld{titleCache: &c, clock: newFakeClock(), outcome: titleFound}
	c.now = w.clock.now
	return w
}

func (w *titleWorld) idle() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.inflight) == 0
}

// ask resolves the one key and waits for the refresh in the background, if any.
func (w *titleWorld) ask(t *testing.T, allow fetchAllowance) string {
	t.Helper()
	got := w.resolve(t.Context(), "key", "fallback", allow, func(context.Context) (string, titleOutcome) {
		w.calls++
		return "title", w.outcome
	})
	eventually(t, "the fetch", w.idle)
	return got
}

func refuse() (func(), bool) { return nil, false }

func TestTitleRetries(t *testing.T) {
	w := newTitleWorld()
	step := func(name string, after time.Duration, outcome titleOutcome, wantCalls int) {
		t.Helper()
		w.clock.advance(after)
		w.outcome = outcome
		w.ask(t, unlimitedFetches)
		if w.calls != wantCalls {
			t.Errorf("%s: %d requests, want %d", name, w.calls, wantCalls)
		}
	}
	step("first", 0, titleFailed, 1)
	step("right before the first retry", time.Minute-time.Second, titleFailed, 1)
	step("first retry", time.Second, titleFailed, 2)
	step("right before the second retry", 10*time.Minute-time.Second, titleFailed, 2)
	step("second retry succeeds", time.Second, titleFound, 3)
	step("fresh", 10*time.Minute-time.Second, titleFailed, 3)
	step("refresh fails", time.Second, titleFailed, 4)
	step("the count started again", time.Minute, titleHidden, 5)
	step("hidden", 10*time.Minute-time.Second, titleFailed, 5)
	step("hidden is over", time.Second, titleFailed, 6)
	step("hidden is no failure", time.Minute, titleFailed, 7)
}

// An open page asks about once a minute.
func TestOpenPageAsksRarelyForWhatFails(t *testing.T) {
	for _, c := range []struct {
		name    string
		outcome titleOutcome
		want    int
	}{{"failed", titleFailed, 7}, {"hidden", titleHidden, 6}, {"found", titleFound, 6}} {
		w := newTitleWorld()
		w.outcome = c.outcome
		if got := w.askForAnHour(t); got != c.want {
			t.Errorf("%s: %d requests, want %d", c.name, got, c.want)
		}
	}
	// The same while the title of before is still shown.
	w := newTitleWorld()
	w.ask(t, unlimitedFetches)
	w.clock.advance(titleFreshFor)
	w.outcome = titleFailed
	if got := w.askForAnHour(t); got != 7 {
		t.Errorf("failed after a title: %d requests", got)
	}
}

// askForAnHour returns the number of requests.
func (w *titleWorld) askForAnHour(t *testing.T) int {
	t.Helper()
	before := w.calls
	for range 60 {
		w.ask(t, unlimitedFetches)
		w.clock.advance(time.Minute)
	}
	return w.calls - before
}

func TestOutdatedTitleIsAskedForAtOnce(t *testing.T) {
	w := newTitleWorld()
	w.ask(t, unlimitedFetches)
	w.outcome = titleFailed
	w.clock.advance(55 * time.Minute)
	w.ask(t, unlimitedFetches)
	w.clock.advance(time.Minute)
	w.ask(t, unlimitedFetches) // not again before 66 minutes
	w.outcome = titleFound
	w.clock.advance(5 * time.Minute)
	if got := w.ask(t, unlimitedFetches); got != "title" || w.calls != 4 {
		t.Errorf("%q, %d requests", got, w.calls)
	}
}

func TestFullTitleCacheKeepsTitlesThatCanBeServed(t *testing.T) {
	w := newTitleWorld()
	now := w.clock.now()
	w.mu.Lock()
	defer w.mu.Unlock()
	for i := range titleCacheMaxEntries - 2 {
		w.storeLocked(string(rune('一'+i)), titleCacheEntry{label: "t", ok: true, okAt: now.Add(-30 * time.Minute), expiry: now})
	}
	w.storeLocked("failure", titleCacheEntry{expiry: now})
	w.storeLocked("outdated", titleCacheEntry{ok: true, okAt: now.Add(-time.Hour), expiry: now.Add(time.Minute)})
	w.storeLocked("new", titleCacheEntry{expiry: now.Add(time.Minute)})
	_, failure := w.cache["failure"]
	_, outdated := w.cache["outdated"]
	if failure || outdated || len(w.cache) != titleCacheMaxEntries-1 {
		t.Errorf("failure %v, outdated %v, %d entries", failure, outdated, len(w.cache))
	}
}

func TestTitlesDoNotOutwaitTheRequest(t *testing.T) {
	for name, wait := range map[string]time.Duration{"PR": prTitleFirstWait, "link": linkPreviewFirstWait} {
		if wait >= RequestTimeout {
			t.Errorf("%s: %v", name, wait)
		}
	}
}

func TestTitleIsDroppedAnHourAfterItWasConfirmed(t *testing.T) {
	for _, c := range []struct {
		name  string
		allow fetchAllowance
	}{{"refreshes fail", unlimitedFetches}, {"no allowance", refuse}} {
		t.Run(c.name, func(t *testing.T) {
			w := newTitleWorld()
			w.ask(t, unlimitedFetches)
			w.outcome = titleFailed
			// The refresh at 59 minutes keeps the title, and is repeated only after the hour.
			w.clock.advance(59*time.Minute + 30*time.Second)
			w.ask(t, c.allow)
			w.clock.advance(30*time.Second - time.Nanosecond)
			if got := w.ask(t, c.allow); got != "title" {
				t.Errorf("before the hour: %q", got)
			}
			w.clock.advance(time.Nanosecond)
			if got := w.ask(t, c.allow); got != "fallback" {
				t.Errorf("after the hour: %q", got)
			}
		})
	}
}

// Links too, which wait again only after a failure.
func TestExpiredTitleIsServedWithoutWaiting(t *testing.T) {
	w := newTitleWorld()
	w.waitAfterFailure = true
	w.ask(t, unlimitedFetches)
	w.clock.advance(titleFreshFor)
	got := w.resolve(t.Context(), "key", "fallback", unlimitedFetches, func(context.Context) (string, titleOutcome) {
		return "new title", titleFound
	})
	eventually(t, "the refresh", w.idle)
	if got != "title" {
		t.Errorf("got %q", got)
	}
	if got := w.ask(t, refuse); got != "new title" {
		t.Errorf("after the refresh: %q", got)
	}
}

func TestRefusalIsNotKept(t *testing.T) {
	w := newTitleWorld()
	if got := w.ask(t, refuse); got != "fallback" || w.calls != 0 {
		t.Fatalf("%q, %d requests", got, w.calls)
	}
	if got := w.ask(t, unlimitedFetches); got != "title" {
		t.Errorf("the next caller got %q", got)
	}
	w.clock.advance(titleFreshFor)
	if got := w.ask(t, refuse); got != "title" || w.calls != 1 {
		t.Errorf("expired: %q, %d requests", got, w.calls)
	}
}

func TestOnlyTheCallerWhoStartsAFetchNeedsAnAllowance(t *testing.T) {
	w := newTitleWorld()
	release, asked := make(chan struct{}), 0
	fetch := func(context.Context) (string, titleOutcome) { <-release; return "title", titleFound }
	allow := func() (func(), bool) { asked++; return func() {}, true }
	w.mu.Lock()
	first := w.startLocked("key", "fallback", allow, fetch)
	second := w.startLocked("key", "fallback", allow, fetch)
	third := w.startLocked("key", "fallback", refuse, fetch)
	w.mu.Unlock()
	close(release)
	<-first.done
	if first != second || first != third || asked != 1 || first.label != "title" {
		t.Errorf("shared %v %v, asked %d, %q", first == second, first == third, asked, first.label)
	}
	w.ask(t, func() (func(), bool) { t.Error("asked for a kept title"); return nil, false })
}

func TestFetchWithoutASlotIsRefunded(t *testing.T) {
	w := newTitleWorld()
	w.slots, w.slotWait = make(chan struct{}), 10*time.Millisecond
	refunds := 0
	if got := w.ask(t, func() (func(), bool) { return func() { refunds++ }, true }); got != "fallback" || refunds != 1 || w.calls != 0 {
		t.Errorf("%q, %d refunds, %d requests", got, refunds, w.calls)
	}
	w.slots, w.slotWait = make(chan struct{}, 1), time.Second
	if got := w.ask(t, func() (func(), bool) { return func() { refunds++ }, true }); got != "title" || refunds != 1 {
		t.Errorf("then %q, %d refunds", got, refunds)
	}
}

func TestTitleCacheStaysBounded(t *testing.T) {
	w := newTitleWorld()
	w.mu.Lock()
	defer w.mu.Unlock()
	for i := range titleCacheMaxEntries + 10 {
		w.storeLocked(string(rune('一'+i)), titleCacheEntry{expiry: w.clock.now().Add(time.Hour)})
	}
	if len(w.cache) != titleCacheMaxEntries {
		t.Errorf("%d entries", len(w.cache))
	}
}

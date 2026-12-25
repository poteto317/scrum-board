package kanban

import (
	"context"
	"sync"
	"time"
)

const (
	titleFreshFor = 10 * time.Minute
	// A title that could not be confirmed again is dropped after this: a PR may have become private.
	titleStaleMaxAge = time.Hour
	// An open page asks again all the time, so what keeps failing is asked about less often.
	titleRetryFirst      = time.Minute
	titleRetryLater      = 10 * time.Minute
	titleCacheMaxEntries = 512
	titleMaxConcurrent   = 8
)

// titleOutcome is what the other server said about a title.
type titleOutcome int

const (
	titleFailed titleOutcome = iota // no usable answer: the last title may still be right
	titleHidden                     // private or gone: the last title must not be shown any more
	titleFound
)

// titleFetch asks the other server. The label counts only with titleFound.
type titleFetch func(ctx context.Context) (string, titleOutcome)

// fetchAllowance is asked right before a title is fetched from outside. refund takes the fetch back when it
// did not happen after all.
type fetchAllowance func() (refund func(), ok bool)

// titleCacheEntry is a title, or the fallback after a failure.
type titleCacheEntry struct {
	label  string
	expiry time.Time // when to ask again
	// ok marks a real title (not the fallback), which a failed refresh must not replace.
	ok bool
	// okAt is when the title was last confirmed (kept across failed refreshes).
	okAt time.Time
	// failures counts the failed requests since the last answer.
	failures int
}

func (e titleCacheEntry) outdated(now time.Time) bool {
	return e.ok && now.Sub(e.okAt) >= titleStaleMaxAge
}

// nextTitleEntry decides what to keep after a request; prev is the zero value when there was nothing.
func nextTitleEntry(prev titleCacheEntry, label, fallback string, outcome titleOutcome, now time.Time) titleCacheEntry {
	switch outcome {
	case titleFound:
		return titleCacheEntry{label: label, ok: true, okAt: now, expiry: now.Add(titleFreshFor)}
	case titleHidden:
		return titleCacheEntry{label: fallback, expiry: now.Add(titleFreshFor)}
	}
	next := titleCacheEntry{label: fallback, failures: prev.failures + 1, expiry: now.Add(titleRetryFirst)}
	if next.failures > 1 {
		next.expiry = now.Add(titleRetryLater)
	}
	if prev.ok && !prev.outdated(now) {
		next.label, next.ok, next.okAt = prev.label, true, prev.okAt
	}
	return next
}

// titleCache fetches titles from other servers and keeps them in the process.
//
//   - A title is served even after it expired, and refreshed in the background, until it is outdated.
//   - Simultaneous requests for one key share a single fetch (inflight). A fetch runs on its own context:
//     the caller that started it may go away, but the answer still serves the others and the next one.
//   - The fetches in progress are bounded by slots.
//   - A fetch needs the allowance of the caller that starts it. A refusal is not kept: the next caller may
//     have an allowance.
//
// mu guards cache and inflight. The allowance is asked while mu is held, so it must not use the cache.
type titleCache struct {
	titleCacheOptions
	mu       sync.Mutex
	cache    map[string]titleCacheEntry
	inflight map[string]*titleFlight
	slots    chan struct{}
	now      func() time.Time
}

type titleCacheOptions struct {
	// slotWait bounds the wait for one of the slots, fetchTimeout the fetch itself.
	slotWait, fetchTimeout time.Duration
	// firstWait bounds how long a caller waits when there is no title to serve.
	firstWait time.Duration
	// waitAfterFailure makes the caller that asks again after a failure wait for the answer. Without it
	// that caller gets the fallback at once, which suits a page that keeps asking.
	waitAfterFailure bool
}

func newTitleCache(options titleCacheOptions) titleCache {
	return titleCache{
		titleCacheOptions: options,

		cache:    make(map[string]titleCacheEntry),
		inflight: make(map[string]*titleFlight),
		slots:    make(chan struct{}, titleMaxConcurrent),
		now:      time.Now,
	}
}

// titleFlight is one fetch in progress; label is valid once done is closed.
type titleFlight struct {
	done  chan struct{}
	label string
}

// resolve returns the title of key, or fallback.
func (c *titleCache) resolve(ctx context.Context, key, fallback string, allow fetchAllowance, fetch titleFetch) string {
	c.mu.Lock()
	now := c.now()
	e, cached := c.cache[key]
	served := cached && !e.outdated(now)
	label := fallback
	if served {
		label = e.label
	}
	if served && now.Before(e.expiry) {
		c.mu.Unlock()
		return label
	}
	flight := c.startLocked(key, fallback, allow, fetch)
	c.mu.Unlock()
	if flight == nil || (served && (e.ok || !c.waitAfterFailure)) {
		return label
	}
	timer := time.NewTimer(c.firstWait)
	defer timer.Stop()
	select {
	case <-flight.done:
		return flight.label
	case <-timer.C:
	case <-ctx.Done():
	}
	return label
}

// startLocked returns the fetch of key in progress, or starts one. It is nil when the caller has no
// allowance (the caller holds mu).
func (c *titleCache) startLocked(key, fallback string, allow fetchAllowance, fetch titleFetch) *titleFlight {
	if flight, ok := c.inflight[key]; ok {
		return flight
	}
	refund, ok := allow()
	if !ok {
		return nil
	}
	flight := &titleFlight{done: make(chan struct{}), label: fallback}
	c.inflight[key] = flight
	go c.run(key, flight, refund, fetch)
	return flight
}

// run waits for a slot, fetches and keeps the answer. Whatever happens (a panic included) the key is
// released, so later callers are never stuck behind a dead fetch. When no slot becomes free, nothing is
// kept, as the other server was not asked, and the fetch is not counted.
func (c *titleCache) run(key string, flight *titleFlight, refund func(), fetch titleFetch) {
	var label string
	outcome, attempted := titleFailed, false
	defer func() {
		if recover() != nil {
			outcome = titleFailed
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		if attempted {
			c.storeLocked(key, nextTitleEntry(c.cache[key], label, flight.label, outcome, c.now()))
			flight.label = c.cache[key].label
		} else {
			refund()
		}
		delete(c.inflight, key)
		close(flight.done)
	}()
	timer := time.NewTimer(c.slotWait)
	defer timer.Stop()
	select {
	case c.slots <- struct{}{}:
	case <-timer.C:
		return
	}
	defer func() { <-c.slots }()
	attempted = true
	ctx, cancel := context.WithTimeout(context.Background(), c.fetchTimeout)
	defer cancel()
	label, outcome = fetch(ctx)
}

// storeLocked keeps e. When the cache is full, the entries that would not be served any more or are failures
// to ask about again go first, and then an arbitrary one.
func (c *titleCache) storeLocked(key string, e titleCacheEntry) {
	if _, exists := c.cache[key]; !exists && len(c.cache) >= titleCacheMaxEntries {
		now := c.now()
		for k, old := range c.cache {
			if old.outdated(now) || (!old.ok && !now.Before(old.expiry)) {
				delete(c.cache, k)
			}
		}
		for k := range c.cache {
			if len(c.cache) < titleCacheMaxEntries {
				break
			}
			delete(c.cache, k)
		}
	}
	c.cache[key] = e
}

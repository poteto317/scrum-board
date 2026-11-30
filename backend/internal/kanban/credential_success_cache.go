package kanban

import (
	"crypto/sha256"
	"encoding/hex"
	"sync"
	"time"
)

const (
	credentialSuccessCacheTTL     = 5 * time.Minute
	credentialSuccessCacheMaxSize = 1024
)

type credentialSuccessEntry struct {
	hash      string
	expiresAt time.Time
	inserted  uint64
}

// credentialSuccessCache remembers successful password checks so Basic (and shared
// verifyCredentials) can skip bcrypt for a short TTL when the DB hash is unchanged.
type credentialSuccessCache struct {
	mu      sync.Mutex
	ttl     time.Duration
	maxSize int
	seq     uint64
	entries map[string]credentialSuccessEntry
}

func newCredentialSuccessCache() *credentialSuccessCache {
	return &credentialSuccessCache{
		ttl:     credentialSuccessCacheTTL,
		maxSize: credentialSuccessCacheMaxSize,
		entries: make(map[string]credentialSuccessEntry),
	}
}

func passwordSHA256Hex(password string) string {
	sum := sha256.Sum256([]byte(password))
	return hex.EncodeToString(sum[:])
}

func credentialSuccessCacheKey(loginKey, pwSHA256 string) string {
	return loginKey + "\x00" + pwSHA256
}

// get reports whether a prior success for this login+password still matches currentHash.
// password is hashed internally; callers do not build cache keys.
func (c *credentialSuccessCache) get(loginKey, password, currentHash string, now time.Time) bool {
	if c == nil || currentHash == "" {
		return false
	}
	key := credentialSuccessCacheKey(loginKey, passwordSHA256Hex(password))
	c.mu.Lock()
	defer c.mu.Unlock()
	ent, ok := c.entries[key]
	if !ok {
		return false
	}
	if now.After(ent.expiresAt) || ent.hash != currentHash {
		delete(c.entries, key)
		return false
	}
	return true
}

// put stores a successful compare. Call only on the miss path after bcrypt succeeded.
// password is hashed internally; callers do not build cache keys.
func (c *credentialSuccessCache) put(loginKey, password, hash string, now time.Time) {
	if c == nil || hash == "" {
		return
	}
	key := credentialSuccessCacheKey(loginKey, passwordSHA256Hex(password))
	c.mu.Lock()
	defer c.mu.Unlock()
	c.evictLocked(now)
	c.seq++
	c.entries[key] = credentialSuccessEntry{
		hash:      hash,
		expiresAt: now.Add(c.ttl),
		inserted:  c.seq,
	}
}

// evictLocked drops expired entries first, then the oldest inserted when still over maxSize.
func (c *credentialSuccessCache) evictLocked(now time.Time) {
	for k, ent := range c.entries {
		if now.After(ent.expiresAt) {
			delete(c.entries, k)
		}
	}
	for len(c.entries) >= c.maxSize {
		var oldestKey string
		var oldestSeq uint64
		first := true
		for k, ent := range c.entries {
			if first || ent.inserted < oldestSeq {
				oldestKey = k
				oldestSeq = ent.inserted
				first = false
			}
		}
		if oldestKey == "" {
			return
		}
		delete(c.entries, oldestKey)
	}
}

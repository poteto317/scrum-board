package kanban

import (
	"testing"
	"time"
)

func TestCredentialSuccessCacheHitMissTTL(t *testing.T) {
	c := newCredentialSuccessCache()
	c.ttl = time.Minute
	now := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	if c.get("admin", "secret", "hash-a", now) {
		t.Fatal("empty cache must miss")
	}
	c.put("admin", "secret", "hash-a", now)
	if !c.get("admin", "secret", "hash-a", now.Add(30*time.Second)) {
		t.Fatal("want hit within TTL with same hash")
	}
	if c.get("admin", "secret", "hash-b", now.Add(30*time.Second)) {
		t.Fatal("hash change must miss")
	}
	if c.get("admin", "secret", "hash-a", now.Add(2*time.Minute)) {
		t.Fatal("expired entry must miss")
	}
}

func TestCredentialSuccessCacheEvictsOldest(t *testing.T) {
	c := newCredentialSuccessCache()
	c.maxSize = 2
	c.ttl = time.Hour
	now := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	c.put("a", "p1", "h1", now)
	c.put("b", "p2", "h2", now.Add(time.Second))
	c.put("c", "p3", "h3", now.Add(2*time.Second))
	if c.get("a", "p1", "h1", now.Add(3*time.Second)) {
		t.Fatal("oldest entry should be evicted")
	}
	if !c.get("b", "p2", "h2", now.Add(3*time.Second)) || !c.get("c", "p3", "h3", now.Add(3*time.Second)) {
		t.Fatal("newer entries should remain")
	}
}

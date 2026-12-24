package kanban

import "sync"

// inFlight remembers for whom work is running in this process, so that nobody has two running at once:
// a user with a project chat would hold several of the shared AI slots for tens of seconds, and a
// network that signs up would get past the limit of failures, which are counted at the end.
type inFlight[K comparable] struct {
	mu     sync.Mutex
	active map[K]struct{}
}

func newInFlight[K comparable]() *inFlight[K] {
	return &inFlight[K]{active: make(map[K]struct{})}
}

// begin marks key as running. It is false when key already has work running;
// the caller must then not call end.
func (s *inFlight[K]) begin(key K) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, running := s.active[key]; running {
		return false
	}
	s.active[key] = struct{}{}
	return true
}

func (s *inFlight[K]) end(key K) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.active, key)
}

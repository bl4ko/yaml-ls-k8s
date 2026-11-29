package proxy

import "sync"

type Tracker struct {
	mu      sync.Mutex
	pending map[string]string
}

func NewTracker() *Tracker {
	return &Tracker{
		pending: make(map[string]string),
	}
}

func (t *Tracker) Track(id string, method string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.pending[id] = method
}

func (t *Tracker) Consume(id string) (string, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	method, ok := t.pending[id]
	if ok {
		delete(t.pending, id)
	}
	return method, ok
}

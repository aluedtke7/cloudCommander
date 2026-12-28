package ecr

import (
	"context"
	"sync"
	"time"
)

// memo remembers what was read, by key. Calls for the same key wait for each
// other, so that all but the first one find the answer there.
type memo[T any] struct {
	mu      sync.Mutex
	entries map[string]*entry[T]
}

type entry[T any] struct {
	turn  chan struct{} // holds a token while someone reads
	value T
	read  time.Time // when it began; zero if there is no value
}

// get returns a value that was read after a point in time. One with the same time
// may be older, because the clock of Windows moves in steps, so it is read again.
// It does not keep a value that comes with an error.
func (m *memo[T]) get(ctx context.Context, key string, since time.Time, read func() (T, error)) (T, error) {
	m.mu.Lock()
	if m.entries == nil {
		m.entries = map[string]*entry[T]{}
	}
	e := m.entries[key]
	if e == nil {
		e = &entry[T]{turn: make(chan struct{}, 1)}
		m.entries[key] = e
	}
	m.mu.Unlock()

	select {
	case e.turn <- struct{}{}:
		defer func() { <-e.turn }()
	case <-ctx.Done():
		var none T
		return none, ctx.Err()
	}
	if e.read.After(since) {
		return e.value, nil
	}
	begin := time.Now()
	value, err := read()
	if err == nil {
		e.value, e.read = value, begin
	}
	return value, err
}

func (m *memo[T]) forget() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.entries = nil
}

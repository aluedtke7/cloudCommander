package jsonfile

import (
	"maps"
	"sync"
)

// Store keeps values by key in a single file.
type Store[T any] struct {
	path string

	mu     sync.Mutex
	values map[string]T
}

// OpenStore reads the file at path. If that fails, it returns the error
// together with an empty store that is ready for use.
func OpenStore[T any](path string) (*Store[T], error) {
	s := &Store[T]{path: path}
	err := Read(path, &s.values)
	if err != nil || s.values == nil {
		s.values = map[string]T{}
	}
	return s, err
}

// Get returns the value for key, or the zero value.
func (s *Store[T]) Get(key string) T {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.values[key]
}

// Set changes a value and saves the file. If that fails, nothing changes.
func (s *Store[T]) Set(key string, value T) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := maps.Clone(s.values)
	next[key] = value
	if err := Write(s.path, next); err != nil {
		return err
	}
	s.values = next
	return nil
}

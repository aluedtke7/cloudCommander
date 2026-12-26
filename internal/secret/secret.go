// Package secret keeps credentials in the keychain of the operating system.
package secret

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"sync"
)

// Backend stores one value. Load returns nil if there is none.
type Backend interface {
	Load() ([]byte, error)
	Save(data []byte) error
}

// Vault holds all secrets of the app in a single keychain entry. macOS asks for
// permission per entry, and does so after every update of an unsigned app.
type Vault struct {
	backend Backend

	mu     sync.Mutex
	loaded bool
	err    error // why the last try to load failed
	values map[string]json.RawMessage
}

// NewVault returns a vault that reads the backend when it is first used.
func NewVault(b Backend) *Vault { return &Vault{backend: b} }

// Retry makes the vault ask for access again after a failure. Otherwise it
// keeps the error, or a user who denies the access would be asked all the time.
func (v *Vault) Retry() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.err = nil
}

// load must succeed before anything is written, or a denied access would wipe
// the existing secrets.
func (v *Vault) load() error {
	if !v.loaded && v.err == nil {
		v.err = v.read()
	}
	return v.err
}

func (v *Vault) read() error {
	data, err := v.backend.Load()
	if err != nil {
		return fmt.Errorf("read keychain: %w", err)
	}
	values := map[string]json.RawMessage{}
	if data != nil {
		if err := json.Unmarshal(data, &values); err != nil {
			// The error would quote parts of the secrets.
			return fmt.Errorf("read keychain: the entry is damaged")
		}
	}
	v.values, v.loaded = values, true
	return nil
}

// Get decodes the secret stored under key into value and reports whether there
// is one.
func (v *Vault) Get(key string, value any) (bool, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if err := v.load(); err != nil {
		return false, err
	}
	data, ok := v.values[key]
	if !ok {
		return false, nil
	}
	if err := json.Unmarshal(data, value); err != nil {
		return false, fmt.Errorf("read keychain: the entry is damaged")
	}
	return true, nil
}

// Set stores value under key.
func (v *Vault) Set(key string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return v.change(func(values map[string]json.RawMessage) { values[key] = data })
}

// Delete removes the secret stored under key, if there is one.
func (v *Vault) Delete(key string) error {
	return v.change(func(values map[string]json.RawMessage) { delete(values, key) })
}

// Keep deletes all secrets whose key is not in keys.
func (v *Vault) Keep(keys []string) error {
	return v.change(func(values map[string]json.RawMessage) {
		maps.DeleteFunc(values, func(key string, _ json.RawMessage) bool { return !slices.Contains(keys, key) })
	})
}

func (v *Vault) change(edit func(map[string]json.RawMessage)) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if err := v.load(); err != nil {
		return err
	}
	next := maps.Clone(v.values)
	edit(next)
	if maps.EqualFunc(next, v.values, func(a, b json.RawMessage) bool { return string(a) == string(b) }) {
		return nil
	}
	data, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if err := v.backend.Save(data); err != nil {
		return fmt.Errorf("write keychain: %w", err)
	}
	v.values = next
	return nil
}

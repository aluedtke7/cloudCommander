//go:build !darwin

package secret

import (
	"errors"
	"fmt"

	"github.com/zalando/go-keyring"
)

// chunkSize stays below the 2560 bytes that Windows allows per entry.
const chunkSize = 2400

// Keychain is the Windows Credential Manager or the Secret Service on Linux.
type Keychain struct {
	// Service names the entries.
	Service string
}

// Load implements Backend.
func (k Keychain) Load() ([]byte, error) { return loadChunks(k.get) }

// Save implements Backend.
func (k Keychain) Save(data []byte) error {
	return saveChunks(data, chunkSize, k.get,
		func(name, value string) error { return keyring.Set(k.Service, name, value) },
		func(name string) error { return keyring.Delete(k.Service, name) })
}

func (k Keychain) get(name string) (string, bool, error) {
	value, err := keyring.Get(k.Service, name)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("%s: %w", name, err)
	}
	return value, true, nil
}

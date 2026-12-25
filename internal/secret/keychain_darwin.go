package secret

import (
	"errors"

	"github.com/keybase/go-keychain"
)

const account = "credentials"

// Keychain is an entry in the user's login keychain. Only the app that created
// it may read it, macOS asks the user about every other one.
type Keychain struct {
	// Service names the entry.
	Service string
}

// Load implements Backend.
func (k Keychain) Load() ([]byte, error) {
	return keychain.GetGenericPassword(k.Service, account, "", "")
}

// Save implements Backend.
func (k Keychain) Save(data []byte) error {
	item := keychain.NewGenericPassword(k.Service, account, k.Service, data, "")
	item.SetSynchronizable(keychain.SynchronizableNo)
	err := keychain.AddItem(item)
	if !errors.Is(err, keychain.ErrorDuplicateItem) {
		return err
	}
	query := keychain.NewItem()
	query.SetSecClass(keychain.SecClassGenericPassword)
	query.SetService(k.Service)
	query.SetAccount(account)
	change := keychain.NewItem()
	change.SetData(data)
	return keychain.UpdateItem(query, change)
}

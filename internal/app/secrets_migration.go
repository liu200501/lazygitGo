package app

import (
	"errors"
	"sync"

	"github.com/egoist/mygo"
)

// previousSecretService is where releases up to 1.34.0 kept their secrets: the
// keychain files them under the app identifier, which has changed since.
const previousSecretService = "dev.tangit.desktop"

// refusedPreviousSecrets remembers the accounts the previous service would not
// give up, so that a declined system prompt is not raised again on every read.
var refusedPreviousSecrets sync.Map

// migratingKeychain reads a secret the current service lacks from the previous
// one and keeps it under the current service from then on.
type migratingKeychain struct {
	current, previous sshKeychain
	refused           *sync.Map
}

// mygoKeychain is mygo's secret store as the profile store uses it: Set takes
// no options there, whatever mygo's takes.
type mygoKeychain struct{ mygo.SecretsModule }

func (k mygoKeychain) Set(account string, value []byte) error {
	return k.SecretsModule.Set(account, value)
}

func appKeychain() sshKeychain {
	return migratingKeychain{
		current:  mygoKeychain{mygo.Secrets},
		previous: mygoKeychain{mygo.Secrets.Service(previousSecretService)},
		refused:  &refusedPreviousSecrets,
	}
}

func (k migratingKeychain) Set(account string, value []byte) error {
	return k.current.Set(account, value)
}

func (k migratingKeychain) Get(account string) ([]byte, error) {
	value, err := k.current.Get(account)
	if !errors.Is(err, mygo.ErrSecretNotFound) {
		return value, err
	}
	if _, refused := k.refused.Load(account); refused {
		return nil, mygo.ErrSecretNotFound
	}
	value, previousErr := k.previous.Get(account)
	if previousErr != nil {
		if !errors.Is(previousErr, mygo.ErrSecretNotFound) {
			k.refused.Store(account, true)
		}
		// The current service answered: the secret is simply not saved, and
		// typing it again stores it there.
		return nil, err
	}
	// A failed copy only means the next read comes here again.
	_ = k.current.Set(account, value)
	return value, nil
}

// Delete removes both copies, so that a deleted secret does not come back from
// the previous service.
func (k migratingKeychain) Delete(account string) error {
	return errors.Join(k.current.Delete(account), k.previous.Delete(account))
}

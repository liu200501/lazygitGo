package app

import (
	"errors"
	"sync"
	"testing"

	"github.com/egoist/mygo"
)

type memoryKeychain struct {
	values                    map[string]string
	getErr, setErr, deleteErr error
	reads                     int
}

func newMemoryKeychain(values map[string]string) *memoryKeychain {
	if values == nil {
		values = map[string]string{}
	}
	return &memoryKeychain{values: values}
}

func (k *memoryKeychain) Set(account string, value []byte) error {
	if k.setErr != nil {
		return k.setErr
	}
	k.values[account] = string(value)
	return nil
}

func (k *memoryKeychain) Get(account string) ([]byte, error) {
	k.reads++
	if k.getErr != nil {
		return nil, k.getErr
	}
	value, ok := k.values[account]
	if !ok {
		return nil, mygo.ErrSecretNotFound
	}
	return []byte(value), nil
}

func (k *memoryKeychain) Delete(account string) error {
	if k.deleteErr != nil {
		return k.deleteErr
	}
	delete(k.values, account)
	return nil
}

func TestSecretsMoveFromThePreviousService(t *testing.T) {
	current, previous := newMemoryKeychain(nil), newMemoryKeychain(map[string]string{"token": "old"})
	keychain := migratingKeychain{current: current, previous: previous, refused: &sync.Map{}}

	if value, err := keychain.Get("token"); err != nil || string(value) != "old" {
		t.Fatalf("Get = %q, %v, want the previous value", value, err)
	}
	if current.values["token"] != "old" {
		t.Fatalf("current service holds %q, want the copied value", current.values["token"])
	}
	if _, err := keychain.Get("absent"); !errors.Is(err, mygo.ErrSecretNotFound) {
		t.Fatalf("Get of an unsaved secret = %v, want not found", err)
	}
	if err := keychain.Set("token", []byte("new")); err != nil {
		t.Fatal(err)
	}
	if value, err := keychain.Get("token"); err != nil || string(value) != "new" {
		t.Fatalf("Get after Set = %q, %v, want the new value", value, err)
	}
	if err := keychain.Delete("token"); err != nil {
		t.Fatal(err)
	}
	if _, err := keychain.Get("token"); !errors.Is(err, mygo.ErrSecretNotFound) {
		t.Fatalf("a deleted secret came back: %v", err)
	}
}

func TestSecretMigrationFailures(t *testing.T) {
	unavailable := errors.New("unavailable")

	t.Run("a refused previous secret is asked for once", func(t *testing.T) {
		current, previous := newMemoryKeychain(nil), newMemoryKeychain(nil)
		previous.getErr = unavailable
		keychain := migratingKeychain{current: current, previous: previous, refused: &sync.Map{}}
		for range 3 {
			if _, err := keychain.Get("token"); !errors.Is(err, mygo.ErrSecretNotFound) {
				t.Fatalf("Get = %v, want not found", err)
			}
		}
		if previous.reads != 1 {
			t.Fatalf("previous service read %d times, want 1", previous.reads)
		}
	})

	t.Run("an unavailable keychain is reported", func(t *testing.T) {
		current, previous := newMemoryKeychain(nil), newMemoryKeychain(map[string]string{"token": "old"})
		current.getErr = unavailable
		keychain := migratingKeychain{current: current, previous: previous, refused: &sync.Map{}}
		if _, err := keychain.Get("token"); !errors.Is(err, unavailable) || previous.reads != 0 {
			t.Fatalf("Get = %v after %d previous reads, want the current error", err, previous.reads)
		}
	})

	t.Run("a failed copy still returns the secret", func(t *testing.T) {
		current, previous := newMemoryKeychain(nil), newMemoryKeychain(map[string]string{"token": "old"})
		current.setErr = unavailable
		keychain := migratingKeychain{current: current, previous: previous, refused: &sync.Map{}}
		if value, err := keychain.Get("token"); err != nil || string(value) != "old" {
			t.Fatalf("Get = %q, %v, want the previous value", value, err)
		}
	})

	t.Run("a copy that cannot be deleted is reported", func(t *testing.T) {
		current, previous := newMemoryKeychain(nil), newMemoryKeychain(map[string]string{"token": "old"})
		previous.deleteErr = unavailable
		keychain := migratingKeychain{current: current, previous: previous, refused: &sync.Map{}}
		if err := keychain.Delete("token"); !errors.Is(err, unavailable) {
			t.Fatalf("Delete = %v, want the previous service's error", err)
		}
	})
}

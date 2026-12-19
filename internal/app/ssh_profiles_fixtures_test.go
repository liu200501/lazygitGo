package app

import (
	"errors"
)

type fakeSSHKeychain struct {
	values map[string][]byte
	fail   bool
}

func (f *fakeSSHKeychain) Set(account string, value []byte) error {
	if f.fail {
		return errors.New("keychain write failed")
	}
	if f.values == nil {
		f.values = map[string][]byte{}
	}
	f.values[account] = append([]byte(nil), value...)
	return nil
}

func (f *fakeSSHKeychain) Get(account string) ([]byte, error) {
	if f.fail {
		return nil, errors.New("keychain read failed")
	}
	value, ok := f.values[account]
	if !ok {
		return nil, errors.New("not found")
	}
	return append([]byte(nil), value...), nil
}

func (f *fakeSSHKeychain) Delete(account string) error {
	if f.fail {
		return errors.New("keychain delete failed")
	}
	delete(f.values, account)
	return nil
}

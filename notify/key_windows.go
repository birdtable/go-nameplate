package notify

import (
	"errors"
	"fmt"

	"golang.org/x/sys/windows/registry"
)

// senders is where Windows looks up who sends a notification, for this user alone. Each has a key of its own
// there, named by its identifier. Without one Windows shows nothing and gives no error.
const senders = `Software\Classes\AppUserModelId\`

// shownName is the value that holds the name a person sees.
const shownName = "DisplayName"

// register writes the key of identifier, with the name that a person sees.
func register(identifier, name string) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, senders+identifier, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("notify: write the registry key of %s: %w", identifier, err)
	}
	if err := errors.Join(key.SetStringValue(shownName, name), key.Close()); err != nil {
		return fmt.Errorf("notify: write the registry key of %s: %w", identifier, err)
	}
	return nil
}

// registered returns the name in the key of identifier. It gives ErrNoApp when there is no key, or one
// without a name.
func registered(identifier string) (name string, err error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, senders+identifier, registry.QUERY_VALUE)
	if err == nil {
		name, _, err = key.GetStringValue(shownName)
		err = errors.Join(err, key.Close())
	}
	switch {
	case errors.Is(err, registry.ErrNotExist):
		return "", fmt.Errorf("%w: %s has no registry key: call Register first", ErrNoApp, identifier)
	case err != nil:
		return "", fmt.Errorf("notify: read the registry key of %s: %w", identifier, err)
	}
	return name, nil
}

// forget deletes the key of identifier. Windows refuses that for a key with others below it, so nobody
// else's goes with it. One that is not there is no error.
func forget(identifier string) error {
	err := registry.DeleteKey(registry.CURRENT_USER, senders+identifier)
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return fmt.Errorf("notify: delete the registry key of %s: %w", identifier, err)
	}
	return nil
}

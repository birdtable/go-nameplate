package notify

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows/registry"

	nameplate "github.com/birdtable/go-nameplate"
)

// senders is where Windows looks up who sends a notification, for this user alone. Each has a key of its own
// there, named by its identifier. Without one Windows shows nothing and gives no error.
const senders = `Software\Classes\AppUserModelId\`

const (
	// shownName is the value that holds the name a person sees.
	shownName = "DisplayName"
	// shownIcon is the value that holds the path of the picture. Windows shows none for the path of an .exe.
	shownIcon = "IconUri"
)

// register writes the key of p, with the name that a person sees and the picture's path. Without a picture
// it takes out the path that an earlier release wrote.
func register(_ context.Context, p nameplate.Part, name string) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, senders+p.Identifier, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("notify: write the registry key of %s: %w", p.Identifier, err)
	}
	err = key.SetStringValue(shownName, name)
	if file := picture(p); file != "" {
		err = errors.Join(err, key.SetStringValue(shownIcon, file))
	} else if gone := key.DeleteValue(shownIcon); !errors.Is(gone, registry.ErrNotExist) {
		err = errors.Join(err, gone)
	}
	if err := errors.Join(err, key.Close()); err != nil {
		return fmt.Errorf("notify: write the registry key of %s: %w", p.Identifier, err)
	}
	return nil
}

// picture returns the path of the picture that nameplate pack put beside p's program, in the release that
// the running program is of. It returns "" for whatever stands in the way: a notification without an icon is
// better than none. Beside refuses a Name that is a path, so the file lies in the program's own folder.
func picture(p nameplate.Part) string {
	self, err := os.Executable()
	if err != nil {
		return ""
	}
	program, err := p.Beside(self)
	if err != nil {
		return ""
	}
	file := filepath.Join(filepath.Dir(program), p.Name+".ico")
	if info, err := os.Stat(file); err != nil || !info.Mode().IsRegular() {
		return ""
	}
	return file
}

// registered returns a value in the key of identifier. It gives ErrNoApp when there is no key, or one
// without that value, or with an empty one.
func registered(identifier, value string) (content string, err error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, senders+identifier, registry.QUERY_VALUE)
	if err == nil {
		content, _, err = key.GetStringValue(value)
		err = errors.Join(err, key.Close())
	}
	switch {
	case errors.Is(err, registry.ErrNotExist), err == nil && content == "":
		return "", fmt.Errorf("%w: %s has no registry key with a %s: call Register first", ErrNoApp, identifier, value)
	case err != nil:
		return "", fmt.Errorf("notify: read the registry key of %s: %w", identifier, err)
	}
	return content, nil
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

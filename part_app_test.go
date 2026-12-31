//go:build !windows

package nameplate_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// release lays the macOS form out in a new folder and gives its root, the two
// programs in the app and their links in the root.
func release(t *testing.T) (root, main, helper string, links map[string]string) {
	t.Helper()
	root = folder(t)
	contents := filepath.Join(root, "demo-app", "Demo.app", "Contents")
	main = put(t, filepath.Join(contents, "MacOS", "Demo"))
	helper = put(t, filepath.Join(contents, "Helpers", "Demo Engine.app", "Contents", "MacOS", "Demo Engine"))
	links = map[string]string{}
	for name, file := range map[string]string{"demo": main, "demo-engine": helper} {
		target, err := filepath.Rel(root, file)
		if err != nil {
			t.Fatal(err)
		}
		links[name] = filepath.Join(root, name)
		if err := os.Symlink(target, links[name]); err != nil {
			t.Fatal(err)
		}
	}
	return root, main, helper, links
}

// The callers are the main part, a part in Helpers, and a link to each.
func TestBesideAndTypedInTheApp(t *testing.T) {
	t.Parallel()
	_, main, helper, links := release(t)
	for _, caller := range []string{main, helper, links["demo"], links["demo-engine"]} {
		for _, c := range []struct {
			call string
			find func(string) (string, error)
			want string
		}{
			{"Beside of the main part", mainPart().Beside, main},
			{"Beside of the engine", engine().Beside, helper},
			{"Typed of the main part", mainPart().Typed, links["demo"]},
			{"Typed of the engine", engine().Typed, links["demo-engine"]},
		} {
			if got, err := c.find(caller); err != nil || got != c.want {
				t.Errorf("%s from %s = %q, %v, want %q", c.call, caller, got, err, c.want)
			}
		}
	}
}

func TestAPartMissingFromTheAppIsNotExist(t *testing.T) {
	t.Parallel()
	_, main, helper, links := release(t)
	for _, path := range []string{helper, links["demo-engine"]} {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	for call, find := range map[string]func(string) (string, error){"Beside": engine().Beside, "Typed": engine().Typed} {
		if got, err := find(main); got != "" || !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s = %q, %v, want an error that is fs.ErrNotExist", call, got, err)
		}
	}
}

// What it costs when this fails: an app that was moved by itself takes a file
// of some other folder for its link.
func TestTypedRefusesAnAppOutsideItsReleaseFolder(t *testing.T) {
	t.Parallel()
	dir := folder(t)
	main := put(t, filepath.Join(dir, "apps", "Demo.app", "Contents", "MacOS", "Demo"))
	put(t, filepath.Join(dir, "demo"))
	if got, err := mainPart().Typed(main); got != "" || !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Typed = %q, %v, want an error that is fs.ErrNotExist", got, err)
	}
}

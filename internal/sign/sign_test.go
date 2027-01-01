package sign_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/go-nameplate/internal/sign"
)

// TestMain lets this test binary stand in for rcodesign: App calls a program by its path, with no
// variable of ours in its environment, so the arguments are what tells the two uses apart.
func TestMain(m *testing.M) {
	if len(os.Args) == 3 && os.Args[1] == "sign" {
		os.Exit(standIn(os.Args[2]))
	}
	os.Exit(m.Run())
}

// standIn changes the program, and writes a seal that says what is in its home.
func standIn(app string) int {
	if filepath.Base(app) == "Fails.app" {
		return 3
	}
	program, seal := filepath.Join(app, "MacOS", "Demo"), filepath.Join(app, "Seal")
	if filepath.Base(app) == "Link.app" {
		return exitOf(os.Symlink(program, seal))
	}
	body := must(os.ReadFile(program))
	home := "an empty home"
	if entries := must(os.ReadDir(os.Getenv("HOME"))); len(entries) > 0 {
		home = "a home with " + entries[0].Name()
	}
	return exitOf(errors.Join(
		os.WriteFile(program, append(body, " signed"...), 0o600),
		os.WriteFile(seal, []byte(home), 0o600)))
}

func exitOf(err error) int {
	if err != nil {
		return 4
	}
	return 0
}

// must ends the stand-in, with the error on its stderr.
func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

func self(t *testing.T) string {
	t.Helper()
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func filesOf(app string) []sign.File {
	return []sign.File{
		{Name: app + "/MacOS/Demo", Program: true, Body: []byte("program")},
		{Name: app + "/Info", Body: []byte("info")},
	}
}

// holds tells what is in the folder.
func holds(t *testing.T, folder string) []string {
	t.Helper()
	entries, err := os.ReadDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

// What comes back is the whole app, signed, and the folder it was signed in is gone, with the one that a
// killed run left. A file that is no such folder stays.
func TestAppReturnsTheSignedFilesAndLeavesNothing(t *testing.T) {
	t.Parallel()
	work := t.TempDir()
	const left = ".nameplate-0123456789abcdef"
	if err := os.MkdirAll(filepath.Join(work, left, "tree"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{left + ".lock", "demo.tar.gz"} {
		if err := os.WriteFile(filepath.Join(work, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := sign.App(t.Context(), self(t), work, "demo-app/Demo.app", filesOf("demo-app/Demo.app"))
	if err != nil {
		t.Fatal(err)
	}
	want := []sign.File{
		{Name: "demo-app/Demo.app/Info", Body: []byte("info")},
		{Name: "demo-app/Demo.app/MacOS/Demo", Program: true, Body: []byte("program signed")},
		{Name: "demo-app/Demo.app/Seal", Body: []byte("an empty home")},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
	if names := holds(t, work); !reflect.DeepEqual(names, []string{"demo.tar.gz"}) {
		t.Errorf("left behind: %q", names)
	}
}

// What it costs when this fails: a release goes out unsigned, and macOS kills its programs at their start.
func TestASignerThatFailsIsAnErrorAndLeavesNothing(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, path, app, says string }{
		{"it ends with 3", self(t), "Fails.app", "ended with 3"},
		{"it is not there", filepath.Join(t.TempDir(), "rcodesign"), "Demo.app", "rcodesign"},
		{"a path that is not absolute", "rcodesign", "Demo.app", "must be absolute"},
	} {
		work := t.TempDir()
		got, err := sign.App(t.Context(), c.path, work, c.app, filesOf(c.app))
		if err == nil || !strings.Contains(err.Error(), c.says) || got != nil {
			t.Errorf("%s: %d files, %v, want an error with %q", c.name, len(got), err, c.says)
		}
		if names := holds(t, work); len(names) != 0 {
			t.Errorf("%s: left behind: %q", c.name, names)
		}
	}
}

// No file is written outside the folder that App makes.
func TestAFileOutsideTheTreeIsRefused(t *testing.T) {
	t.Parallel()
	work := t.TempDir()
	files := append(filesOf("Demo.app"), sign.File{Name: "../../../outside", Body: []byte("x")})
	if _, err := sign.App(t.Context(), self(t), filepath.Clean(work), "Demo.app", files); err == nil {
		t.Error("no error")
	}
	if names := holds(t, work); len(names) != 0 {
		t.Errorf("left behind: %q", names)
	}
}

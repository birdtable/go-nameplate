package nameplate_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-nameplate"
)

func mainPart() nameplate.Part {
	return nameplate.Part{Name: "demo", Title: "Demo", Identifier: "com.example.demo"}
}

func engine() nameplate.Part {
	return nameplate.Part{Name: "demo-engine", Title: "Demo Engine", Identifier: "com.example.demo.engine"}
}

// folder is an empty folder by its path with every link followed, as Beside
// and Typed answer.
func folder(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func put(t *testing.T, path string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// A release for Windows has files that end in ".exe", and the caller's own name
// says which it is.
func TestBesideAndTypedInAPlainFolder(t *testing.T) {
	t.Parallel()
	for _, exe := range []string{"", ".exe"} {
		dir := folder(t)
		caller := put(t, filepath.Join(dir, mainPart().Name+exe))
		want := put(t, filepath.Join(dir, engine().Name+exe))
		for call, find := range map[string]func(string) (string, error){"Beside": engine().Beside, "Typed": engine().Typed} {
			if got, err := find(caller); err != nil || got != want {
				t.Errorf("%s = %q, %v, want %q", call, got, err, want)
			}
		}
	}
}

func TestAMissingPartIsNotExist(t *testing.T) {
	t.Parallel()
	dir := folder(t)
	caller := put(t, filepath.Join(dir, mainPart().Name))
	for call, find := range map[string]func(string) (string, error){"Beside": engine().Beside, "Typed": engine().Typed} {
		if got, err := find(caller); got != "" || !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s = %q, %v, want an error that is fs.ErrNotExist", call, got, err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, engine().Name), 0o700); err != nil {
		t.Fatal(err)
	}
	for call, find := range map[string]func(string) (string, error){"Beside": engine().Beside, "Typed": engine().Typed} {
		if got, err := find(caller); got != "" || !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s with a folder in the part's place = %q, %v", call, got, err)
		}
	}
}

// What it costs when this fails: a part whose names are a path leads a caller
// to start a file outside its release.
func TestBesideAndTypedRefuseAPartOrAPathTheyCannotUse(t *testing.T) {
	t.Parallel()
	dir := folder(t)
	caller := put(t, filepath.Join(dir, "release", mainPart().Name))
	put(t, filepath.Join(dir, "outside"))
	climbing := nameplate.Part{Name: "../outside", Title: "Outside"}
	climbingTitle := nameplate.Part{Name: mainPart().Name, Title: "../outside"}
	for name, part := range map[string]nameplate.Part{"a name": climbing, "a title": climbingTitle, "no names": {}} {
		if got, err := part.Beside(caller); got != "" || err == nil {
			t.Errorf("%s: Beside = %q, %v", name, got, err)
		}
		if got, err := part.Typed(caller); got != "" || err == nil {
			t.Errorf("%s: Typed = %q, %v", name, got, err)
		}
	}
	for name, path := range map[string]string{"an empty path": "", "a path that is not there": filepath.Join(dir, "none")} {
		if got, err := mainPart().Beside(path); got != "" || err == nil {
			t.Errorf("%s: Beside = %q, %v", name, got, err)
		}
	}
}

func TestNamedTakesEitherName(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]bool{
		"demo-engine": true,
		"Demo Engine": true,
		filepath.Join("some", "where", "demo-engine"): true,
		"DEMO-ENGINE":     folds,
		"demo-engine.exe": dropsExe,
		"demo":            false,
		"demo-engine-old": false,
		"":                false,
	} {
		if got := engine().Named(name); got != want {
			t.Errorf("Named(%q) = %v, want %v", name, got, want)
		}
	}
	if (nameplate.Part{}).Named(".") {
		t.Error("a part with no names is named by \".\"")
	}
}

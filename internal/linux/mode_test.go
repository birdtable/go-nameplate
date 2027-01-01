//go:build !windows

package linux_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-nameplate/internal/linux"
)

// A folder or file that is there with a narrow mode, as a narrow umask leaves
// it, gets the mode of a package's files.
func TestWriteSetsTheModesOfAPackage(t *testing.T) {
	t.Parallel()
	out := t.TempDir()
	file := filepath.Join(out, filepath.FromSlash(entry))
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := linux.Write(plate(), []byte(drawing), picture, out); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]fs.FileMode{"usr": 0o755, filepath.Dir(entry): 0o755, entry: 0o644, scaled: 0o644} {
		info, err := os.Stat(filepath.Join(out, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != want {
			t.Errorf("%s: mode %o, want %o", name, got, want)
		}
	}
}

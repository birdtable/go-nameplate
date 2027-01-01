//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// What it costs when this fails: a pull request's drawing is a link to a file elsewhere on the machine
// that packs, and that file goes into the release.
func TestADrawingThatIsALinkIsRefused(t *testing.T) {
	t.Parallel()
	elsewhere := filepath.Join(t.TempDir(), "elsewhere.svg")
	if err := os.WriteFile(elsewhere, []byte(goodDrawing), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{elsewhere, "real.svg"} {
		data := write(t, goodData, goodDrawing)
		art := filepath.Join(filepath.Dir(data), "art")
		if err := os.Rename(filepath.Join(art, "demo.svg"), filepath.Join(art, "real.svg")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, filepath.Join(art, "demo.svg")); err != nil {
			t.Fatal(err)
		}
		if code, _, errOut := call(t, "check", "--data", data); code != exitRed || !strings.Contains(errOut, "read the drawing") {
			t.Errorf("a link to %s: exit %d, stderr %q", target, code, errOut)
		}
	}
}

package sums_test

import (
	"crypto/sha256"
	"strings"
	"testing"

	"github.com/birdtable/go-nameplate/internal/sums"
)

func line(digit, rest string) string { return strings.Repeat(digit, 64) + rest + "\n" }

// Only the archive's own 64 digits change, in either form that sha256sum writes.
func TestWithChangesOneLineAlone(t *testing.T) {
	t.Parallel()
	sum := [sha256.Size]byte{0xab, 31: 0xcd}
	const digits = "ab000000000000000000000000000000000000000000000000000000000000cd"
	for _, mark := range []string{"  ", " *"} {
		file := "# a note\n" + line("1", mark+"other-a.tar.gz") + line("2", mark+"a.tar.gz") + line("3", mark+"a.tar.gz.sbom")
		want := strings.Replace(file, strings.Repeat("2", 64), digits, 1)
		got, err := sums.With([]byte(file), "a.tar.gz", sum)
		if err != nil || string(got) != want {
			t.Errorf("%q: %v\n%s\nwant\n%s", mark, err, got, want)
		}
		if back, err := sums.Of(got, "a.tar.gz"); err != nil || back != sum {
			t.Errorf("%q: read back %x, %v", mark, back, err)
		}
	}
}

// What it costs when this fails: a release's checksum is written for another file, or read from a line
// that says nothing of this one.
func TestAFileWithoutOneLineForTheArchiveIsRefused(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, file, says string }{
		{"empty", "", "no sha256 line"},
		{"only a longer name", line("1", "  x-a.tar.gz"), "no sha256 line"},
		{"a sha1", strings.Repeat("1", 40) + "  a.tar.gz\n", "no sha256 line"},
		{"two lines", line("1", "  a.tar.gz") + line("2", " *a.tar.gz"), "more than one line"},
	} {
		if _, err := sums.Of([]byte(c.file), "a.tar.gz"); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("Of, %s: %v, want an error with %q", c.name, err, c.says)
		}
		if _, err := sums.With([]byte(c.file), "a.tar.gz", [sha256.Size]byte{}); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("With, %s: %v, want an error with %q", c.name, err, c.says)
		}
	}
	if _, err := sums.Of([]byte(line("g", "  a.tar.gz")), "a.tar.gz"); err == nil {
		t.Error("Of, no hex: no error")
	}
}

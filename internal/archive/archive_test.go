package archive_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-nameplate/internal/archive"
)

func limits() archive.Limits { return archive.Limits{Entries: 10, Bytes: 1 << 20} }

func file(name string) tar.Header {
	return tar.Header{Typeflag: tar.TypeReg, Name: name, Mode: 0o644, Size: 1}
}

func link(name, target string) tar.Header {
	return tar.Header{Typeflag: tar.TypeSymlink, Name: name, Mode: 0o777, Linkname: target}
}

// tarOf writes an archive with those headers, and one byte for each file. It writes what this package's
// own Write never would.
func tarOf(t *testing.T, headers ...tar.Header) []byte {
	t.Helper()
	var plain bytes.Buffer
	to := tar.NewWriter(&plain)
	for _, header := range headers {
		if err := to.WriteHeader(&header); err != nil {
			t.Fatal(err)
		}
		if header.Size > 0 {
			if _, err := to.Write(bytes.Repeat([]byte("x"), int(header.Size))); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := to.Close(); err != nil {
		t.Fatal(err)
	}
	return plain.Bytes()
}

func zipped(t *testing.T, plain []byte) []byte {
	t.Helper()
	var file bytes.Buffer
	to := gzip.NewWriter(&file)
	if _, err := to.Write(plain); err != nil {
		t.Fatal(err)
	}
	if err := to.Close(); err != nil {
		t.Fatal(err)
	}
	return file.Bytes()
}

// What is read is what was written, whole, and the same entries give the same bytes with no time of the
// packing in them.
func TestReadGivesBackWhatWriteWrote(t *testing.T) {
	t.Parallel()
	at := time.Unix(1_700_000_000, 0)
	owner := archive.Owner{UID: 501, GID: 20, User: "builder", Group: "staff"}
	entries := []archive.Entry{
		{Name: "demo", Kind: archive.File, Mode: 0o755, Time: at, Owner: owner, Body: []byte("program")},
		{Name: "docs", Kind: archive.Folder, Mode: 0o750, Time: at, Owner: owner},
		{Name: "docs/" + strings.Repeat("long", 40), Kind: archive.File, Mode: 0o600, Time: at, Owner: owner, Body: []byte{}},
		{Name: "docs/latest", Kind: archive.Link, Mode: 0o777, Time: at, Owner: owner, Target: "../demo"},
	}
	var first, second bytes.Buffer
	for _, to := range []*bytes.Buffer{&first, &second} {
		if err := archive.Write(to, entries); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(first.Bytes(), second.Bytes()) {
		t.Error("two writes gave two archives")
	}
	if head := first.Bytes()[3:8]; !bytes.Equal(head, make([]byte, 5)) {
		t.Errorf("the gzip header has a name or a time: %x", head)
	}
	got, err := archive.Read(&first, limits())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, entries) {
		t.Errorf("read back\n%+v\nwant\n%+v", got, entries)
	}
}

// The forms that build tools write are taken: a "./" before each name, and the folder itself.
func TestReadTakesNamesThatBeginWithADot(t *testing.T) {
	t.Parallel()
	plain := tarOf(t, tar.Header{Typeflag: tar.TypeDir, Name: "./", Mode: 0o755}, file("./demo"))
	got, err := archive.Read(bytes.NewReader(zipped(t, plain)), limits())
	if err != nil || len(got) != 1 || got[0].Name != "demo" {
		t.Errorf("got %+v, %v", got, err)
	}
}

// What it costs when this fails: an archive writes a file outside the folder it is unpacked in, or holds
// something that its check never saw.
func TestReadRefusesAHostileArchive(t *testing.T) {
	t.Parallel()
	root := file("demo")
	root.Mode = 0o4755
	record := file("demo")
	record.PAXRecords = map[string]string{"SCHILY.xattr.user.note": "x"}
	for _, c := range []struct {
		name    string
		headers []tar.Header
		says    string
	}{
		{"a path out of the folder", []tar.Header{file("../demo")}, "no clean path"},
		{"a path out and in again", []tar.Header{file("a/../../demo")}, "no clean path"},
		{"an absolute path", []tar.Header{file("/etc/demo")}, "no clean path"},
		{"a name too long", []tar.Header{file(strings.Repeat(strings.Repeat("a", 127)+"/", 8) + "a")}, "1025 bytes long, and the most is 1024"},
		{"a name of too many folders", []tar.Header{file(strings.Repeat("a/", 32) + "a")}, "has 33 parts, and the most is 32"},
		{"a path with a backslash", []tar.Header{file(`..\demo`)}, "cannot be kept on every system"},
		{"a device's name", []tar.Header{file("docs/NUL")}, "cannot be kept on every system"},
		{"a link out of the folder", []tar.Header{link("demo", "../demo")}, "leads out of the archive"},
		{"a link far out of the folder", []tar.Header{link("a/b/demo", "../../../demo")}, "leads out of the archive"},
		{"an absolute link", []tar.Header{link("demo", "/etc/passwd")}, "another form"},
		{"a link that goes up after a name", []tar.Header{link("a/demo", "b/../../demo")}, "another form"},
		{"a link with a backslash", []tar.Header{link("demo", `..\demo`)}, "another form"},
		{"a file below a link", []tar.Header{link("a", "b"), file("a/demo")}, "which is no folder"},
		{"a link above a file that came first", []tar.Header{file("a/demo"), link("a", "b")}, "which is no folder"},
		{"a file below a file", []tar.Header{file("a"), file("a/demo")}, "which is no folder"},
		{"a name twice", []tar.Header{file("demo"), file("demo")}, "twice"},
		{"two names that are one on a Mac", []tar.Header{file("demo"), file("DEMO")}, "one name on some systems"},
		{"two folders that are one on a Mac", []tar.Header{file("a/x"), file("A/y")}, "one name on some systems"},
		{"a hard link", []tar.Header{{Typeflag: tar.TypeLink, Name: "demo", Linkname: "other", Mode: 0o644}}, "no file, folder or symbolic link"},
		{"a pipe", []tar.Header{{Typeflag: tar.TypeFifo, Name: "demo", Mode: 0o644}}, "no file, folder or symbolic link"},
		{"a device", []tar.Header{{Typeflag: tar.TypeChar, Name: "demo", Mode: 0o644}}, "no file, folder or symbolic link"},
		{"a program that runs as its owner", []tar.Header{root}, "more than permission bits"},
		{"a record nobody reads", []tar.Header{record}, "which would be lost"},
	} {
		got, err := archive.Read(bytes.NewReader(zipped(t, tarOf(t, c.headers...))), limits())
		if !errors.Is(err, archive.ErrRefused) || !strings.Contains(err.Error(), c.says) || got != nil {
			t.Errorf("%s: %d entries, %v, want a refusal with %q", c.name, len(got), err, c.says)
		}
	}
}

// The longest name, and the one of the most folders, are still taken.
func TestReadTakesANameAtItsLimits(t *testing.T) {
	t.Parallel()
	long := strings.Repeat(strings.Repeat("a", 127)+"/", 7) + strings.Repeat("a", 128)
	for _, name := range []string{long, strings.Repeat("b/", 31) + "b"} {
		got, err := archive.Read(bytes.NewReader(zipped(t, tarOf(t, file(name)))), limits())
		if err != nil || len(got) != 1 || got[0].Name != name {
			t.Errorf("a name of %d bytes: %d entries, %v", len(name), len(got), err)
		}
	}
}

// What it costs when this fails: a small archive fills the memory of the machine that checks it.
func TestReadStopsAtItsLimits(t *testing.T) {
	t.Parallel()
	plain := tarOf(t, file("a"), file("b"))
	size := int64(len(plain))
	for _, c := range []struct {
		name   string
		limits archive.Limits
		says   string
	}{
		{"just enough", archive.Limits{Entries: 2, Bytes: size}, ""},
		{"an entry too many", archive.Limits{Entries: 1, Bytes: size}, "more than 1 entries"},
		{"a byte too many", archive.Limits{Entries: 2, Bytes: size - 1}, "larger than the limit"},
		{"no limit for the entries", archive.Limits{Bytes: size}, "must be more than zero"},
		{"no limit for the bytes", archive.Limits{Entries: 2}, "must be more than zero"},
	} {
		_, err := archive.Read(bytes.NewReader(zipped(t, plain)), c.limits)
		if c.says == "" && err != nil || c.says != "" && (err == nil || !strings.Contains(err.Error(), c.says)) {
			t.Errorf("%s: %v, want %q", c.name, err, c.says)
		}
	}
}

// What it costs when this fails: an archive holds more for another tool than it does for this one.
func TestReadRefusesAFileThatIsNotOneWholeArchive(t *testing.T) {
	t.Parallel()
	plain := tarOf(t, file("demo"))
	good := zipped(t, plain)
	for _, c := range []struct {
		name string
		file []byte
		says string
	}{
		{"no gzip", plain, "no gzip file"},
		{"cut short", good[:len(good)-9], "cannot be read"},
		{"words after it", append(bytes.Clone(good), "more"...), "cannot be read"},
		{"a second archive after it", append(bytes.Clone(good), good...), "something follows the archive's end"},
		{"something after the end inside", zipped(t, append(bytes.Clone(plain), 'x')), "something follows the archive's end"},
	} {
		if _, err := archive.Read(bytes.NewReader(c.file), limits()); !errors.Is(err, archive.ErrRefused) || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v, want a refusal with %q", c.name, err, c.says)
		}
	}
}

// An entry of no kind is an error, and not a file.
func TestWriteRefusesAnEntryOfNoKind(t *testing.T) {
	t.Parallel()
	if err := archive.Write(io.Discard, []archive.Entry{{Name: "demo"}}); err == nil {
		t.Error("no error")
	}
}

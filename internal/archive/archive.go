// Package archive reads and writes a release's tar.gz in memory.
//
// Built on: the standard library, and go-files/portable for the names every system can keep.
// Adds: a reader that takes an archive as something hostile, and a writer whose bytes follow from
// the entries alone.
// Configured by: the caller, through Limits.
package archive

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"
	"time"

	"github.com/birdtable/go-files/portable"
)

// ErrRefused is what every refusal of Read wraps: the archive is not one this package takes.
var ErrRefused = errors.New("the archive is refused")

// Kind is what an entry is. There are three; Read refuses every other one tar knows.
type Kind int

// The kinds of an entry.
const (
	File Kind = iota + 1
	Folder
	Link
)

// Owner is whom an archive says a file belongs to.
type Owner struct {
	UID, GID    int
	User, Group string
}

// Entry is one file, folder or symbolic link.
type Entry struct {
	// Name is the path from the archive's root, with /, clean, and with no / at its end.
	Name string
	Kind Kind
	// Mode holds permission bits alone.
	Mode  fs.FileMode
	Time  time.Time
	Owner Owner
	// Body is a File's content, and Target where a Link points, relative to the link's own folder.
	Body   []byte
	Target string
}

// The most of a name that Read takes. tar itself has room for a name of a megabyte, and each folder in
// a name is kept on its own: without these, one small entry fills the memory.
const (
	mostNameBytes = 1024
	mostNameParts = 32
)

// Limits hold what Read takes into memory. Both are more than zero.
type Limits struct {
	Entries int
	// Bytes is the size of the whole archive once decompressed, tar's own headers and padding included.
	Bytes int64
}

// Read reads a whole tar.gz. It takes files, folders and symbolic links that stay inside the
// archive's own folder, under names every system can keep, each name once whatever its case. All
// else is refused with ErrRefused, and nothing of the archive is returned then.
func Read(r io.Reader, limits Limits) ([]Entry, error) {
	if limits.Entries <= 0 || limits.Bytes <= 0 {
		return nil, errors.New("archive: both limits must be more than zero")
	}
	unzipped, err := gzip.NewReader(r)
	if err != nil {
		return nil, refused("it is no gzip file: %v", err)
	}
	capped := &cappedReader{r: unzipped, left: limits.Bytes}
	entries, err := readAll(tar.NewReader(capped), limits.Entries)
	if err != nil {
		return nil, err
	}
	if err := onlyZeros(capped); err != nil {
		return nil, err
	}
	return entries, nil
}

func readAll(from *tar.Reader, most int) ([]Entry, error) {
	var entries []Entry
	seen := newTree()
	for {
		header, err := from.Next()
		if errors.Is(err, io.EOF) {
			return entries, nil
		}
		if err != nil {
			return nil, broken(err)
		}
		if isRoot(header) {
			continue
		}
		if len(entries) == most {
			return nil, refused("it has more than %d entries", most)
		}
		entry, err := entryOf(header)
		if err != nil {
			return nil, err
		}
		if err := seen.add(entry); err != nil {
			return nil, err
		}
		if entry.Kind == File {
			if entry.Body, err = io.ReadAll(from); err != nil {
				return nil, broken(err)
			}
		}
		entries = append(entries, entry)
	}
}

// isRoot says whether the header is the archive's own folder, which some tools write as "./".
func isRoot(header *tar.Header) bool {
	return header.Typeflag == tar.TypeDir && (header.Name == "./" || header.Name == ".")
}

func entryOf(header *tar.Header) (Entry, error) {
	// First, so that no other refusal repeats a name of any length.
	if err := checkLength(header.Name); err != nil {
		return Entry{}, err
	}
	if header.Mode&^0o777 != 0 {
		return Entry{}, refused("%q has more than permission bits in its mode, %o", header.Name, header.Mode)
	}
	for key := range header.PAXRecords {
		if !plainRecord(key) {
			return Entry{}, refused("%q carries the record %q, which would be lost", header.Name, key)
		}
	}
	entry := Entry{
		Name:  strings.TrimPrefix(header.Name, "./"),
		Mode:  header.FileInfo().Mode().Perm(),
		Time:  header.ModTime,
		Owner: Owner{UID: header.Uid, GID: header.Gid, User: header.Uname, Group: header.Gname},
	}
	switch header.Typeflag {
	case tar.TypeReg:
		entry.Kind = File
	case tar.TypeDir:
		entry.Kind, entry.Name = Folder, strings.TrimSuffix(entry.Name, "/")
	case tar.TypeSymlink:
		entry.Kind, entry.Target = Link, header.Linkname
	default:
		return Entry{}, refused("%q is no file, folder or symbolic link, but of tar's type %q", header.Name, header.Typeflag)
	}
	if err := checkName(entry.Name); err != nil {
		return Entry{}, err
	}
	if entry.Kind == Link {
		if err := checkTarget(entry.Name, entry.Target); err != nil {
			return Entry{}, err
		}
	}
	return entry, nil
}

// plainRecord says whether a PAX record is one that a field of Entry keeps, or a time nobody reads.
func plainRecord(key string) bool {
	switch key {
	case "path", "linkpath", "size", "uid", "gid", "uname", "gname", "mtime", "atime", "ctime":
		return true
	default:
		return false
	}
}

// CheckNames holds the names of an archive that Read did not take, such as a zip, to Read's rules for
// names. It looks at Name and Kind alone, and what it refuses is ErrRefused.
func CheckNames(entries []Entry) error {
	seen := newTree()
	for _, entry := range entries {
		// First, as in Read.
		if err := checkLength(entry.Name); err != nil {
			return err
		}
		if err := checkName(entry.Name); err != nil {
			return err
		}
		if err := seen.add(entry); err != nil {
			return err
		}
	}
	return nil
}

func checkLength(name string) error {
	if size := len(name); size > mostNameBytes {
		return refused("a name in it is %d bytes long, and the most is %d", size, mostNameBytes)
	}
	return nil
}

func checkName(name string) error {
	if !fs.ValidPath(name) || name == "." {
		return refused("the name %q is no clean path inside the archive", name)
	}
	if parts := strings.Count(name, "/") + 1; parts > mostNameParts {
		return refused("the name %q has %d parts, and the most is %d", name, parts, mostNameParts)
	}
	return nil
}

// checkTarget holds a link's target to a path that stays inside the archive's folder. A ".." may
// stand only at the target's start: after a name, which can be a link itself, the system would go up
// from where that link leads, and the text alone doesn't say where that is.
func checkTarget(name, target string) error {
	rest := target
	for strings.HasPrefix(rest, "../") {
		rest = strings.TrimPrefix(rest, "../")
	}
	if !fs.ValidPath(rest) || strings.ContainsAny(target, "\\\x00") {
		return refused("the link %q has a target of another form than ../name/name: %q", name, target)
	}
	if !fs.ValidPath(path.Join(path.Dir(name), target)) {
		return refused("the link %q leads out of the archive: %q", name, target)
	}
	return nil
}

// tree holds what stands at each name so far, by the key two names share when some system takes them
// for one.
type tree struct {
	kinds map[string]Kind   // what an entry said stands there
	spelt map[string]string // how the name was written
	above map[string]string // for a folder some entry lies in, that entry's name
}

func newTree() *tree {
	return &tree{kinds: map[string]Kind{}, spelt: map[string]string{}, above: map[string]string{}}
}

// add takes an entry whose name is clean, or refuses it: a name some system can't keep or takes for
// another one, a name that stands already, or one below a file or a link.
func (t *tree) add(entry Entry) error {
	key, whole := "", ""
	for part := range strings.SplitSeq(entry.Name, "/") {
		if whole != "" {
			if kind, ok := t.kinds[key]; ok && kind != Folder {
				return refused("%q lies below %q, which is no folder", entry.Name, whole)
			}
			t.above[key] = entry.Name
		}
		folded, err := portable.Name(part)
		if err != nil {
			return refused("the name %q cannot be kept on every system: %v", entry.Name, err)
		}
		key, whole = path.Join(key, folded), path.Join(whole, part)
		if was, ok := t.spelt[key]; ok && was != whole {
			return refused("%q and %q are one name on some systems", was, whole)
		}
		t.spelt[key] = whole
	}
	if _, ok := t.kinds[key]; ok {
		return refused("%q is in it twice", entry.Name)
	}
	if below, ok := t.above[key]; ok && entry.Kind != Folder {
		return refused("%q lies below %q, which is no folder", below, entry.Name)
	}
	t.kinds[key] = entry.Kind
	return nil
}

// Write writes the entries, in their order, as a tar.gz. The bytes follow from the entries alone: the
// gzip header has no name and no time.
func Write(w io.Writer, entries []Entry) error {
	zipped, err := gzip.NewWriterLevel(w, gzip.BestCompression)
	if err != nil {
		return fmt.Errorf("archive: %w", err)
	}
	to := tar.NewWriter(zipped)
	for _, entry := range entries {
		header, err := headerOf(entry)
		if err != nil {
			return err
		}
		if err := to.WriteHeader(header); err != nil {
			return fmt.Errorf("archive: %s: %w", entry.Name, err)
		}
		if _, err := to.Write(entry.Body); err != nil {
			return fmt.Errorf("archive: %s: %w", entry.Name, err)
		}
	}
	if err := to.Close(); err != nil {
		return fmt.Errorf("archive: %w", err)
	}
	if err := zipped.Close(); err != nil {
		return fmt.Errorf("archive: %w", err)
	}
	return nil
}

func headerOf(entry Entry) (*tar.Header, error) {
	header := &tar.Header{
		Name:    entry.Name,
		Mode:    int64(entry.Mode.Perm()),
		ModTime: entry.Time,
		Uid:     entry.Owner.UID,
		Gid:     entry.Owner.GID,
		Uname:   entry.Owner.User,
		Gname:   entry.Owner.Group,
	}
	switch entry.Kind {
	case File:
		header.Typeflag, header.Size = tar.TypeReg, int64(len(entry.Body))
	case Folder:
		header.Typeflag, header.Name = tar.TypeDir, entry.Name+"/"
	case Link:
		header.Typeflag, header.Linkname = tar.TypeSymlink, entry.Target
	default:
		return nil, fmt.Errorf("archive: %s: no kind is given", entry.Name)
	}
	return header, nil
}

// errTooLarge is what a cappedReader answers past its cap.
var errTooLarge = errors.New("it is larger than the limit once decompressed")

// cappedReader reads up to left bytes, and past them fails, where io.LimitReader would end quietly.
type cappedReader struct {
	r    io.Reader
	left int64
}

func (c *cappedReader) Read(p []byte) (int, error) {
	if c.left <= 0 {
		// One byte more tells an archive of just the limit from a larger one.
		n, err := io.ReadFull(c.r, make([]byte, 1))
		if n > 0 {
			return 0, errTooLarge
		}
		return 0, err //nolint:wrapcheck // io.EOF must reach the caller as it is.
	}
	if int64(len(p)) > c.left {
		p = p[:c.left]
	}
	n, err := c.r.Read(p)
	c.left -= int64(n)
	return n, err //nolint:wrapcheck // io.EOF must reach the caller as it is.
}

// onlyZeros reads what follows the archive's end. Tar pads with zeros there; anything else is
// content that some tools would unpack and this package did not see.
func onlyZeros(r io.Reader) error {
	block := make([]byte, 32<<10)
	for {
		n, err := r.Read(block)
		for _, b := range block[:n] {
			if b != 0 {
				return refused("something follows the archive's end")
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return broken(err)
		}
	}
}

func broken(err error) error { return refused("it cannot be read: %v", err) }

func refused(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrRefused, fmt.Sprintf(format, args...))
}

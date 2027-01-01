package winexe

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/tc-hib/winres"

	"github.com/birdtable/go-nameplate"
	"github.com/birdtable/go-nameplate/internal/archive"
)

// The bounds on an archive: it is read as something hostile.
const (
	maxEntries = 10000
	maxProgram = 512 << 20
)

// Release is what PackZip writes into the programs of an archive, and what CheckZip holds them to.
type Release struct {
	// Plate is the project's data file, read by nameplate.Parse.
	Plate nameplate.Nameplate
	// Version is the release's version, such as 1.2.3 or v1.2.3-rc.1.
	Version string
	// Pictures gives the drawing.
	Pictures Pictures
}

// PackZip writes the archive read from src, of size bytes, to dst, with every part's program given its
// shown name, version details and icon, and its picture beside it when the data file asks for that. Every
// other file is as it was, and the same input gives the same bytes. It refuses an archive that lacks a part
// or holds one twice, one that has a picture's name already, and a program that is signed. On an error what
// dst holds is no archive to keep.
func PackZip(dst io.Writer, src io.ReaderAt, size int64, release Release) error {
	archive, parts, err := open(src, size, release.Plate)
	if err != nil {
		return err
	}
	if release.Plate.Windows.Picture {
		if err := picturesFit(archive.File, parts); err != nil {
			return err
		}
	}
	icon, err := drawIcon(release.Pictures)
	if err != nil {
		return err
	}
	out := zip.NewWriter(dst)
	for _, file := range archive.File {
		if part, ok := parts[file]; ok {
			err = packProgram(out, file, part, release, icon)
		} else if err = out.Copy(file); err != nil { // the entry's compressed bytes, as they are
			err = fmt.Errorf("%s: %w", file.Name, err)
		}
		if err != nil {
			return err
		}
	}
	if err := out.SetComment(archive.Comment); err != nil {
		return fmt.Errorf("the archive's comment: %w", err)
	}
	if err := out.Close(); err != nil {
		return fmt.Errorf("the archive: %w", err)
	}
	return nil
}

// packProgram writes part's program, read from file, and its picture when the data file asks for one.
func packProgram(out *zip.Writer, file *zip.File, part nameplate.Part, release Release, icon *winres.Icon) error {
	own, err := detailsOf(release.Plate, part, release.Version)
	if err != nil {
		return err
	}
	exe, err := read(file, maxProgram)
	if err != nil {
		return fmt.Errorf("%s: %w", file.Name, err)
	}
	stamped, err := stamp(exe, own, icon)
	if err != nil {
		return fmt.Errorf("%s: %w", file.Name, err)
	}
	if err := add(out, headerOf(file), stamped); err != nil || !release.Plate.Windows.Picture {
		return err
	}
	picture, err := icoOf(icon)
	if err != nil {
		return err
	}
	return add(out, pictureHeader(file, part), picture)
}

// headerOf is the header of a program that takes the place of file.
func headerOf(file *zip.File) *zip.FileHeader {
	// The legacy time fields alone: setting Modified would add a second timestamp field.
	return &zip.FileHeader{
		Name: file.Name, Comment: file.Comment, Method: file.Method, NonUTF8: file.NonUTF8,
		CreatorVersion: file.CreatorVersion, ExternalAttrs: file.ExternalAttrs,
		ModifiedDate: file.ModifiedDate, ModifiedTime: file.ModifiedTime, //nolint:staticcheck // see above
	}
}

// pictureHeader is the header of a part's picture: <name>.ico beside its program, with the program's time.
// The package notify looks for that name.
func pictureHeader(program *zip.File, part nameplate.Part) *zip.FileHeader {
	header := headerOf(program)
	header.Name = path.Join(path.Dir(program.Name), part.Name+".ico")
	header.Comment, header.Method = "", zip.Deflate
	header.SetMode(0o644)
	return header
}

// picturesFit refuses an archive in which a picture would take the place of a file, or lie where a system
// takes the two for one.
func picturesFit(files []*zip.File, parts map[*zip.File]nameplate.Part) error {
	all := slices.Clone(files)
	for file, part := range parts {
		all = append(all, &zip.File{FileHeader: *pictureHeader(file, part)})
	}
	if err := entriesStayInside(all); err != nil {
		return fmt.Errorf("with a picture beside each program: %w", err)
	}
	return nil
}

func add(out *zip.Writer, header *zip.FileHeader, data []byte) error {
	w, err := out.CreateHeader(header)
	if err == nil {
		_, err = w.Write(data)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", header.Name, err)
	}
	return nil
}

// CheckZip reads every part's program back from the archive and holds its name, version details and
// icon to the release, and its picture when the data file asks for one.
func CheckZip(src io.ReaderAt, size int64, release Release) error {
	archive, parts, err := open(src, size, release.Plate)
	if err != nil {
		return err
	}
	icon, err := drawIcon(release.Pictures)
	if err != nil {
		return err
	}
	var failed []error
	for _, file := range archive.File {
		part, ok := parts[file]
		if !ok {
			continue
		}
		own, err := detailsOf(release.Plate, part, release.Version)
		if err != nil {
			return err
		}
		exe, err := read(file, maxProgram)
		if err == nil {
			err = verify(exe, own, icon)
		}
		if err == nil && release.Plate.Windows.Picture {
			err = verifyPicture(archive.File, pictureHeader(file, part).Name, icon)
		}
		if err != nil {
			failed = append(failed, fmt.Errorf("%s: %w", file.Name, err))
		}
	}
	return errors.Join(failed...)
}

// verifyPicture holds the picture of that name to the icon, byte for byte.
func verifyPicture(files []*zip.File, name string, icon *winres.Icon) error {
	at := slices.IndexFunc(files, func(file *zip.File) bool { return file.Name == name })
	if at < 0 {
		return fmt.Errorf("the archive has no %s, its picture", name)
	}
	want, err := icoOf(icon)
	if err != nil {
		return err
	}
	got, err := read(files[at], int64(len(want)))
	if err != nil {
		return fmt.Errorf("its picture %s: %w", name, err)
	}
	if !bytes.Equal(got, want) {
		return fmt.Errorf("its picture %s is not the drawing", name)
	}
	return nil
}

// open reads the archive's list and finds each part's program, <name>.exe in any folder.
func open(src io.ReaderAt, size int64, plate nameplate.Nameplate) (*zip.Reader, map[*zip.File]nameplate.Part, error) {
	archive, err := zip.NewReader(src, size)
	if err != nil {
		return nil, nil, fmt.Errorf("the archive: %w", err)
	}
	if len(archive.File) > maxEntries {
		return nil, nil, fmt.Errorf("the archive has more than %d entries", maxEntries)
	}
	if err := entriesFit(archive.File, size); err != nil {
		return nil, nil, err
	}
	if err := entriesStayInside(archive.File); err != nil {
		return nil, nil, err
	}
	parts := map[*zip.File]nameplate.Part{}
	found := map[string]string{}
	for _, file := range archive.File {
		for _, part := range plate.Parts {
			if !strings.EqualFold(path.Base(file.Name), part.Name+".exe") {
				continue
			}
			if !file.Mode().IsRegular() {
				return nil, nil, fmt.Errorf("the archive's %q is not a regular file", file.Name)
			}
			if other, twice := found[part.Name]; twice {
				return nil, nil, fmt.Errorf("the archive has %s.exe twice: %q and %q", part.Name, other, file.Name)
			}
			found[part.Name] = file.Name
			parts[file] = part
		}
	}
	for _, part := range plate.Parts {
		if _, ok := found[part.Name]; !ok {
			return nil, nil, fmt.Errorf("the archive has no %s.exe", part.Name)
		}
	}
	return archive, parts, nil
}

// entriesFit refuses entries that take more bytes than the archive has: they may point at the same ones,
// and each would be copied out in full.
func entriesFit(files []*zip.File, left int64) error {
	for _, file := range files {
		n := file.CompressedSize64
		if n > uint64(left) { //nolint:gosec // left is never negative
			return errors.New("the archive's entries take more bytes than the archive has")
		}
		left -= int64(n) //nolint:gosec // no more than left
	}
	return nil
}

// entriesStayInside refuses an entry that would not land, as it is named, in the folder it is unpacked
// into.
func entriesStayInside(files []*zip.File) error {
	names := make([]archive.Entry, len(files))
	for i, file := range files {
		// Windows takes a backslash as a separator.
		name := strings.TrimSuffix(file.Name, "/")
		if !fs.ValidPath(name) || strings.ContainsAny(name, `\:`) {
			return fmt.Errorf("the archive's entry %q would leave its folder", file.Name)
		}
		// A later entry can be written through a link.
		mode := file.Mode()
		if !mode.IsRegular() && !mode.IsDir() {
			return fmt.Errorf("the archive's %q is not a regular file or a folder", file.Name)
		}
		names[i] = archive.Entry{Name: name, Kind: archive.File}
		if mode.IsDir() {
			names[i].Kind = archive.Folder
		}
	}
	// The names Windows can't keep are refused as in every other archive.
	if err := archive.CheckNames(names); err != nil {
		return fmt.Errorf("the zip's names: %w", err)
	}
	return nil
}

func read(file *zip.File, limit int64) ([]byte, error) {
	r, err := file.Open()
	if err != nil {
		return nil, fmt.Errorf("opening it: %w", err)
	}
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err := errors.Join(err, r.Close()); err != nil {
		return nil, fmt.Errorf("reading it: %w", err)
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("it is larger than %d bytes", limit)
	}
	return data, nil
}

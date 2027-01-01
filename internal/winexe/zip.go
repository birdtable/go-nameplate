package winexe

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"

	"github.com/birdtable/go-nameplate"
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
// shown name, version details and icon. Every other file is as it was, and the same input gives the same
// bytes. It refuses an archive that lacks a part or holds one twice, and a program that is signed. On an
// error what dst holds is no archive to keep.
func PackZip(dst io.Writer, src io.ReaderAt, size int64, release Release) error {
	archive, parts, err := open(src, size, release.Plate)
	if err != nil {
		return err
	}
	icon, err := drawIcon(release.Pictures)
	if err != nil {
		return err
	}
	out := zip.NewWriter(dst)
	for _, file := range archive.File {
		part, ok := parts[file]
		if !ok {
			// Copy takes the entry's compressed bytes over as they are.
			if err := out.Copy(file); err != nil {
				return fmt.Errorf("%s: %w", file.Name, err)
			}
			continue
		}
		own, err := detailsOf(release.Plate, part, release.Version)
		if err != nil {
			return err
		}
		exe, err := read(file)
		if err != nil {
			return fmt.Errorf("%s: %w", file.Name, err)
		}
		stamped, err := stamp(exe, own, icon)
		if err != nil {
			return fmt.Errorf("%s: %w", file.Name, err)
		}
		// The legacy time fields alone: setting Modified would add a second timestamp field.
		header := &zip.FileHeader{
			Name: file.Name, Comment: file.Comment, Method: file.Method, NonUTF8: file.NonUTF8,
			CreatorVersion: file.CreatorVersion, ExternalAttrs: file.ExternalAttrs,
			ModifiedDate: file.ModifiedDate, ModifiedTime: file.ModifiedTime, //nolint:staticcheck // see above
		}
		w, err := out.CreateHeader(header)
		if err != nil {
			return fmt.Errorf("%s: %w", file.Name, err)
		}
		if _, err := w.Write(stamped); err != nil {
			return fmt.Errorf("%s: %w", file.Name, err)
		}
	}
	if err := out.SetComment(archive.Comment); err != nil {
		return err
	}
	return out.Close()
}

// CheckZip reads every part's program back from the archive and holds its name, version details and
// icon to the release.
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
		exe, err := read(file)
		if err == nil {
			err = verify(exe, own, icon)
		}
		if err != nil {
			failed = append(failed, fmt.Errorf("%s: %w", file.Name, err))
		}
	}
	return errors.Join(failed...)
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
	parts := map[*zip.File]nameplate.Part{}
	found := map[string]string{}
	seen := map[string]bool{}
	for _, file := range archive.File {
		// Windows compares names without case, and takes a backslash as a separator.
		name := strings.TrimSuffix(file.Name, "/")
		if !fs.ValidPath(name) || strings.ContainsAny(name, `\:`) {
			return nil, nil, fmt.Errorf("the archive's entry %q would leave its folder", file.Name)
		}
		if seen[strings.ToLower(name)] {
			return nil, nil, fmt.Errorf("the archive has %q twice", file.Name)
		}
		seen[strings.ToLower(name)] = true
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

func read(file *zip.File) ([]byte, error) {
	r, err := file.Open()
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(r, maxProgram+1))
	if err := errors.Join(err, r.Close()); err != nil {
		return nil, err
	}
	if len(data) > maxProgram {
		return nil, fmt.Errorf("it is larger than %d bytes", maxProgram)
	}
	return data, nil
}

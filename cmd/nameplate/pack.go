package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"

	"github.com/birdtable/go-files/confine"
	"github.com/birdtable/go-files/write"
	"github.com/birdtable/go-nameplate/internal/archive"
	"github.com/birdtable/go-nameplate/internal/icon"
	"github.com/birdtable/go-nameplate/internal/macapp"
	"github.com/birdtable/go-nameplate/internal/sign"
	"github.com/birdtable/go-nameplate/internal/sums"
)

const (
	mostSums = 1 << 20
	// mostArchive and mostUnpacked are far above any release, and keep a hostile archive from filling
	// the memory.
	mostArchive  = 512 << 20
	mostUnpacked = 2 << 30
	mostEntries  = 10_000
)

// packing is what one call of pack works on.
type packing struct {
	project      project
	app          macapp.App
	version      string
	archive      string
	sums         string
	resvg, signs string
}

// pack puts the names and the icon into one finished archive, a macOS tar.gz, which it also signs, or a
// Windows zip, and writes the
// archive's new line into the checksum file. It installs nothing and registers nothing.
func pack(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("nameplate pack", flag.ContinueOnError)
	data := flags.String("data", dataName, "the project's data file")
	version := flags.String("version", "", "the release's version, such as v1.2.3")
	checksums := flags.String("checksums", "", "the release's checksum file, which has a line for the archive")
	resvg := flags.String("resvg", "", "the resvg program")
	rcodesign := flags.String("rcodesign", "", "the rcodesign program, for a tar.gz")
	if err := parse(flags, args); err != nil {
		return err
	}
	if flags.NArg() != 1 || *version == "" || *checksums == "" || *resvg == "" {
		return usageError{err: errors.New("it takes one tar.gz or zip, and needs --version, --checksums and --resvg")}
	}
	if !isZip(flags.Arg(0)) && *rcodesign == "" {
		return usageError{err: errors.New("a tar.gz needs --rcodesign too")}
	}
	read, err := readProject(*data)
	if err != nil {
		return err
	}
	app, err := appOf(read, *version)
	if err != nil {
		return err
	}
	job := packing{project: read, app: app, version: *version, archive: flags.Arg(0), sums: *checksums}
	if job.resvg, err = filepath.Abs(*resvg); err != nil {
		return fmt.Errorf("the path of resvg: %w", err)
	}
	if job.signs, err = filepath.Abs(*rcodesign); err != nil {
		return fmt.Errorf("the path of rcodesign: %w", err)
	}
	if err := job.run(ctx); err != nil {
		return fmt.Errorf("%s: %w", job.archive, err)
	}
	if _, err := fmt.Fprintf(out, "packed: %s\n", job.archive); err != nil {
		return fmt.Errorf("write the answer: %w", err)
	}
	return nil
}

// run holds the archive to its checksum, packs it in memory, checks what came out, and only then
// replaces the archive and after it the checksum file, each whole. A run that is cut between the two
// leaves an archive that its checksum does not fit, which check and the next pack both refuse.
func (p packing) run(ctx context.Context) error {
	list, err := readFile(p.sums, mostSums)
	if err != nil {
		return err
	}
	old, err := readFile(p.archive, mostArchive)
	if err != nil {
		return err
	}
	name := filepath.Base(p.archive)
	oldSum, err := holdToSum(list, name, old)
	if err != nil {
		return fmt.Errorf("%w: build the release again", err)
	}
	var packed []byte
	if isZip(p.archive) {
		packed, err = packZip(old, windowsRelease(ctx, p.project, p.version, p.resvg))
	} else {
		packed, err = p.packedApp(ctx, old)
	}
	if err != nil {
		return err
	}
	newList, err := sums.With(list, name, sha256.Sum256(packed))
	if err != nil {
		return fmt.Errorf("%s: %w", p.sums, err)
	}
	if err := write.File(p.archive, packed, write.IfHolds(oldSum), write.Shared()); err != nil {
		return fmt.Errorf("replace the archive: %w", err)
	}
	if err := write.File(p.sums, newList, write.IfHolds(sha256.Sum256(list)), write.Shared()); err != nil {
		return fmt.Errorf("the archive is packed, but its line in %s is not written: build the release again: %w", p.sums, err)
	}
	return nil
}

// packedApp returns the packed tar.gz's bytes, read back and checked.
func (p packing) packedApp(ctx context.Context, old []byte) ([]byte, error) {
	entries, err := readArchive(old)
	if err != nil {
		return nil, err
	}
	picture, err := icon.Of(func(size int) ([]byte, error) { return p.project.drawing.PNG(ctx, p.resvg, size) })
	if err != nil {
		return nil, fmt.Errorf("%s: %w", p.project.nameplate.Drawing, err)
	}
	changed, err := macapp.Pack(entries, p.app, picture, func(app string, files []macapp.File) ([]macapp.File, error) {
		return p.signed(ctx, app, files)
	})
	if err != nil {
		return nil, fmt.Errorf("pack: %w", err)
	}
	var packed bytes.Buffer
	if err := archive.Write(&packed, changed); err != nil {
		return nil, fmt.Errorf("pack: %w", err)
	}
	if err := checkArchive(packed.Bytes(), p.app); err != nil {
		return nil, fmt.Errorf("what was packed is not good, and nothing is replaced: %w", err)
	}
	return packed.Bytes(), nil
}

func (p packing) signed(ctx context.Context, app string, files []macapp.File) ([]macapp.File, error) {
	given := make([]sign.File, 0, len(files))
	for _, file := range files {
		given = append(given, sign.File(file))
	}
	back, err := sign.App(ctx, p.signs, filepath.Dir(p.archive), app, given)
	if err != nil {
		return nil, fmt.Errorf("pack: %w", err)
	}
	signed := make([]macapp.File, 0, len(back))
	for _, file := range back {
		signed = append(signed, macapp.File(file))
	}
	return signed, nil
}

var errVersion = errors.New("a version looks like v1.2.3 or v1.2.3-rc.1")

// versionNumbers returns the three numbers of a release's tag. macOS takes those alone.
func versionNumbers(tag string) (string, error) {
	form := regexp.MustCompile(`^v?((?:0|[1-9][0-9]{0,5})(?:\.(?:0|[1-9][0-9]{0,5})){2})(?:-[0-9A-Za-z.-]+)?$`)
	found := form.FindStringSubmatch(tag)
	if found == nil {
		return "", fmt.Errorf("%q: %w", tag, errVersion)
	}
	return found[1], nil
}

func appOf(read project, version string) (macapp.App, error) {
	numbers, err := versionNumbers(version)
	if err != nil {
		return macapp.App{}, usageError{err: err}
	}
	app := macapp.App{Version: numbers}
	for _, part := range read.nameplate.Parts {
		app.Parts = append(app.Parts, macapp.Part{Name: part.Name, Title: part.Title, Identifier: part.Identifier})
	}
	return app, nil
}

// readFile reads a release's file. A link at its name is refused, since pack would replace the link.
func readFile(path string, most int64) (_ []byte, err error) {
	folder, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, fmt.Errorf("open the folder of %s: %w", path, err)
	}
	defer func() { err = errors.Join(err, folder.Close()) }()
	content, err := confine.ReadCapped(folder, filepath.Base(path), most)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return content, nil
}

func holdToSum(list []byte, name string, content []byte) ([sha256.Size]byte, error) {
	want, err := sums.Of(list, name)
	if err != nil {
		return want, fmt.Errorf("the checksum file: %w", err)
	}
	if sha256.Sum256(content) != want {
		return want, errors.New("it is not the file that its checksum is for")
	}
	return want, nil
}

func readArchive(content []byte) ([]archive.Entry, error) {
	entries, err := archive.Read(bytes.NewReader(content), archive.Limits{Entries: mostEntries, Bytes: mostUnpacked})
	if err != nil {
		return nil, fmt.Errorf("read the archive: %w", err)
	}
	return entries, nil
}

func checkArchive(content []byte, app macapp.App) error {
	entries, err := readArchive(content)
	if err != nil {
		return err
	}
	if err := macapp.Check(entries, app); err != nil {
		return fmt.Errorf("check: %w", err)
	}
	return nil
}

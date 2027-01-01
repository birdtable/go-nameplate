package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"

	"github.com/birdtable/go-nameplate/internal/macapp"
)

// check holds the data file and its drawing to what a release needs. With --resvg it draws the drawing
// too, so that a drawing resvg can't read is found in a pull request, and not at a release. Each packed
// archive that it is given is held to the data file, and to its checksum when there is a checksum file.
func check(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("nameplate check", flag.ContinueOnError)
	data := flags.String("data", dataName, "the project's data file")
	resvg := flags.String("resvg", "", "the resvg program: draw the drawing with it, at its least and its largest size")
	version := flags.String("version", "", "the release's version, such as v1.2.3: needed to check an archive")
	checksums := flags.String("checksums", "", "the release's checksum file: hold each archive to its line")
	if err := parse(flags, args); err != nil {
		return err
	}
	if (flags.NArg() > 0) != (*version != "") || (flags.NArg() == 0 && *checksums != "") {
		return usageError{err: errors.New("packed archives and --version go together, and --checksums is for archives")}
	}
	read, err := readProject(*data)
	if err != nil {
		return err
	}
	if *resvg != "" {
		if err := draws(ctx, read, *resvg); err != nil {
			return err
		}
	}
	if err := checkPacked(read, *version, *checksums, flags.Args()); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(out, "good: %s, %s and %d archives\n", *data, read.nameplate.Drawing, flags.NArg()); err != nil {
		return fmt.Errorf("write the answer: %w", err)
	}
	return nil
}

func draws(ctx context.Context, read project, resvg string) error {
	path, err := filepath.Abs(resvg)
	if err != nil {
		return fmt.Errorf("the path of resvg: %w", err)
	}
	for _, size := range []int{16, 1024} {
		if _, err := read.drawing.PNG(ctx, path, size); err != nil {
			return fmt.Errorf("%s: %w", read.nameplate.Drawing, err)
		}
	}
	return nil
}

// checkPacked looks at every archive, and says what is wrong with each.
func checkPacked(read project, version, checksums string, archives []string) error {
	if len(archives) == 0 {
		return nil
	}
	app, err := appOf(read, version)
	if err != nil {
		return err
	}
	var list []byte
	if checksums != "" {
		if list, err = readFile(checksums, mostSums); err != nil {
			return err
		}
		if len(list) == 0 {
			return fmt.Errorf("%s: the checksum file is empty", checksums)
		}
	}
	var wrong []error
	for _, path := range archives {
		if err := checkOne(path, list, app); err != nil {
			wrong = append(wrong, fmt.Errorf("%s: %w", path, err))
		}
	}
	return errors.Join(wrong...)
}

// checkOne holds one archive to its line in list, when there is a list, and to app.
func checkOne(path string, list []byte, app macapp.App) error {
	content, err := readFile(path, mostArchive)
	if err != nil {
		return err
	}
	if len(list) > 0 {
		if _, err := holdToSum(list, filepath.Base(path), content); err != nil {
			return err
		}
	}
	return checkArchive(content, app)
}

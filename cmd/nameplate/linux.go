package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/birdtable/go-nameplate/internal/linux"
)

// linuxPackage writes the tree that a deb or an rpm takes, with --out, or holds an unpacked package to
// the project, with --unpacked.
func linuxPackage(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("nameplate linux", flag.ContinueOnError)
	data := flags.String("data", dataName, "the project's data file")
	resvg := flags.String("resvg", "", "the resvg program, which draws the icon")
	tree := flags.String("out", "", "the folder to write usr/share/applications and usr/share/icons into")
	unpacked := flags.String("unpacked", "", "the folder of an unpacked deb or rpm to check, which holds usr")
	if err := parse(flags, args); err != nil {
		return err
	}
	switch {
	case flags.NArg() > 0:
		return usageError{err: errors.New("it takes no files, only flags")}
	case (*tree == "") == (*unpacked == ""):
		return usageError{err: errors.New("it takes one of --out and --unpacked")}
	case *resvg == "":
		return usageError{err: errors.New("it needs --resvg, the program that draws the icon")}
	}
	read, err := readProject(*data)
	if err != nil {
		return err
	}
	path, err := filepath.Abs(*resvg)
	if err != nil {
		return fmt.Errorf("the path of resvg: %w", err)
	}
	pictures := func(size int) ([]byte, error) { return read.drawing.PNG(ctx, path, size) }
	answer := "good: " + *unpacked + " holds the names and the icon of " + *data
	if *tree != "" {
		answer = "written: " + *tree
		err = linux.Write(read.nameplate, read.drawing.SVG(), pictures, *tree)
	} else {
		err = checkUnpacked(read, pictures, *unpacked)
	}
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintln(out, answer); err != nil {
		return fmt.Errorf("write the answer: %w", err)
	}
	return nil
}

func checkUnpacked(read project, pictures linux.Pictures, folder string) (err error) {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return fmt.Errorf("open the unpacked package: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	if err := linux.Check(read.nameplate, read.drawing.SVG(), pictures, root.FS()); err != nil {
		return err //nolint:wrapcheck // package linux says "linux: " itself
	}
	return nil
}

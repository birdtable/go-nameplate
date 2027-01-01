package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
)

// check holds the data file and its drawing to what a release needs. With --resvg it draws the drawing
// too, so that a drawing resvg can't read is found in a pull request, and not at a release.
func check(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("nameplate check", flag.ContinueOnError)
	data := flags.String("data", dataName, "the project's data file")
	resvg := flags.String("resvg", "", "the resvg program: draw the drawing with it, at its least and its largest size")
	if err := parse(flags, args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return usageError{err: errors.New("it takes no files yet, only flags")}
	}
	read, err := readProject(*data)
	if err != nil {
		return err
	}
	if *resvg != "" {
		path, err := filepath.Abs(*resvg)
		if err != nil {
			return fmt.Errorf("the path of resvg: %w", err)
		}
		for _, size := range []int{16, 1024} {
			if _, err := read.drawing.PNG(ctx, path, size); err != nil {
				return fmt.Errorf("%s: %w", read.nameplate.Drawing, err)
			}
		}
	}
	if _, err := fmt.Fprintf(out, "good: %s and %s\n", *data, read.nameplate.Drawing); err != nil {
		return fmt.Errorf("write the answer: %w", err)
	}
	return nil
}

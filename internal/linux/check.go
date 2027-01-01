package linux

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/birdtable/go-nameplate"
)

// Check reads an unpacked package, whose root holds usr, against plate and its
// drawing: each part's entry and icon files, which have to be as Write makes them
// with the same pictures. It returns every fault it finds. It does not stand in for
// desktop-file-validate.
func Check(plate nameplate.Nameplate, drawing []byte, pictures Pictures, unpacked fs.FS) error {
	plate, err := parsed(plate)
	if err != nil {
		return fmt.Errorf("linux: %w", err)
	}
	drawn, err := drawAll(pictures)
	if err != nil {
		return fmt.Errorf("linux: %w", err)
	}
	var faults []error
	for _, part := range plate.Parts {
		faults = append(faults, checkEntry(unpacked, plate.Linux, part)...)
		faults = append(faults, checkIcons(unpacked, drawing, drawn, part)...)
	}
	if err := errors.Join(faults...); err != nil {
		return fmt.Errorf("linux: %w", err)
	}
	return nil
}

// checkEntry holds an entry to the bytes Write gives it: any other key could
// change what is shown or started.
func checkEntry(unpacked fs.FS, all nameplate.Linux, part nameplate.Part) []error {
	name := entryPath(part)
	data, err := fs.ReadFile(unpacked, name)
	if err != nil {
		return []error{fmt.Errorf("the entry of %s: %w", part.Name, err)}
	}
	got, want := strings.Split(string(data), "\n"), strings.Split(string(entry(all, part)), "\n")
	for i := range max(len(got), len(want)) {
		g, w := at(got, i), at(want, i)
		if g != w {
			return []error{fmt.Errorf("%s: line %d is %q, not %q", name, i+1, g, w)}
		}
	}
	return nil
}

func at(lines []string, i int) string {
	if i < len(lines) {
		return lines[i]
	}
	return ""
}

func checkIcons(unpacked fs.FS, drawing []byte, drawn map[int][]byte, part nameplate.Part) []error {
	var faults []error
	name := drawingPath(part)
	if data, err := fs.ReadFile(unpacked, name); err != nil {
		faults = append(faults, fmt.Errorf("the drawing of %s: %w", part.Name, err))
	} else if !bytes.Equal(data, drawing) {
		faults = append(faults, fmt.Errorf("%s is not the drawing", name))
	}
	for _, size := range sizes() {
		name := picturePath(part, size)
		data, err := fs.ReadFile(unpacked, name)
		if err != nil {
			faults = append(faults, fmt.Errorf("a picture of %s: %w", part.Name, err))
			continue
		}
		if err := sized(data, size); err != nil {
			faults = append(faults, fmt.Errorf("%s: %w", name, err))
		} else if !bytes.Equal(data, drawn[size]) {
			faults = append(faults, fmt.Errorf("%s is not the drawing's picture", name))
		}
	}
	return faults
}

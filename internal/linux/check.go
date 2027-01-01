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
// drawing: each part's entry, with its name, what it starts and its icon, and
// the icon's files. It returns every fault it finds. It does not stand in for
// desktop-file-validate.
func Check(plate nameplate.Nameplate, drawing []byte, unpacked fs.FS) error {
	if err := valid(plate); err != nil {
		return fmt.Errorf("linux: %w", err)
	}
	var faults []error
	for _, part := range plate.Parts {
		faults = append(faults, checkEntry(unpacked, plate.Linux, part)...)
		faults = append(faults, checkIcons(unpacked, drawing, part)...)
	}
	if err := errors.Join(faults...); err != nil {
		return fmt.Errorf("linux: %w", err)
	}
	return nil
}

func checkEntry(unpacked fs.FS, all nameplate.Linux, part nameplate.Part) []error {
	name := entryPath(part)
	data, err := fs.ReadFile(unpacked, name)
	if err != nil {
		return []error{fmt.Errorf("the entry of %s: %w", part.Name, err)}
	}
	got, err := values(string(data))
	if err != nil {
		return []error{fmt.Errorf("%s: %w", name, err)}
	}
	categories := ""
	if len(all.Categories) > 0 {
		categories = strings.Join(all.Categories, ";") + ";"
	}
	var faults []error
	for _, want := range []struct{ key, value string }{
		{"Type", "Application"},
		{"Name", escape(part.Title)},
		{"Comment", escape(all.Comment)},
		{"Exec", part.Name},
		{"Icon", part.Identifier},
		{"Categories", categories},
		{"NoDisplay", "true"},
	} {
		if got[want.key] != want.value {
			faults = append(faults, fmt.Errorf("%s: %s is %q, not %q", name, want.key, got[want.key], want.value))
		}
	}
	return faults
}

// values gives the keys of the group [Desktop Entry], as they are written. A
// key in a second place is a fault, since readers differ on which one counts.
func values(data string) (map[string]string, error) {
	got := map[string]string{}
	group := ""
	for line := range strings.Lines(data) {
		line = strings.TrimSuffix(line, "\n")
		switch {
		case line == "" || strings.HasPrefix(line, "#"):
		case strings.HasPrefix(line, "["):
			group = line
		case group == "[Desktop Entry]":
			key, value, found := strings.Cut(line, "=")
			if !found {
				return nil, fmt.Errorf("the line %q has no '='", line)
			}
			key = strings.TrimRight(key, " ")
			if _, twice := got[key]; twice {
				return nil, fmt.Errorf("the key %s is there twice", key)
			}
			got[key] = strings.TrimLeft(value, " ")
		}
	}
	return got, nil
}

func checkIcons(unpacked fs.FS, drawing []byte, part nameplate.Part) []error {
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
		}
	}
	return faults
}

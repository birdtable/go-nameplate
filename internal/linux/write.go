// Package linux writes what a Linux package holds of a nameplate, a desktop
// entry and the icons of each part, and checks what an unpacked package holds.
//
// Built on: the desktop entry and icon theme specifications of freedesktop.org.
// Adds: a hidden entry and an icon for each part, and a check of both. Configured
// by: the caller, through the nameplate and the pictures it gives.
package linux

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"maps"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/go-nameplate"
)

// Pictures gives the drawing as a PNG of size by size pixels.
type Pictures func(size int) ([]byte, error)

const (
	applications = "usr/share/applications"
	icons        = "usr/share/icons/hicolor"
)

func sizes() []int { return []int{16, 24, 32, 48, 64, 128, 256, 512} }

func entryPath(p nameplate.Part) string { return path.Join(applications, p.Identifier+".desktop") }

func drawingPath(p nameplate.Part) string {
	return path.Join(icons, "scalable", "apps", p.Identifier+".svg")
}

func picturePath(p nameplate.Part, size int) string {
	return path.Join(icons, fmt.Sprintf("%dx%d", size, size), "apps", p.Identifier+".png")
}

// Write puts into the folder out the tree that a deb or an rpm takes as it is:
// for each part of plate a desktop entry, the drawing, which is an SVG, and its
// pictures. The files are named by the parts' identifiers. The same input gives
// the same names and bytes. Other files in out are left as they are.
func Write(plate nameplate.Nameplate, drawing []byte, pictures Pictures, out string) error {
	files, err := tree(plate, drawing, pictures)
	if err != nil {
		return fmt.Errorf("linux: %w", err)
	}
	if err := put(out, files); err != nil {
		return fmt.Errorf("linux: %w", err)
	}
	return nil
}

// tree is every file of the package by its path. It is whole before the first
// byte is written, so a refusal leaves nothing behind.
func tree(plate nameplate.Nameplate, drawing []byte, pictures Pictures) (map[string][]byte, error) {
	plate, err := parsed(plate)
	if err != nil {
		return nil, err
	}
	if len(drawing) == 0 {
		return nil, errors.New("the drawing is empty")
	}
	drawn, err := drawAll(pictures)
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{}
	for _, part := range plate.Parts {
		files[entryPath(part)] = entry(plate.Linux, part)
		files[drawingPath(part)] = drawing
		for size, picture := range drawn {
			files[picturePath(part, size)] = picture
		}
	}
	return files, nil
}

// drawAll is the picture of each size, each one a PNG of that size.
func drawAll(pictures Pictures) (map[int][]byte, error) {
	drawn := map[int][]byte{}
	for _, size := range sizes() {
		picture, err := pictures(size)
		if err != nil {
			return nil, fmt.Errorf("the picture of size %d: %w", size, err)
		}
		if err := sized(picture, size); err != nil {
			return nil, fmt.Errorf("the picture of size %d: %w", size, err)
		}
		drawn[size] = picture
	}
	return drawn, nil
}

// parsed holds a nameplate made in code to what Parse holds a file to: no value
// can then break a line of an entry, or lead a path out of its folder. What
// follows uses the nameplate it returns, in which text that is not UTF-8 has
// been replaced.
func parsed(plate nameplate.Nameplate) (nameplate.Nameplate, error) {
	data, err := json.Marshal(plate)
	if err != nil {
		return nameplate.Nameplate{}, fmt.Errorf("the nameplate: %w", err)
	}
	plate, err = nameplate.Parse(data)
	if err != nil {
		return nameplate.Nameplate{}, fmt.Errorf("the nameplate: %w", err)
	}
	return plate, nil
}

func sized(picture []byte, size int) error {
	config, err := png.DecodeConfig(bytes.NewReader(picture))
	if err != nil {
		return fmt.Errorf("it is not a PNG: %w", err)
	}
	if config.Width != size || config.Height != size {
		return fmt.Errorf("it is %d by %d pixels, not %d by %d", config.Width, config.Height, size, size)
	}
	return nil
}

// entry is a part's desktop entry, by the Desktop Entry Specification. A typed
// name holds no character that Exec would need quoted.
func entry(all nameplate.Linux, part nameplate.Part) []byte {
	var b strings.Builder
	line := func(key, value string) { b.WriteString(key + "=" + value + "\n") }
	b.WriteString("[Desktop Entry]\n")
	line("Type", "Application")
	line("Name", escape(part.Title))
	if all.Comment != "" {
		line("Comment", escape(all.Comment))
	}
	line("Exec", part.Name)
	line("Icon", part.Identifier)
	if len(all.Categories) > 0 {
		line("Categories", strings.Join(all.Categories, ";")+";")
	}
	line("NoDisplay", "true")
	return []byte(b.String())
}

// escape writes a value of type string: a backslash is doubled, and a first
// space is written as \s, since spaces after the "=" are not part of a value.
func escape(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	if rest, found := strings.CutPrefix(value, " "); found {
		return `\s` + rest
	}
	return value
}

// put writes files below out, with the same modes under any umask.
func put(out string, files map[string][]byte) (err error) {
	if err := os.MkdirAll(out, 0o750); err != nil {
		return fmt.Errorf("make the folder: %w", err)
	}
	root, err := os.OpenRoot(out)
	if err != nil {
		return fmt.Errorf("open the folder: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if err := putFile(root, name, files[name]); err != nil {
			return fmt.Errorf("write %s: %w", name, err)
		}
	}
	return nil
}

func putFile(root *os.Root, name string, data []byte) error {
	const folder, file = 0o755, 0o644 // a package's files are read by every user
	if err := root.MkdirAll(path.Dir(name), folder); err != nil {
		return fmt.Errorf("make its folder: %w", err)
	}
	for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
		if err := root.Chmod(dir, folder); err != nil {
			return fmt.Errorf("set its folder's mode: %w", err)
		}
	}
	if err := root.WriteFile(name, data, file); err != nil {
		return fmt.Errorf("write it: %w", err)
	}
	if err := root.Chmod(name, file); err != nil {
		return fmt.Errorf("set its mode: %w", err)
	}
	return nil
}

// Package icon puts pictures of one drawing into an .icns file, and looks at such a file.
//
// Built on: jackmordaunt/icns, which writes the file.
// Adds: the sizes an app's icon has here, and a look at a file that may be hostile.
// Configured by: the caller, who gives the pictures.
package icon

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/png"
	"maps"
	"slices"

	"github.com/jackmordaunt/icns/v4"
)

// slots are the places of an app's icon: each size in points, for a plain and for a dense display.
func slots() []icns.Slot {
	var all []icns.Slot
	for _, points := range []uint{16, 32, 128, 256, 512} {
		all = append(all, icns.Slot{Points: points, Scale: 1}, icns.Slot{Points: points, Scale: 2})
	}
	return all
}

// Of returns the .icns file with the picture that draw gives for each size, a PNG of that many pixels
// a side. The same pictures give the same bytes.
func Of(draw func(size int) ([]byte, error)) ([]byte, error) {
	pictures, bySize := map[icns.Slot]image.Image{}, map[uint]image.Image{}
	for _, slot := range slots() {
		side := slot.Pixels()
		if _, ok := bySize[side]; !ok {
			drawn, err := draw(int(side))
			if err != nil {
				return nil, err
			}
			picture, err := png.Decode(bytes.NewReader(drawn))
			if err != nil {
				return nil, fmt.Errorf("the picture of %d pixels: %w", side, err)
			}
			if size := picture.Bounds().Size(); size != image.Pt(int(side), int(side)) {
				return nil, fmt.Errorf("the picture of %d pixels is %d by %d", side, size.X, size.Y)
			}
			bySize[side] = picture
		}
		pictures[slot] = bySize[side]
	}
	var file bytes.Buffer
	if err := icns.NewEncoder(&file).EncodeSlots(pictures); err != nil {
		return nil, fmt.Errorf("write the .icns: %w", err)
	}
	return file.Bytes(), nil
}

// elements are the names of what Of writes into the file, each with the pixels a side of the PNG it
// holds, or with 0 when it holds none: the two smallest pictures, their masks, and the table of contents.
func elements() map[string]int {
	return map[string]int{
		"ic11": 32, "ic12": 64, "ic07": 128, "ic13": 256, "ic08": 256, "ic14": 512, "ic09": 512, "ic10": 1024,
		"is32": 0, "s8mk": 0, "il32": 0, "l8mk": 0, "TOC ": 0,
	}
}

// Check reads every picture in an .icns file. The file must have each element that Of writes, once, and
// no other, and each picture must be whole.
func Check(file []byte) error {
	if err := checkElements(file); err != nil {
		return err
	}
	from, err := icns.NewDecoder(bytes.NewReader(file))
	if err != nil {
		return fmt.Errorf("no .icns file: %w", err)
	}
	for _, entry := range from.Icons() {
		if _, err := entry.Decode(); err != nil {
			return fmt.Errorf("a picture in the .icns: %w", err)
		}
	}
	return nil
}

// checkElements walks the file's elements before a decoder makes room for what they say they hold. The
// decoder takes more kinds of picture than Of writes, and another .icns file is one of them.
func checkElements(file []byte) error {
	const head = 8 // a name of four bytes, and a length that counts these eight too
	broken := errors.New("no .icns file: its elements do not fill it")
	if len(file) < head || string(file[:4]) != "icns" || uint64(binary.BigEndian.Uint32(file[4:])) != uint64(len(file)) {
		return broken
	}
	missing := elements()
	for rest := file[head:]; len(rest) > 0; {
		if len(rest) < head {
			return broken
		}
		// An element with nothing in it is one that the decoder passes over.
		length := uint64(binary.BigEndian.Uint32(rest[4:]))
		if length <= head || length > uint64(len(rest)) {
			return broken
		}
		name := string(rest[:4])
		side, ok := missing[name]
		if !ok {
			return fmt.Errorf("the .icns has an element %q that is not written here, or has it twice", name)
		}
		delete(missing, name)
		if err := checkSize(name, rest[head:length], side); err != nil {
			return err
		}
		rest = rest[length:]
	}
	if len(missing) > 0 {
		return fmt.Errorf("the .icns lacks %q", slices.Sorted(maps.Keys(missing)))
	}
	return nil
}

// checkSize wants a PNG that says it has that many pixels a side, or takes anything when side is 0.
func checkSize(name string, element []byte, side int) error {
	if side == 0 {
		return nil
	}
	size, err := png.DecodeConfig(bytes.NewReader(element))
	if err != nil {
		return fmt.Errorf("%q in the .icns is no PNG: %w", name, err)
	}
	if size.Width != side || size.Height != side {
		return fmt.Errorf("%q in the .icns says it is %d by %d, and not %d by %d", name, size.Width, size.Height, side, side)
	}
	return nil
}

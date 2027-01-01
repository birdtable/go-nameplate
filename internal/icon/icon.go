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

	"github.com/jackmordaunt/icns/v4"
)

// largest is the most pixels a side that an .icns has a place for.
const largest = 1024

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

// Check reads every picture in an .icns file. Each must be whole, and there must be one for each size
// that Of writes.
func Check(file []byte) error {
	if err := checkSizes(file); err != nil {
		return err
	}
	from, err := icns.NewDecoder(bytes.NewReader(file))
	if err != nil {
		return fmt.Errorf("no .icns file: %w", err)
	}
	has := map[int]bool{}
	for _, entry := range from.Icons() {
		picture, err := entry.Decode()
		if err != nil {
			return fmt.Errorf("a picture in the .icns: %w", err)
		}
		size := picture.Bounds().Size()
		if size.X != size.Y {
			return fmt.Errorf("a picture in the .icns is %d by %d", size.X, size.Y)
		}
		has[size.X] = true
	}
	for _, slot := range slots() {
		if !has[int(slot.Pixels())] {
			return fmt.Errorf("the .icns has no picture of %d pixels", slot.Pixels())
		}
	}
	return nil
}

// checkSizes walks the file's elements and refuses a picture that says it is larger than any icon,
// before a decoder makes room for it.
func checkSizes(file []byte) error {
	const head = 8 // a name of four bytes, and a length that counts these eight too
	broken := errors.New("no .icns file: its elements do not fill it")
	if len(file) < head || string(file[:4]) != "icns" || uint64(binary.BigEndian.Uint32(file[4:])) != uint64(len(file)) {
		return broken
	}
	for rest := file[head:]; len(rest) > 0; {
		if len(rest) < head {
			return broken
		}
		length := uint64(binary.BigEndian.Uint32(rest[4:]))
		if length < head || length > uint64(len(rest)) {
			return broken
		}
		element := rest[head:length]
		if size, _, err := image.DecodeConfig(bytes.NewReader(element)); err == nil && (size.Width > largest || size.Height > largest) {
			return fmt.Errorf("a picture in the .icns says it is %d by %d", size.Width, size.Height)
		}
		rest = rest[length:]
	}
	return nil
}

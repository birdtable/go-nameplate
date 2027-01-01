package winexe

import (
	"bytes"
	"fmt"
	"image"
	"image/png"

	"github.com/tc-hib/winres"
)

// drawIcon asks for the drawing at every size.
func drawIcon(pictures Pictures) (*winres.Icon, error) {
	var drawn []image.Image
	for _, size := range iconSizes() {
		picture, err := drawSize(pictures, size)
		if err != nil {
			return nil, fmt.Errorf("picture of %d pixels: %w", size, err)
		}
		drawn = append(drawn, picture)
	}
	icon, err := winres.NewIconFromImages(drawn)
	if err != nil {
		return nil, fmt.Errorf("the icon: %w", err)
	}
	return icon, nil
}

func drawSize(pictures Pictures, size int) (image.Image, error) {
	data, err := pictures(size)
	if err != nil {
		return nil, err
	}
	picture, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("it is no PNG: %w", err)
	}
	if bounds := picture.Bounds(); bounds.Dx() != size || bounds.Dy() != size {
		return nil, fmt.Errorf("it is %dx%d", bounds.Dx(), bounds.Dy())
	}
	return picture, nil
}

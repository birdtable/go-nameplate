package winexe

import (
	"bytes"
	"fmt"
	"image"
	"image/png"

	"github.com/tc-hib/winres"
)

// drawAll asks for the drawing at every size. It gives the icon of the programs, and the picture to lie
// beside them as an .ico file, which is nil unless the data file asks for it.
func drawAll(release Release) (*winres.Icon, []byte, error) {
	var drawn, kept []image.Image
	for _, size := range iconSizes() {
		one, err := drawSize(release.Pictures, size)
		if err != nil {
			return nil, nil, fmt.Errorf("picture of %d pixels: %w", size, err)
		}
		drawn, kept = append(drawn, one), append(kept, withAlpha(one))
	}
	icon, err := winres.NewIconFromImages(drawn)
	if err != nil {
		return nil, nil, fmt.Errorf("the icon: %w", err)
	}
	if !release.Plate.Windows.Picture {
		return icon, nil, nil
	}
	beside, err := winres.NewIconFromImages(kept)
	if err != nil {
		return nil, nil, fmt.Errorf("the picture: %w", err)
	}
	picture, err := icoOf(beside)
	return icon, picture, err
}

// alphaImage is an image that is written with its alpha channel. Go leaves the channel out when no pixel is
// transparent, and Windows then shows no icon with a notification. A program's own icon stays as Go writes
// it, so that CheckZip still takes the releases that are out.
type alphaImage struct{ *image.NRGBA }

// Opaque is what Go's encoder asks.
func (alphaImage) Opaque() bool { return false }

func withAlpha(from image.Image) alphaImage {
	to := image.NewNRGBA(from.Bounds())
	for i := range len(to.Pix) / 4 {
		x, y := to.Rect.Min.X+i%to.Rect.Dx(), to.Rect.Min.Y+i/to.Rect.Dx()
		to.Set(x, y, from.At(x, y))
	}
	return alphaImage{to}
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

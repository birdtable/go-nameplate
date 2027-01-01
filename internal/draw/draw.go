// Package draw turns a project's one drawing into pictures of any size.
//
// Built on: resvg, which the caller has pinned and fetched.
// Adds: the refusal of a drawing that would come out otherwise on another machine, and a look at each
// picture that comes back.
// Configured by: the caller, who gives the path of resvg.
package draw

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"image/png"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/birdtable/go-nameplate/internal/tool"
	"github.com/birdtable/go-proc/proc"
)

const (
	svgSpace = "http://www.w3.org/2000/svg"
	// mostSize is the largest picture an icon has.
	mostSize = 1024
	// mostBytes is above what a picture of mostSize takes with no compression at all.
	mostBytes = 8 << 20
	timeout   = time.Minute
)

// Drawing is an SVG that Parse took.
type Drawing struct{ svg []byte }

// Parse takes an SVG whose pictures follow from its own bytes alone. It must be square. It must hold
// no text, whose letters come from the fonts of the machine, and no picture from another file: a
// project turns text into paths before it hands the drawing over.
//
// resvg reads the bytes again with a reader of its own. What the two readers could take for two
// different documents is refused: a DOCTYPE, which they skip in different ways, and a name that begins
// or ends with a colon, which is no name here and a plain one there.
func Parse(svg []byte) (Drawing, error) {
	from := xml.NewDecoder(bytes.NewReader(svg))
	depth, roots := 0, 0
	for {
		token, err := from.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return Drawing{}, fmt.Errorf("the drawing is no SVG: %w", err)
		}
		switch token := token.(type) {
		case xml.StartElement:
			if depth == 0 {
				roots++
				if err := checkRoot(token); err != nil {
					return Drawing{}, err
				}
			}
			depth++
			if err := checkElement(token); err != nil {
				return Drawing{}, err
			}
		case xml.Directive:
			return Drawing{}, errors.New("the drawing has a DOCTYPE, which a drawing does without: take the line out")
		case xml.EndElement:
			depth--
		default:
		}
	}
	if roots != 1 {
		return Drawing{}, fmt.Errorf("the drawing is no SVG: it has %d root elements", roots)
	}
	return Drawing{svg: bytes.Clone(svg)}, nil
}

func checkElement(element xml.StartElement) error {
	for _, attr := range element.Attr {
		if strings.Contains(attr.Name.Local, ":") {
			return fmt.Errorf("the drawing has an attribute with a name that is none: %q", attr.Name.Local)
		}
	}
	name := element.Name.Local
	if strings.Contains(name, ":") {
		return fmt.Errorf("the drawing has an element with a name that is none: %q", name)
	}
	switch name {
	case "text":
		return errors.New("the drawing has a <text>, which looks different with other fonts: turn it into a path")
	case "image", "feImage":
		return fmt.Errorf("the drawing has an <%s>, which can bring in another file: draw it as shapes", name)
	default:
		return nil
	}
}

func checkRoot(root xml.StartElement) error {
	if root.Name.Local != "svg" || root.Name.Space != svgSpace {
		return fmt.Errorf("the drawing is no SVG: its root is <%s> in the name space %q", root.Name.Local, root.Name.Space)
	}
	var box, width, height string
	for _, attr := range root.Attr {
		if attr.Name.Space != "" {
			continue
		}
		switch attr.Name.Local {
		case "viewBox":
			box = attr.Value
		case "width":
			width = attr.Value
		case "height":
			height = attr.Value
		default:
		}
	}
	if width != height || !squareBox(box) {
		return fmt.Errorf("the drawing must be square: its viewBox is %q, its width %q and its height %q", box, width, height)
	}
	return nil
}

func squareBox(box string) bool {
	fields := strings.Fields(strings.ReplaceAll(box, ",", " "))
	if len(fields) != 4 {
		return false
	}
	wide, err := strconv.ParseFloat(fields[2], 64)
	if err != nil {
		return false
	}
	high, err := strconv.ParseFloat(fields[3], 64)
	return err == nil && wide == high && wide > 0 && !math.IsInf(wide, 0)
}

// SVG returns the drawing as it was given.
func (d Drawing) SVG() []byte { return bytes.Clone(d.svg) }

// PNG draws the drawing with the resvg at that absolute path, size pixels wide and high. What comes
// back is read whole before it is returned, and is an error when it is no PNG of that size.
func (d Drawing) PNG(ctx context.Context, resvg string, size int) ([]byte, error) {
	if len(d.svg) == 0 {
		return nil, errors.New("there is no drawing: Parse gives one")
	}
	if size < 1 || size > mostSize {
		return nil, fmt.Errorf("a picture has 1 to %d pixels a side, and not %d", mostSize, size)
	}
	side := strconv.Itoa(size)
	picture, err := tool.Run(ctx, tool.Call{
		Path: resvg,
		Args: []string{
			"--width", side, "--height", side,
			"--skip-system-fonts", "--resources-dir", proc.NeutralDir(),
			"-", "-c",
		},
		Stdin:      d.svg,
		Timeout:    timeout,
		MostOutput: mostBytes,
	})
	if err != nil {
		return nil, fmt.Errorf("draw at %d pixels: %w", size, err)
	}
	head, err := png.DecodeConfig(bytes.NewReader(picture))
	if err != nil {
		return nil, fmt.Errorf("draw at %d pixels: no PNG came back: %w", size, err)
	}
	if head.Width != size || head.Height != size {
		return nil, fmt.Errorf("draw at %d pixels: the picture that came back is %d by %d", size, head.Width, head.Height)
	}
	if _, err := png.Decode(bytes.NewReader(picture)); err != nil {
		return nil, fmt.Errorf("draw at %d pixels: a broken PNG came back: %w", size, err)
	}
	return picture, nil
}

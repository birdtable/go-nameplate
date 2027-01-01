package draw_test

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/go-nameplate/internal/draw"
)

// TestMain lets this test binary stand in for resvg: draw calls a program by its path, with no
// variable of ours in its environment, so the arguments are what tells the two uses apart.
func TestMain(m *testing.M) {
	if slices.Contains(os.Args, "--resources-dir") {
		os.Exit(standIn(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)) //nolint:forbidigo // cli.errors.3: the stand-in's own streams, read by the run that started it
	}
	os.Exit(m.Run())
}

// standIn answers with a picture of the size it is asked for, or with the fault that the drawing's id
// names.
func standIn(args []string, in io.Reader, out, errOut io.Writer) int {
	svg, err := io.ReadAll(in)
	if err != nil || !slices.Contains(args, "--skip-system-fonts") || !slices.Equal(args[len(args)-2:], []string{"-", "-c"}) {
		return 9
	}
	wide, err := strconv.Atoi(args[slices.Index(args, "--width")+1])
	if err != nil {
		return 9
	}
	high, err := strconv.Atoi(args[slices.Index(args, "--height")+1])
	if err != nil {
		return 9
	}
	var picture bytes.Buffer
	if bytes.Contains(svg, []byte(`id="half"`)) {
		high /= 2
	}
	if err := png.Encode(&picture, image.NewNRGBA(image.Rect(0, 0, wide, high))); err != nil {
		return 9
	}
	answer := picture.Bytes()
	switch {
	case bytes.Contains(svg, []byte(`id="fails"`)):
		_, _ = io.WriteString(errOut, "cannot draw this")
		return 3
	case bytes.Contains(svg, []byte(`id="words"`)):
		answer = []byte("no picture")
	case bytes.Contains(svg, []byte(`id="cut"`)):
		answer = answer[:len(answer)-20]
	default:
	}
	if _, err := out.Write(answer); err != nil {
		return 9
	}
	return 0
}

// square is a drawing with that id, which tells standIn what to answer.
func square(id string) string {
	return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 8 8"><path id="` + id + `" d="M1 1h6v6h-6z"/></svg>`
}

// What it costs when this fails: a release's icon depends on the fonts or the files of the machine that
// packed it, or it is stretched.
func TestParseRefusesADrawingThatIsNotItsOwn(t *testing.T) {
	t.Parallel()
	const open = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 8 8">`
	for _, c := range []struct{ name, svg, want string }{
		{"text", open + `<g><text>a</text></g></svg>`, "has a <text>"},
		{"text under a prefix", `<s:svg xmlns:s="http://www.w3.org/2000/svg" viewBox="0 0 8 8"><s:text/></s:svg>`, "has a <text>"},
		{"a picture from a file", open + `<image href="other.png"/></svg>`, "has an <image>"},
		{"a filter's picture", open + `<filter><feImage href="other.png"/></filter></svg>`, "has an <feImage>"},
		{"an entity of its own", `<!DOCTYPE svg [<!ENTITY t "<text/>">]>` + open + `&t;</svg>`, "has a DOCTYPE"},
		{"a DOCTYPE that hides a picture", `<!DOCTYPE svg [<?x '?>]>` + open + `<image href="/other.png"/></svg><!-- '>]>` +
			open + `</svg> -->`, "has a DOCTYPE"},
		{"a picture with an empty prefix", open + `<:image href="/other.png"/></svg>`, `a name that is none: ":image"`},
		{"text with an empty prefix", open + `<g><:text>a</:text></g></svg>`, `a name that is none: ":text"`},
		{"a name that ends with a colon", open + `<image: href="/other.png"/></svg>`, `a name that is none: "image:"`},
		{"a width with an empty prefix", `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 8 8" :width="9"/>`, `a name that is none: ":width"`},
		{"nothing", "", "0 root elements"},
		{"two roots", open + `</svg>` + open + `</svg>`, "2 root elements"},
		{"cut short", open + `<path`, "no SVG"},
		{"another root", `<html xmlns="http://www.w3.org/2000/svg"/>`, "no SVG"},
		{"no name space", `<svg viewBox="0 0 8 8"/>`, "no SVG"},
		{"no viewBox", `<svg xmlns="http://www.w3.org/2000/svg" width="8" height="8"/>`, "must be square"},
		{"a wide viewBox", `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 9 8"/>`, "must be square"},
		{"a wide picture", `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 8 8" width="9" height="8"/>`, "must be square"},
		{"no size", `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 0 0"/>`, "must be square"},
		{"no number", `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 NaN NaN"/>`, "must be square"},
		{"no end", `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 Inf Inf"/>`, "must be square"},
	} {
		if _, err := draw.Parse([]byte(c.svg)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want an error with %q", c.name, err, c.want)
		}
	}
}

// Parse takes a square drawing of shapes, and gives the same bytes back.
func TestParseTakesASquareDrawing(t *testing.T) {
	t.Parallel()
	for _, svg := range []string{
		square("a"),
		`<?xml version="1.0" encoding="UTF-8"?>` + "\n" + square("a"),
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0,0,8.5,8.5" width="100%" height="100%"><title>text</title></svg>`,
	} {
		drawing, err := draw.Parse([]byte(svg))
		if err != nil {
			t.Errorf("%s: %v", svg, err)
		}
		if got := string(drawing.SVG()); err == nil && got != svg {
			t.Errorf("SVG gave %q, want %q", got, svg)
		}
	}
}

// What it costs when this fails: a release gets a missing, a broken or a stretched icon, and nobody is
// told.
func TestPNGReturnsAWholePictureOfTheSizeOrAnError(t *testing.T) {
	t.Parallel()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, id, resvg string
		size            int
		want            string
	}{
		{"the least size", "good", self, 16, ""},
		{"the largest size", "good", self, 1024, ""},
		{"an exit that is not 0", "fails", self, 16, `ended with 3, and said: "cannot draw this"`},
		{"no picture", "words", self, 16, "no PNG came back"},
		{"a picture cut short", "cut", self, 16, "a broken PNG came back"},
		{"a picture of another size", "half", self, 16, "is 16 by 8"},
		{"no size", "good", self, 0, "1 to 1024 pixels"},
		{"too large a size", "good", self, 1025, "1 to 1024 pixels"},
		{"a name for PATH to find", "good", "resvg", 16, "must be absolute"},
	} {
		drawing, err := draw.Parse([]byte(square(c.id)))
		if err != nil {
			t.Fatal(err)
		}
		picture, err := drawing.PNG(t.Context(), c.resvg, c.size)
		if c.want != "" {
			if err == nil || !strings.Contains(err.Error(), c.want) || picture != nil {
				t.Errorf("%s: %d bytes, %v, want an error with %q", c.name, len(picture), err, c.want)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if head, err := png.DecodeConfig(bytes.NewReader(picture)); err != nil || head.Width != c.size || head.Height != c.size {
			t.Errorf("%s: %+v, %v", c.name, head, err)
		}
	}
}

// A Drawing that Parse did not give draws nothing.
func TestPNGNeedsADrawing(t *testing.T) {
	t.Parallel()
	if _, err := (draw.Drawing{}).PNG(t.Context(), "/resvg", 16); err == nil || !strings.Contains(err.Error(), "no drawing") {
		t.Errorf("got %v", err)
	}
}

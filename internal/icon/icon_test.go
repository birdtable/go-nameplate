package icon_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-nameplate/internal/icon"
)

func picture(wide, high int) ([]byte, error) {
	drawn := image.NewNRGBA(image.Rect(0, 0, wide, high))
	drawn.Set(0, 0, color.NRGBA{R: 200, A: 255})
	var file bytes.Buffer
	err := png.Encode(&file, drawn)
	return file.Bytes(), err
}

func square(size int) ([]byte, error) { return picture(size, size) }

// Each size is drawn once, and the same pictures give the same file, which Check takes.
func TestOfWritesEverySizeAndTheSameBytes(t *testing.T) {
	t.Parallel()
	var files [][]byte
	for range 2 {
		var drawn []int
		file, err := icon.Of(func(size int) ([]byte, error) {
			drawn = append(drawn, size)
			return square(size)
		})
		if err != nil {
			t.Fatal(err)
		}
		slices.Sort(drawn)
		if !slices.Equal(drawn, []int{16, 32, 64, 128, 256, 512, 1024}) {
			t.Errorf("drawn: %v", drawn)
		}
		files = append(files, file)
	}
	if !bytes.Equal(files[0], files[1]) {
		t.Error("two runs wrote two files")
	}
	if err := icon.Check(files[0]); err != nil {
		t.Error(err)
	}
}

// A picture that is not drawn, is no PNG or has another size is an error.
func TestOfRefusesAPictureOfAnotherKind(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, says string
		draw       func(size int) ([]byte, error)
	}{
		{"not drawn", "no drawing", func(int) ([]byte, error) { return nil, errors.New("no drawing") }},
		{"no PNG", "the picture of 16 pixels", func(int) ([]byte, error) { return []byte("x"), nil }},
		{"another size", "is 8 by 16", func(size int) ([]byte, error) { return picture(size/2, size) }},
	} {
		if _, err := icon.Of(c.draw); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v, want an error with %q", c.name, err, c.says)
		}
	}
}

// elements cuts an .icns file into its elements, each with its head.
func elements(file []byte) [][]byte {
	var all [][]byte
	for rest := file[8:]; len(rest) > 0; {
		length := binary.BigEndian.Uint32(rest[4:])
		all = append(all, rest[:length])
		rest = rest[length:]
	}
	return all
}

func element(name string, body []byte) []byte {
	head := binary.BigEndian.AppendUint32([]byte(name), uint32(8+len(body)))
	return append(head, body...)
}

func joined(all ...[]byte) []byte { return element("icns", bytes.Join(all, nil)) }

// What it costs when this fails: a release with a broken icon, or an archive whose icon fills the memory
// of the machine that checks it.
func TestCheckRefusesAnIconThatIsNotWhole(t *testing.T) {
	t.Parallel()
	good, err := icon.Of(square)
	if err != nil {
		t.Fatal(err)
	}
	all := elements(good)
	small, err := square(16)
	if err != nil {
		t.Fatal(err)
	}
	oblong, err := picture(8, 16)
	if err != nil {
		t.Fatal(err)
	}
	huge := bytes.Clone(small)
	binary.BigEndian.PutUint32(huge[16:], 100_000)
	binary.BigEndian.PutUint32(huge[20:], 100_000)
	// The head's own checksum, so that the size is what is refused.
	binary.BigEndian.PutUint32(huge[29:], crc32.ChecksumIEEE(huge[12:29]))
	large := slices.IndexFunc(all, func(e []byte) bool { return string(e[:4]) == "ic10" })
	if large < 0 {
		t.Fatal("there is no element ic10")
	}
	without := slices.Delete(slices.Clone(all), large, large+1)
	cut := slices.Clone(all)
	cut[large] = element("ic10", all[large][8:len(all[large])-20])
	for _, c := range []struct {
		name string
		file []byte
		says string
	}{
		{"empty", nil, "no .icns file"},
		{"a PNG", small, "no .icns file"},
		{"cut short", good[:len(good)-1], "no .icns file"},
		{"an element longer than the file", joined(append([]byte("ic10"), 0xff, 0xff, 0xff, 0xff)), "do not fill it"},
		{"an element of no length", joined(append([]byte("ic10"), 0, 0, 0, 0)), "do not fill it"},
		{"one size missing", joined(without...), "no picture of 1024 pixels"},
		{"a picture cut short", joined(cut...), "a picture in the .icns"},
		{"a picture that is not square", joined(append(slices.Clone(all), element("ic10", oblong))...), "is 8 by 16"},
		{"a picture that says it is huge", joined(append(slices.Clone(all), element("ic10", huge))...), "says it is 100000 by 100000"},
	} {
		if err := icon.Check(c.file); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v, want an error with %q", c.name, err, c.says)
		}
	}
}

package linux_test

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/go-nameplate"
	"github.com/birdtable/go-nameplate/internal/linux"
)

const (
	drawing = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1"/>`
	entry   = "usr/share/applications/com.example.demo.desktop"
	scaled  = "usr/share/icons/hicolor/scalable/apps/com.example.demo.svg"
	small   = "usr/share/icons/hicolor/16x16/apps/com.example.demo.png"
)

func plate() nameplate.Nameplate {
	return nameplate.Nameplate{
		Parts: []nameplate.Part{
			{Name: "demo", Title: "Demo", Identifier: "com.example.demo"},
			{Name: "demo-engine", Title: "Demo Engine", Identifier: "com.example.demo.engine"},
		},
		Drawing: "mark/demo.svg",
		Linux:   nameplate.Linux{Comment: `Shows a\demo`, Categories: []string{"Utility"}},
	}
}

func picture(size int) ([]byte, error) {
	var b bytes.Buffer
	err := png.Encode(&b, image.NewGray(image.Rect(0, 0, size, size)))
	return b.Bytes(), err
}

// colored is a PNG of that size that picture does not give.
func colored(t *testing.T, size int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, size, size))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// written is the tree Write makes of p, read back.
func written(t *testing.T, p nameplate.Nameplate) fstest.MapFS {
	t.Helper()
	out := t.TempDir()
	if err := linux.Write(p, []byte(drawing), picture, out); err != nil {
		t.Fatal(err)
	}
	got := fstest.MapFS{}
	err := fs.WalkDir(os.DirFS(out), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(filepath.Join(out, filepath.FromSlash(name)))
		got[name] = &fstest.MapFile{Data: data}
		if err != nil {
			return fmt.Errorf("read %s: %w", name, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestWriteMakesAnEntryAndIconsForEachPart(t *testing.T) {
	t.Parallel()
	got := written(t, plate())
	var want []string
	for _, id := range []string{"com.example.demo", "com.example.demo.engine"} {
		want = append(want, "usr/share/applications/"+id+".desktop", "usr/share/icons/hicolor/scalable/apps/"+id+".svg")
		for _, size := range []string{"16x16", "24x24", "32x32", "48x48", "64x64", "128x128", "256x256", "512x512"} {
			want = append(want, "usr/share/icons/hicolor/"+size+"/apps/"+id+".png")
		}
	}
	slices.Sort(want)
	if names := slices.Sorted(maps.Keys(got)); !slices.Equal(names, want) {
		t.Errorf("files = %q, want %q", names, want)
	}
	const text = "[Desktop Entry]\nType=Application\nName=Demo\nComment=Shows a\\\\demo\nExec=demo\n" +
		"Icon=com.example.demo\nCategories=Utility;\nNoDisplay=true\n"
	if data := string(got[entry].Data); data != text {
		t.Errorf("entry = %q, want %q", data, text)
	}
}

func TestWriteGivesTheSameBytesTwice(t *testing.T) {
	t.Parallel()
	first, second := written(t, plate()), written(t, plate())
	same := func(a, b *fstest.MapFile) bool { return bytes.Equal(a.Data, b.Data) }
	if !maps.EqualFunc(first, second, same) {
		t.Error("two writes of one input differ")
	}
}

func TestTextThatIsNotUTF8IsNotWritten(t *testing.T) {
	t.Parallel()
	p := plate()
	p.Linux.Comment = "a\xffb"
	if data := string(written(t, p)[entry].Data); !strings.Contains(data, "\nComment=a\ufffdb\n") {
		t.Errorf("entry = %q", data)
	}
}

func TestAFirstSpaceOfACommentIsKept(t *testing.T) {
	t.Parallel()
	p := plate()
	p.Linux.Comment = " indented"
	if data := string(written(t, p)[entry].Data); !strings.Contains(data, "\nComment=\\sindented\n") {
		t.Errorf("entry = %q", data)
	}
}

func TestWriteRefusesAndWritesNothing(t *testing.T) {
	t.Parallel()
	broken := plate()
	broken.Linux.Comment = "a\nExec=x"
	climbing := plate()
	climbing.Parts[0].Identifier = "../demo"
	wrong := func(int) ([]byte, error) { return picture(1) }
	failing := func(int) ([]byte, error) { return nil, errors.New("no renderer") }
	for name, c := range map[string]struct {
		plate    nameplate.Nameplate
		drawing  string
		pictures linux.Pictures
		says     string
	}{
		"a line break":              {broken, drawing, picture, "linux.comment"},
		"an identifier that climbs": {climbing, drawing, picture, "identifier"},
		"no drawing":                {plate(), "", picture, "drawing is empty"},
		"a picture of another size": {plate(), drawing, wrong, "1 by 1 pixels"},
		"no picture":                {plate(), drawing, failing, "no renderer"},
	} {
		out := filepath.Join(t.TempDir(), "out")
		err := linux.Write(c.plate, []byte(c.drawing), c.pictures, out)
		if err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v, want an error that says %q", name, err, c.says)
		}
		if _, err := os.Stat(out); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: the folder is there: %v", name, err)
		}
	}
}

func TestCheckTakesWhatWriteMakes(t *testing.T) {
	t.Parallel()
	if err := linux.Check(plate(), []byte(drawing), picture, written(t, plate())); err != nil {
		t.Error(err)
	}
}

func TestCheckNamesEveryFault(t *testing.T) {
	t.Parallel()
	whole := written(t, plate())
	change := func(old, new string) []byte { return []byte(strings.Replace(string(whole[entry].Data), old, new, 1)) }
	other, err := picture(1)
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		file string
		data []byte
		says string
	}{
		"no entry":          {entry, nil, "the entry of demo"},
		"another name":      {entry, change("Name=Demo", "Name=demo"), `line 3 is "Name=demo"`},
		"another program":   {entry, change("Exec=demo", "Exec=other"), `line 5 is "Exec=other"`},
		"another icon":      {entry, change("Icon=com", "Icon=org"), `line 6 is "Icon=org`},
		"shown in the menu": {entry, change("NoDisplay=true", "NoDisplay=false"), `is "NoDisplay=false"`},
		"a key twice":       {entry, change("Exec=demo", "Exec=demo\nExec=other"), `line 6 is "Exec=other"`},
		"another key":       {entry, change("NoDisplay=true", "NoDisplay=true\nDBusActivatable=true"), "DBusActivatable"},
		"a name in German":  {entry, change("Exec=demo", "Name[de]=x\nExec=demo"), "Name[de]"},
		"no drawing":        {scaled, nil, "the drawing of demo"},
		"another drawing":   {scaled, []byte("<svg/>"), "is not the drawing"},
		"no picture":        {small, nil, "a picture of demo"},
		"a picture too big": {small, other, "1 by 1 pixels"},
		"a broken picture":  {small, []byte("x"), "not a PNG"},
		"another picture":   {small, colored(t, 16), "is not the drawing's picture"},
	} {
		tree := maps.Clone(whole)
		if c.data == nil {
			delete(tree, c.file)
		} else {
			tree[c.file] = &fstest.MapFile{Data: c.data}
		}
		if err := linux.Check(plate(), []byte(drawing), picture, tree); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v, want an error that says %q", name, err, c.says)
		}
	}
}

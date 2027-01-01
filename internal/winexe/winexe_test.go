package winexe

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"

	"github.com/birdtable/go-nameplate"
)

const stripped = "-s -w"

// drawing gives pictures of one colour.
func drawing(c color.NRGBA) Pictures {
	return func(size int) ([]byte, error) {
		picture := image.NewNRGBA(image.Rect(0, 0, size, size))
		for y := range size {
			for x := range size {
				picture.SetNRGBA(x, y, c)
			}
		}
		var data bytes.Buffer
		err := png.Encode(&data, picture)
		return data.Bytes(), err
	}
}

func demoRelease() Release {
	return Release{
		Plate: nameplate.Nameplate{
			Parts: []nameplate.Part{
				{Name: "demo", Title: "Demo"},
				{Name: "demo-engine", Title: "Demo Engine"},
			},
			Windows: nameplate.Windows{Company: "Example Company", Copyright: "© Example Company"},
		},
		Version:  "v1.2.3-rc.1",
		Pictures: drawing(color.NRGBA{R: 255, B: 255, A: 255}),
	}
}

// onePart is demoRelease with its first part alone.
func onePart() Release {
	release := demoRelease()
	release.Plate.Parts = release.Plate.Parts[:1]
	return release
}

func build(t *testing.T, arch, ldflags string) []byte {
	t.Helper()
	out := filepath.Join(t.TempDir(), "demo.exe")
	cmd := exec.CommandContext(t.Context(), "go", "build", "-trimpath", "-ldflags", ldflags, "-o", out, "./testdata/demo")
	cmd.Env = append(os.Environ(), "GOOS=windows", "GOARCH="+arch, "CGO_ENABLED=0")
	if said, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, said)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

type file struct {
	name string
	data []byte
	mode fs.FileMode
}

func zipOf(t *testing.T, files ...file) []byte {
	t.Helper()
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	for _, f := range files {
		header := &zip.FileHeader{Name: f.name, Method: zip.Deflate}
		if f.mode != 0 {
			header.SetMode(f.mode)
		}
		entry, err := w.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(f.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func unzip(t *testing.T, data []byte) map[string][]byte {
	t.Helper()
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	all := map[string][]byte{}
	for _, f := range r.File {
		if all[f.Name], err = read(f, maxProgram); err != nil {
			t.Fatal(err)
		}
	}
	return all
}

func packed(t *testing.T, archive []byte, release Release) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := PackZip(&out, bytes.NewReader(archive), int64(len(archive)), release); err != nil {
		t.Fatalf("PackZip: %v", err)
	}
	return out.Bytes()
}

func check(archive []byte, release Release) error {
	return CheckZip(bytes.NewReader(archive), int64(len(archive)), release)
}

// shown is one program's version strings, read without the package's own check.
func shown(t *testing.T, exe []byte) version.StringTable {
	t.Helper()
	set, err := winres.LoadFromEXE(bytes.NewReader(exe))
	if err != nil {
		t.Fatal(err)
	}
	info, err := version.FromBytes(set.Get(winres.RT_VERSION, winres.ID(1), language))
	if err != nil {
		t.Fatal(err)
	}
	return *info.Table()[language]
}

func TestPackZipGivesEveryProgramItsNameDetailsAndIcon(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ arch, ldflags string }{
		{"amd64", ""}, {"amd64", stripped}, {"arm64", ""}, {"arm64", stripped},
	} {
		exe := build(t, c.arch, c.ldflags)
		readme := []byte("read me")
		archive := zipOf(t, file{name: "demo/demo.exe", data: exe},
			file{name: "demo/demo-engine.exe", data: exe}, file{name: "demo/README.txt", data: readme})
		release := demoRelease()
		out := packed(t, archive, release)
		if err := check(out, release); err != nil {
			t.Errorf("%s %q: CheckZip after PackZip: %v", c.arch, c.ldflags, err)
		}
		if !bytes.Equal(out, packed(t, archive, release)) {
			t.Errorf("%s %q: the same input gave other bytes", c.arch, c.ldflags)
		}
		if err := check(archive, release); err == nil {
			t.Errorf("%s %q: CheckZip passed an archive that was never packed", c.arch, c.ldflags)
		}
		files := unzip(t, out)
		if !bytes.Equal(files["demo/README.txt"], readme) {
			t.Errorf("%s %q: another file changed", c.arch, c.ldflags)
		}
		got := shown(t, files["demo/demo-engine.exe"])
		for key, want := range map[string]string{
			"FileDescription": "Demo Engine", "ProductName": "Demo", "FileVersion": "1.2.3-rc.1",
			"ProductVersion": "1.2.3-rc.1", "InternalName": "demo-engine", "OriginalFilename": "demo-engine.exe",
			"CompanyName": "Example Company", "LegalCopyright": "© Example Company",
		} {
			if got[key] != want {
				t.Errorf("%s %q: %s = %q, want %q", c.arch, c.ldflags, key, got[key], want)
			}
		}
	}
}

func TestPackZipLeavesOutWhatIsEmpty(t *testing.T) {
	t.Parallel()
	release := onePart()
	release.Plate.Windows = nameplate.Windows{}
	out := packed(t, zipOf(t, file{name: "demo.exe", data: build(t, "amd64", "")}), release)
	got := shown(t, unzip(t, out)["demo.exe"])
	for _, key := range []string{"CompanyName", "LegalCopyright"} {
		if value, ok := got[key]; ok {
			t.Errorf("%s is there as %q, want it left out", key, value)
		}
	}
}

// What it costs when this fails: a project's manifest is gone, and its program loses what the manifest
// asked Windows for; or Windows goes on showing an older icon or name.
func TestPackZipKeepsTheOtherResourcesAndReplacesItsOwn(t *testing.T) {
	t.Parallel()
	exe := build(t, "amd64", "")
	set := &winres.ResourceSet{}
	set.SetManifest(winres.AppManifest{Description: "kept", ExecutionLevel: winres.HighestAvailable})
	manifest := set.Get(winres.RT_MANIFEST, winres.ID(1), winres.LCIDDefault)
	old := version.Info{}
	if err := old.Set(language, version.FileDescription, "Old Name"); err != nil {
		t.Fatal(err)
	}
	set.SetVersionInfo(old)
	oldIcon, _, err := drawAll(Release{Pictures: drawing(color.NRGBA{G: 255, A: 255})})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []winres.Identifier{winres.ID(3), winres.ID(7)} {
		if err := set.SetIcon(id, oldIcon); err != nil {
			t.Fatal(err)
		}
	}
	var had bytes.Buffer
	if err := set.WriteToEXE(&had, bytes.NewReader(exe)); err != nil {
		t.Fatal(err)
	}
	release := onePart()
	out := packed(t, zipOf(t, file{name: "demo.exe", data: had.Bytes()}), release)
	if err := check(out, release); err != nil {
		t.Errorf("CheckZip: %v", err)
	}
	after, err := winres.LoadFromEXE(bytes.NewReader(unzip(t, out)["demo.exe"]))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after.Get(winres.RT_MANIFEST, winres.ID(1), winres.LCIDDefault), manifest) {
		t.Error("the manifest did not stay as it was")
	}
	if _, err := after.GetIcon(winres.ID(7)); err != nil {
		t.Errorf("the second icon did not stay: %v", err)
	}
	if n, want := len(entries(after, winres.RT_ICON)), 2*len(iconSizes()); n != want {
		t.Errorf("%d icon images, want %d: the replaced icon's images stayed or another's went", n, want)
	}
}

// signed marks a program as signed: its certificate table, the fifth data directory, points at bytes
// appended to it.
func signed(exe []byte) []byte {
	out := append(bytes.Clone(exe), make([]byte, 16)...)
	optional := int(binary.LittleEndian.Uint32(out[0x3c:])) + 24
	certificate := optional + 112 + 4*8
	binary.LittleEndian.PutUint32(out[certificate:], uint32(len(exe)))
	binary.LittleEndian.PutUint32(out[certificate+4:], 16)
	return out
}

func TestPackZipRefusesASignedProgram(t *testing.T) {
	t.Parallel()
	archive := zipOf(t, file{name: "demo.exe", data: signed(build(t, "amd64", ""))})
	err := PackZip(io.Discard, bytes.NewReader(archive), int64(len(archive)), onePart())
	if err == nil || !strings.Contains(err.Error(), "demo.exe: the program is already signed") {
		t.Errorf("PackZip = %v, want the sentence about a signed program", err)
	}
}

func TestCheckZipSaysWhatDiffers(t *testing.T) {
	t.Parallel()
	release := onePart()
	out := packed(t, zipOf(t, file{name: "demo.exe", data: build(t, "amd64", "")}), release)
	for _, c := range []struct {
		says   string
		change func(*Release)
	}{
		{"version numbers", func(r *Release) { r.Version = "1.2.4" }},
		{"Version is", func(r *Release) { r.Version = "1.2.3" }},
		{"FileDescription", func(r *Release) { r.Plate.Parts = []nameplate.Part{{Name: "demo", Title: "Other"}} }},
		{"CompanyName", func(r *Release) { r.Plate.Windows.Company = "" }},
		{"icon", func(r *Release) { r.Pictures = drawing(color.NRGBA{A: 255}) }},
	} {
		other := release
		c.change(&other)
		if err := check(out, other); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("CheckZip = %v, want an error that says %q", err, c.says)
		}
	}
}

// What it costs when this fails: a downloaded archive writes outside its folder, or a program in it is
// shipped without its details and nobody is told.
func TestPackZipAndCheckZipRefuseWhatTheyCannotTrust(t *testing.T) {
	t.Parallel()
	exe := build(t, "amd64", "")
	release := onePart()
	demo := file{name: "demo.exe", data: exe}
	for _, c := range []struct {
		says  string
		files []file
	}{
		{"has no demo.exe", []file{{name: "other.exe", data: exe}}},
		{"demo.exe twice", []file{demo, {name: "bin/demo.exe", data: exe}}},
		{"one name on some systems", []file{demo, {name: "DEMO.exe", data: exe}}},
		{"leave its folder", []file{demo, {name: "../x", data: exe}}},
		{"leave its folder", []file{demo, {name: "/x", data: exe}}},
		{"leave its folder", []file{demo, {name: `a\..\x`, data: exe}}},
		{"leave its folder", []file{demo, {name: "c:x", data: exe}}},
		{"keeps it for a device", []file{demo, {name: "CON", data: exe}}},
		{"8.3 short name", []file{demo, {name: "DEMO~1", data: exe}}},
		{"which is no folder", []file{demo, {name: "a", data: exe}, {name: "a/b", data: exe}}},
		{"not a regular file", []file{{name: "demo.exe", data: []byte("x"), mode: fs.ModeSymlink | 0o777}}},
		{"not a program", []file{{name: "demo.exe", data: []byte("text")}}},
	} {
		archive := zipOf(t, c.files...)
		packErr := PackZip(io.Discard, bytes.NewReader(archive), int64(len(archive)), release)
		for name, err := range map[string]error{"PackZip": packErr, "CheckZip": check(archive, release)} {
			if err == nil || !strings.Contains(err.Error(), c.says) {
				t.Errorf("%s = %v, want an error that says %q", name, err, c.says)
			}
		}
	}
}

// withPictures is demoRelease, which asks for a picture beside each program.
func withPictures() Release {
	release := demoRelease()
	release.Plate.Windows.Picture = true
	return release
}

// shownSizes is the sizes at which an .ico file holds a picture of the one colour that a notification can
// show. Windows shows none that has no alpha channel, which a picture read back as *image.NRGBA has.
func shownSizes(t *testing.T, ico []byte, want color.NRGBA) (sizes []int) {
	t.Helper()
	if len(ico) < 6 {
		t.Fatalf("no picture, %d bytes", len(ico))
	}
	for i := range int(binary.LittleEndian.Uint16(ico[4:])) {
		at := binary.LittleEndian.Uint32(ico[6+16*i+12:])
		picture, err := png.Decode(bytes.NewReader(ico[at:]))
		if err != nil {
			t.Fatal(err)
		}
		if alpha, ok := picture.(*image.NRGBA); ok && alpha.NRGBAAt(0, 0) == want {
			sizes = append(sizes, alpha.Rect.Dx())
		}
	}
	slices.Sort(sizes)
	return sizes
}

// What it costs when this fails: a notification has no icon, a project that asked for nothing gets files it
// does not know, or the same input gives other bytes.
func TestPackZipPutsAPictureBesideEachProgramThatAsksForIt(t *testing.T) {
	t.Parallel()
	exe := build(t, "amd64", "")
	archive := zipOf(t, file{name: "demo.exe", data: exe}, file{name: "bin/demo-engine.exe", data: exe}, file{name: "README.md", data: []byte("read me")})
	out := packed(t, archive, withPictures())
	if err := check(out, withPictures()); err != nil {
		t.Errorf("CheckZip: %v", err)
	}
	if !bytes.Equal(out, packed(t, archive, withPictures())) {
		t.Error("the same input gave other bytes")
	}
	with, without := unzip(t, out), unzip(t, packed(t, archive, demoRelease()))
	for _, name := range []string{"demo.ico", "bin/demo-engine.ico"} {
		if got, want := shownSizes(t, with[name], color.NRGBA{R: 255, B: 255, A: 255}), iconSizes(); !slices.Equal(got, slices.Sorted(slices.Values(want))) {
			t.Errorf("%s shows the drawing in the sizes %v, want %v", name, got, want)
		}
		delete(with, name)
	}
	if !maps.EqualFunc(with, without, bytes.Equal) || len(without) != 3 {
		t.Errorf("beside the pictures there is %q, and without them %q", slices.Sorted(maps.Keys(with)), slices.Sorted(maps.Keys(without)))
	}
}

// What it costs when this fails: a release's own file is gone, or lies twice under one name.
func TestPackZipRefusesAPictureInAFilesPlace(t *testing.T) {
	t.Parallel()
	exe := build(t, "amd64", "")
	programs := []file{{name: "demo.exe", data: exe}, {name: "bin/demo-engine.exe", data: exe}}
	for _, c := range []struct {
		name, says string
	}{
		{"demo.ico", "is in it twice"},
		{"DEMO.ICO", "one name on some systems"},
		{"bin/demo-engine.ico", "is in it twice"},
		{"demo.ico/", "is in it twice"},
		{"demo.ico/a", "which is no folder"},
	} {
		archive := zipOf(t, append(programs, file{name: c.name})...)
		err := PackZip(io.Discard, bytes.NewReader(archive), int64(len(archive)), withPictures())
		if err == nil || !strings.Contains(err.Error(), "with a picture beside each program") || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: PackZip = %v, want an error that says %q", c.name, err, c.says)
		}
		packed(t, archive, demoRelease()) // without a picture there is nothing in its way
	}
}

// What it costs when this fails: a release goes out without a program's picture, or with another one.
func TestCheckZipHoldsEachPictureToTheDrawing(t *testing.T) {
	t.Parallel()
	exe := build(t, "amd64", "")
	release := withPictures()
	good := unzip(t, packed(t, zipOf(t, file{name: "demo.exe", data: exe}, file{name: "demo-engine.exe", data: exe}), release))
	picture := good["demo-engine.ico"]
	for says, change := range map[string]func(){
		"no demo-engine.ico":                        func() { delete(good, "demo-engine.ico") },
		"its picture demo-engine.ico: it is larger": func() { good["demo-engine.ico"] = append(bytes.Clone(picture), 0) },
		"demo-engine.ico is not the drawing":        func() { good["demo-engine.ico"] = picture[1:] },
	} {
		change()
		var files []file
		for _, name := range slices.Sorted(maps.Keys(good)) {
			files = append(files, file{name: name, data: good[name]})
		}
		if err := check(zipOf(t, files...), release); err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("CheckZip = %v, want an error that says %q", err, says)
		}
	}
}

func TestPackZipRefusesAVersionOrAPictureItCannotWrite(t *testing.T) {
	t.Parallel()
	archive := zipOf(t, file{name: "demo.exe", data: build(t, "amd64", "")})
	for _, c := range []struct {
		says   string
		change func(*Release)
	}{
		{"not of the form", func(r *Release) { r.Version = "1.2" }},
		{"above 65535", func(r *Release) { r.Version = "1.2.70000" }},
		{"it is 8x8", func(r *Release) {
			r.Pictures = func(int) ([]byte, error) { return drawing(color.NRGBA{})(8) }
		}},
	} {
		release := onePart()
		c.change(&release)
		err := PackZip(io.Discard, bytes.NewReader(archive), int64(len(archive)), release)
		if err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("PackZip = %v, want an error that says %q", err, c.says)
		}
	}
}

// What it costs when this fails: a few kilobytes of a downloaded program make the check take all the
// machine's memory.
func TestPreflightBoundsTheResourceTree(t *testing.T) {
	t.Parallel()
	// One directory whose 600 entries all name one directory of 600 entries: 360,000 resources in 10 KB.
	const n = 600
	second := uint32(16 + 8*n)
	third := second + 16 + 8*n
	data := make([]byte, third+16+8+16)
	table := func(at uint32, count int, target uint32) {
		binary.LittleEndian.PutUint16(data[at+14:], uint16(count))
		for i := range count {
			binary.LittleEndian.PutUint32(data[int(at)+16+8*i+4:], target)
		}
	}
	table(0, n, second|0x80000000)
	table(second, n, third|0x80000000)
	table(third, 1, third+24)
	tree := resourceTree{data: data}
	if err := tree.walk(0, 0); err == nil || !strings.Contains(err.Error(), "more than 4096 resources") {
		t.Errorf("walk = %v, want the bound on resources", err)
	}
	table(0, 1, 0x80000000)
	cycle := resourceTree{data: data}
	if err := cycle.walk(0, 0); err == nil || !strings.Contains(err.Error(), "three levels") {
		t.Errorf("walk of a directory that names itself = %v, want an error", err)
	}
}

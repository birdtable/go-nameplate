package macapp_test

import (
	"bytes"
	"debug/macho"
	"errors"
	"image"
	"image/png"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-nameplate/internal/archive"
	"github.com/birdtable/go-nameplate/internal/icon"
	"github.com/birdtable/go-nameplate/internal/macapp"
	"github.com/birdtable/go-nameplate/internal/sample"
)

const (
	contents = "demo-app/Demo.app/Contents/"
	helper   = contents + "Helpers/Demo Engine.app/Contents/"
)

func demo() macapp.App {
	return macapp.App{Version: "1.2.3", Parts: []macapp.Part{
		{Name: "demo", Title: "Demo", Identifier: "example.demo"},
		{Name: "demo-engine", Title: "Demo Engine", Identifier: "example.demo.engine"},
	}}
}

func release() []archive.Entry {
	at, owner := time.Unix(1_700_000_000, 0), archive.Owner{UID: 501, User: "builder"}
	return []archive.Entry{
		{Name: "LICENSE", Kind: archive.File, Mode: 0o644, Time: at, Owner: owner, Body: []byte("licence")},
		{Name: "demo", Kind: archive.File, Mode: 0o755, Time: at, Owner: owner, Body: sample.Program(macho.CpuArm64, "main")},
		{Name: "demo-engine", Kind: archive.File, Mode: 0o755, Time: at, Owner: owner, Body: sample.Program(macho.CpuArm64, "engine")},
		{Name: "docs", Kind: archive.Folder, Mode: 0o755, Time: at, Owner: owner},
	}
}

func icns(t *testing.T, shade uint8) []byte {
	t.Helper()
	file, err := icon.Of(func(size int) ([]byte, error) {
		picture := image.NewGray(image.Rect(0, 0, size, size))
		picture.Pix[0] = shade
		var drawn bytes.Buffer
		err := png.Encode(&drawn, picture)
		return drawn.Bytes(), err
	})
	if err != nil {
		t.Fatal(err)
	}
	return file
}

// signAll signs each app as the identifiers of demo say.
func signAll(_ string, files []macapp.File) ([]macapp.File, error) {
	body := map[string][]byte{}
	for _, file := range files {
		body[file.Name] = file.Body
	}
	var signed []macapp.File
	for _, file := range files {
		if file.Program {
			under := path.Dir(path.Dir(file.Name))
			identifier := "example.demo"
			if strings.Contains(under, "Helpers") {
				identifier = "example.demo.engine"
			}
			seal := sample.Seal(body[under+"/Resources/Demo.icns"])
			file.Body = sample.Sign(file.Body, sample.Signature{Identifier: identifier, Info: body[under+"/Info.plist"], Seal: seal})
			signed = append(signed, macapp.File{Name: under + "/_CodeSignature/CodeResources", Body: seal})
		}
		signed = append(signed, file)
	}
	return signed, nil
}

func packed(t *testing.T) []archive.Entry {
	t.Helper()
	entries, err := macapp.Pack(release(), demo(), icns(t, 1), signAll)
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

func find(t *testing.T, entries []archive.Entry, name string) *archive.Entry {
	t.Helper()
	at := slices.IndexFunc(entries, func(e archive.Entry) bool { return e.Name == name })
	if at < 0 {
		t.Fatalf("there is no %s", name)
	}
	return &entries[at]
}

// The programs move into the app, a link takes each one's place, and nothing else of the release changes.
func TestPackPutsEachFileInItsPlace(t *testing.T) {
	t.Parallel()
	got, was := packed(t), release()
	if !reflect.DeepEqual(got[:2], []archive.Entry{was[0], was[3]}) {
		t.Errorf("the other files changed: %+v", got[:2])
	}
	var names []string
	for _, entry := range got[2:] {
		names = append(names, entry.Name)
		if !entry.Time.Equal(was[1].Time) || entry.Owner != was[1].Owner {
			t.Errorf("%s has another time or owner than the main program", entry.Name)
		}
		if runs := entry.Kind == archive.File && entry.Mode == 0o755; runs != strings.Contains(entry.Name, "/MacOS/") {
			t.Errorf("%s has mode %o", entry.Name, entry.Mode)
		}
	}
	if want := []string{
		helper + "Info.plist", helper + "MacOS/Demo Engine", helper + "Resources/Demo.icns", helper + "_CodeSignature/CodeResources",
		contents + "Info.plist", contents + "MacOS/Demo", contents + "Resources/Demo.icns", contents + "_CodeSignature/CodeResources",
		"demo", "demo-engine",
	}; !slices.Equal(names, want) {
		t.Errorf("got  %q\nwant %q", names, want)
	}
	for link, target := range map[string]string{"demo": contents + "MacOS/Demo", "demo-engine": helper + "MacOS/Demo Engine"} {
		if entry := find(t, got, link); entry.Kind != archive.Link || entry.Target != target {
			t.Errorf("%s: kind %d, target %q", link, entry.Kind, entry.Target)
		}
	}
	if err := macapp.Check(got, demo()); err != nil {
		t.Errorf("check: %v", err)
	}
}

// What it costs when this fails: a release is packed from something that the build tool did not write.
func TestPackRefusesAReleaseItCannotPack(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		change func(entries []archive.Entry) []archive.Entry
		says   string
	}{
		{"a program is missing", func(e []archive.Entry) []archive.Entry { return e[:2] }, `no program "demo-engine"`},
		{"a program in a folder", func(e []archive.Entry) []archive.Entry { e[1].Name = "docs/demo"; return e }, `no program "demo"`},
		{"a program nobody can run", func(e []archive.Entry) []archive.Entry { e[1].Mode = 0o644; return e }, "no macOS program that can be run"},
		{"a script", func(e []archive.Entry) []archive.Entry { e[1].Body = []byte("#!/bin/sh\n"); return e }, "no macOS program that can be run"},
		{"a link in a program's place", func(e []archive.Entry) []archive.Entry {
			e[1].Kind, e[1].Target = archive.Link, "LICENSE"
			return e
		}, "no macOS program that can be run"},
		{"an app that is there already", func(e []archive.Entry) []archive.Entry {
			return append(e, archive.Entry{Name: "demo-app/x", Kind: archive.File})
		}, "has \"demo-app/x\" already"},
	} {
		if _, err := macapp.Pack(c.change(release()), demo(), nil, signAll); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v, want an error with %q", c.name, err, c.says)
		}
	}
	if _, err := macapp.Pack(release(), macapp.App{}, nil, signAll); err == nil {
		t.Error("no part: no error")
	}
	unsigned := errors.New("not signed")
	if _, err := macapp.Pack(release(), demo(), nil, func(string, []macapp.File) ([]macapp.File, error) { return nil, unsigned }); !errors.Is(err, unsigned) {
		t.Errorf("a signer that fails: %v", err)
	}
}

// What it costs when this fails: a release goes out with a name, an icon or a signature that is not the
// project's, or one that macOS does not start.
func TestCheckRefusesAnAppThatIsNotWhatPackMakes(t *testing.T) {
	t.Parallel()
	good, other := packed(t), icns(t, 2)
	for _, c := range []struct {
		name   string
		change func(t *testing.T, entries []archive.Entry) []archive.Entry
		says   string
	}{
		{"a link is missing", func(_ *testing.T, e []archive.Entry) []archive.Entry { return e[:len(e)-1] }, "demo-engine: it is no link to"},
		{"a link to another part", func(t *testing.T, e []archive.Entry) []archive.Entry {
			t.Helper()
			find(t, e, "demo-engine").Target = contents + "MacOS/Demo"
			return e
		}, "demo-engine: it is no link to"},
		{"a file too many", func(_ *testing.T, e []archive.Entry) []archive.Entry {
			return append(e, archive.Entry{Name: contents + "MacOS/other", Kind: archive.File})
		}, "MacOS/other: it is no part of the app"},
		{"a seal is missing", func(_ *testing.T, e []archive.Entry) []archive.Entry {
			return slices.DeleteFunc(e, func(e archive.Entry) bool { return e.Name == helper+"_CodeSignature/CodeResources" })
		}, "CodeResources: there is no such file"},
		{"another Info.plist", func(t *testing.T, e []archive.Entry) []archive.Entry {
			t.Helper()
			plist := find(t, e, contents+"Info.plist")
			plist.Body = bytes.Replace(plist.Body, []byte("<string>Demo<"), []byte("<string>Demi<"), 1)
			return e
		}, "it is not what the data file and the version 1.2.3 give"},
		{"no icon", func(t *testing.T, e []archive.Entry) []archive.Entry {
			t.Helper()
			find(t, e, contents+"Resources/Demo.icns").Body = []byte("x")
			return e
		}, "no .icns file"},
		{"another icon in one part", func(t *testing.T, e []archive.Entry) []archive.Entry {
			t.Helper()
			find(t, e, helper+"Resources/Demo.icns").Body = other
			return e
		}, "it is not the main program's icon"},
		{"another icon in every part", func(t *testing.T, e []archive.Entry) []archive.Entry {
			t.Helper()
			find(t, e, helper+"Resources/Demo.icns").Body = other
			find(t, e, contents+"Resources/Demo.icns").Body = other
			return e
		}, "it changed after the app was signed"},
		{"a program nobody can run", func(t *testing.T, e []archive.Entry) []archive.Entry {
			t.Helper()
			find(t, e, contents+"MacOS/Demo").Mode = 0o700
			return e
		}, "not everybody can run it"},
		{"a program that changed", func(t *testing.T, e []archive.Entry) []archive.Entry {
			t.Helper()
			program := find(t, e, helper+"MacOS/Demo Engine")
			program.Body = bytes.Clone(program.Body)
			program.Body[5000] ^= 1
			return e
		}, "the program changed after it was signed"},
		{"a seal that is no seal", func(t *testing.T, e []archive.Entry) []archive.Entry {
			t.Helper()
			find(t, e, contents+"_CodeSignature/CodeResources").Body = []byte("<plist>")
			return e
		}, "no property list"},
	} {
		if err := macapp.Check(c.change(t, slices.Clone(good)), demo()); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v, want an error with %q", c.name, err, c.says)
		}
	}
	if err := macapp.Check(good, macapp.App{}); err == nil {
		t.Error("no part: no error")
	}
	if err := macapp.Check(release(), demo()); err == nil {
		t.Error("a release that is not packed: no error")
	}
}

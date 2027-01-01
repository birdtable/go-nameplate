package winexe

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"io/fs"
	"strings"
	"testing"

	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"
)

// places are those in a 64-bit program that the cases change.
type places struct{ coff, optional, sections int }

func placesOf(exe []byte) places {
	coff := int(binary.LittleEndian.Uint32(exe[0x3c:])) + 4
	optional := coff + 20
	return places{coff: coff, optional: optional, sections: optional + int(binary.LittleEndian.Uint16(exe[coff+16:]))}
}

func put32(exe []byte, at int, value uint32) { binary.LittleEndian.PutUint32(exe[at:], value) }

// fifteen drops the last data directory, which is empty, and moves the section table up by its 8 bytes.
func fifteen(exe []byte, h places) {
	count := int(binary.LittleEndian.Uint16(exe[h.coff+2:]))
	copy(exe[h.sections-8:], exe[h.sections:h.sections+40*count])
	binary.LittleEndian.PutUint16(exe[h.coff+16:], uint16(h.sections-h.optional-8))
	put32(exe, h.optional+108, 15)
}

// What it costs when this fails: a downloaded program of a few kilobytes makes the check or pack take
// gigabytes of memory.
func TestLoadRefusesHeadersThatDoNotHoldUp(t *testing.T) {
	t.Parallel()
	built := build(t, "amd64", stripped)
	if _, err := load(built); err != nil {
		t.Fatalf("load of an untouched program: %v", err)
	}
	const resource = 112 + 2*8
	for _, c := range []struct {
		says   string
		change func(exe []byte, h places)
	}{
		{"does not start as one", func(exe []byte, _ places) { exe[0] = 'X' }},
		{"no PE signature", func(exe []byte, h places) { exe[h.coff-4] = 'X' }},
		{"file header is cut short", func(exe []byte, _ places) { put32(exe, 0x3c, uint32(len(exe)-8)); copy(exe[len(exe)-8:], "PE\x00\x00") }},
		{"no optional header of one", func(exe []byte, h places) { exe[h.optional] = 0 }},
		{"optional header is cut short", func(exe []byte, _ places) {
			tail := exe[len(exe)-26:]
			clear(tail)
			copy(tail, "PE\x00\x00")
			binary.LittleEndian.PutUint16(tail[24:], 0x20b)
			put32(exe, 0x3c, uint32(len(exe)-26))
		}},
		{"section table is cut short", func(exe []byte, h places) {
			binary.LittleEndian.PutUint16(exe[h.coff+2:], 0xffff)
			binary.LittleEndian.PutUint16(exe[h.coff+16:], 0xffff)
		}},
		{"it names 15 data directories", fifteen},
		{"file alignment is 2147483648", func(exe []byte, h places) { put32(exe, h.optional+36, 1<<31) }},
		{"file alignment is 3000", func(exe []byte, h places) { put32(exe, h.optional+36, 3000) }},
		{"file alignment is 256", func(exe []byte, h places) { put32(exe, h.optional+36, 256) }},
		{"section alignment 256 is below", func(exe []byte, h places) { put32(exe, h.optional+32, 256) }},
		{"ends behind the file's end", func(exe []byte, h places) { put32(exe, h.sections+16, 1<<30) }},
		{"ends behind the file's end", func(exe []byte, h places) {
			put32(exe, h.sections+16, 0)
			put32(exe, h.sections+20, 0xF0000000)
		}},
		{"no section with data", func(exe []byte, h places) { binary.LittleEndian.PutUint16(exe[h.coff+2:], 0) }},
		{"a size and no address", func(exe []byte, h places) { put32(exe, h.optional+resource+4, 16) }},
		{"its resources are in no section", func(exe []byte, h places) {
			put32(exe, h.optional+resource, 0x7fff0000)
			put32(exe, h.optional+resource+4, 16)
		}},
	} {
		exe := bytes.Clone(built)
		c.change(exe, placesOf(exe))
		if _, err := load(exe); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("load = %v, want an error that says %q", err, c.says)
		}
	}
}

// What it costs when this fails: a program of a megabyte, with many symbols of one long name or many
// sections of the same relocations, makes the check take gigabytes. Each table lies behind the file's end
// here, so that reading it fails.
func TestLoadReadsNoSymbolsAndNoRelocations(t *testing.T) {
	t.Parallel()
	built := build(t, "amd64", "")
	for name, change := range map[string]func(exe []byte, h places){
		"symbols": func(exe []byte, h places) {
			put32(exe, h.coff+8, 0xF0000000)
			put32(exe, h.coff+12, 1)
		},
		"relocations": func(exe []byte, h places) {
			put32(exe, h.sections+24, 0xF0000000)
			binary.LittleEndian.PutUint16(exe[h.sections+32:], 1)
		},
	} {
		exe := bytes.Clone(built)
		change(exe, placesOf(exe))
		if _, err := load(exe); err != nil {
			t.Errorf("load of a program whose %s lie behind its end: %v", name, err)
		}
	}
}

func TestPreflightRefusesADamagedResourceTree(t *testing.T) {
	t.Parallel()
	// directory writes a directory of entries, each a pair of id and target.
	directory := func(data []byte, at int, pairs ...uint32) {
		binary.LittleEndian.PutUint16(data[at+14:], uint16(len(pairs)/2))
		for i, value := range pairs {
			put32(data, at+16+4*i, value)
		}
	}
	const sub = 0x80000000
	for _, c := range []struct {
		says string
		tree func() []byte
	}{
		{"directory lies outside its section", func() []byte { return make([]byte, 8) }},
		{"cut short", func() []byte {
			data := make([]byte, 16)
			binary.LittleEndian.PutUint16(data[14:], 5)
			return data
		}},
		{"a resource lies outside its section", func() []byte {
			data := make([]byte, 72)
			directory(data, 0, 1, sub|24)
			directory(data, 24, 1, sub|48)
			directory(data, 48, 1, 4096)
			return data
		}},
		{"larger than", func() []byte {
			data := make([]byte, 88)
			directory(data, 0, 1, sub|24)
			directory(data, 24, 1, sub|48)
			directory(data, 48, 1, 72)
			put32(data, 76, maxResourceBytes+1)
			return data
		}},
		{"name lies outside its section", func() []byte {
			data := make([]byte, 40)
			directory(data, 0, sub|4096, sub|24)
			return data
		}},
		{"larger than", func() []byte {
			// 600 entries that share one name of 65,535 characters, and one empty directory.
			const n, length = 600, 65535
			empty := 16 + 8*n
			name := empty + 16
			data := make([]byte, name+2+2*length)
			pairs := make([]uint32, 0, 2*n)
			for range n {
				pairs = append(pairs, sub|uint32(name), sub|uint32(empty))
			}
			directory(data, 0, pairs...)
			binary.LittleEndian.PutUint16(data[name:], length)
			return data
		}},
	} {
		tree := resourceTree{data: c.tree()}
		if err := tree.walk(0, 0); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("walk = %v, want an error that says %q", err, c.says)
		}
	}
}

// changed packs one program and changes its resources afterwards.
func changed(t *testing.T, change func(*winres.ResourceSet)) []byte {
	t.Helper()
	release := onePart()
	out := packed(t, zipOf(t, file{name: "demo.exe", data: build(t, "amd64", "")}), release)
	exe := unzip(t, out)["demo.exe"]
	set, err := winres.LoadFromEXE(bytes.NewReader(exe))
	if err != nil {
		t.Fatal(err)
	}
	change(set)
	var written bytes.Buffer
	if err := set.WriteToEXE(&written, bytes.NewReader(exe)); err != nil {
		t.Fatal(err)
	}
	return zipOf(t, file{name: "demo.exe", data: written.Bytes()})
}

func put(t *testing.T, set *winres.ResourceSet, kind, id winres.Identifier, lang uint16, data []byte) {
	t.Helper()
	if err := set.Set(kind, id, lang, data); err != nil {
		t.Fatal(err)
	}
}

// What it costs when this fails: an icon group that names one image 65,535 times makes the check write
// that image out as often.
func TestCheckZipCountsAnIconsImagesBeforeItReadsThem(t *testing.T) {
	t.Parallel()
	archive := changed(t, func(set *winres.ResourceSet) {
		group := bytes.Clone(set.Get(winres.RT_GROUP_ICON, iconName, 0))
		binary.LittleEndian.PutUint16(group[4:], 7)
		put(t, set, winres.RT_GROUP_ICON, iconName, 0, append(group, group[6:20]...))
	})
	if err := check(archive, onePart()); err == nil || !strings.Contains(err.Error(), "its icon has 7 images, not 6") {
		t.Errorf("CheckZip = %v, want the count of the images", err)
	}
}

func TestCheckZipHoldsTheWholeVersionResource(t *testing.T) {
	t.Parallel()
	release := onePart()
	own, err := detailsOf(release.Plate, release.Plate.Parts[0], release.Version)
	if err != nil {
		t.Fatal(err)
	}
	two, err := versionInfo(own)
	if err != nil {
		t.Fatal(err)
	}
	if err := two.Set(0x407, version.FileDescription, "Other"); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*winres.ResourceSet){
		"a second table": func(set *winres.ResourceSet) {
			put(t, set, winres.RT_VERSION, winres.ID(1), language, two.Bytes())
		},
		"another id": func(set *winres.ResourceSet) {
			data := set.Get(winres.RT_VERSION, winres.ID(1), language)
			put(t, set, winres.RT_VERSION, winres.ID(1), language, nil)
			put(t, set, winres.RT_VERSION, winres.ID(2), language, data)
		},
	} {
		err := check(changed(t, change), release)
		if err == nil || !strings.Contains(err.Error(), "not the ones written for this release") {
			t.Errorf("%s: CheckZip = %v, want an error", name, err)
		}
	}
}

// What it costs when this fails: unpacking a downloaded archive overwrites a program, or writes through a
// link to somewhere else.
func TestOpenRefusesEntriesThatLandElsewhere(t *testing.T) {
	t.Parallel()
	demo := file{name: "demo.exe", data: []byte("x")}
	many := make([]file, 1, maxEntries+1)
	many[0] = demo
	for i := range maxEntries {
		many = append(many, file{name: fmt.Sprintf("f%d", i)})
	}
	for _, c := range []struct {
		says  string
		files []file
	}{
		// Neither is a part's program, so only the entries' own check can see it.
		{`"A" and "a" are one name`, []file{demo, {name: "A"}, {name: "a"}}},
		{"ends in a dot or a space", []file{demo, {name: "demo.exe."}}},
		{"ends in a dot or a space", []file{demo, {name: "a /x"}}},
		{"not a regular file or a folder", []file{demo, {name: "link", mode: fs.ModeSymlink | 0o777}}},
		{"more than 10000 entries", many},
	} {
		archive := zipOf(t, c.files...)
		err := PackZip(io.Discard, bytes.NewReader(archive), int64(len(archive)), onePart())
		if err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("PackZip = %v, want an error that says %q", err, c.says)
		}
	}
}

func TestReadStopsAtItsLimit(t *testing.T) {
	t.Parallel()
	archive := zipOf(t, file{name: "demo.exe", data: make([]byte, 11)})
	r, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := read(r.File[0], 10); err == nil || !strings.Contains(err.Error(), "larger than 10 bytes") {
		t.Errorf("read = %v, want the limit", err)
	}
}

// What it costs when this fails: the check passes a program that Windows shows without our details or icon.
func TestCheckZipRefusesDetailsAndAnIconThatAreNotThere(t *testing.T) {
	t.Parallel()
	release := onePart()
	own, err := detailsOf(release.Plate, release.Plate.Parts[0], release.Version)
	if err != nil {
		t.Fatal(err)
	}
	german := version.Info{FileVersion: own.numbers, ProductVersion: own.numbers}
	if err := german.Set(0x407, version.FileDescription, "Other"); err != nil {
		t.Fatal(err)
	}
	for says, change := range map[string]func(*winres.ResourceSet){
		"2 sets of version details": func(set *winres.ResourceSet) {
			put(t, set, winres.RT_VERSION, winres.ID(2), language, german.Bytes())
		},
		"not in English": func(set *winres.ResourceSet) {
			put(t, set, winres.RT_VERSION, winres.ID(1), language, german.Bytes())
		},
		"it has no icon": func(set *winres.ResourceSet) {
			put(t, set, winres.RT_GROUP_ICON, iconName, 0, nil)
		},
		"its icon is damaged": func(set *winres.ResourceSet) {
			put(t, set, winres.RT_GROUP_ICON, iconName, 0, []byte{0, 0, 1, 0})
		},
	} {
		if err := check(changed(t, change), release); err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("CheckZip = %v, want an error that says %q", err, says)
		}
	}
}

// What it costs when this fails: a folder named like the program is taken for it.
func TestPackZipRefusesAFolderInAProgramsPlace(t *testing.T) {
	t.Parallel()
	archive := zipOf(t, file{name: "demo.exe/", mode: fs.ModeDir | 0o755})
	err := PackZip(io.Discard, bytes.NewReader(archive), int64(len(archive)), onePart())
	if err == nil || !strings.Contains(err.Error(), `"demo.exe/" is not a regular file`) {
		t.Errorf("PackZip = %v, want a refusal of the folder", err)
	}
}

// What it costs when this fails: the check passes a program that shows another icon to a Windows in
// another language.
func TestCheckZipRefusesAnIconInASecondLanguage(t *testing.T) {
	t.Parallel()
	for says, change := range map[string]func(*winres.ResourceSet){
		"its icon is there in more than one language": func(set *winres.ResourceSet) {
			put(t, set, winres.RT_GROUP_ICON, iconName, 0x407, set.Get(winres.RT_GROUP_ICON, iconName, 0))
		},
		"an image of its icon is there in more than one language": func(set *winres.ResourceSet) {
			id := images(set.Get(winres.RT_GROUP_ICON, iconName, 0))[0]
			put(t, set, winres.RT_ICON, id, 0x407, set.Get(winres.RT_ICON, id, 0))
		},
	} {
		if err := check(changed(t, change), onePart()); err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("CheckZip = %v, want an error that says %q", err, says)
		}
	}
}

// What it costs when this fails: entries that share their bytes make packing a small archive fill a disk.
func TestPackZipRefusesEntriesThatTakeMoreThanTheArchiveHas(t *testing.T) {
	t.Parallel()
	archive := zipOf(t, file{name: "demo.exe", data: []byte("x")})
	// The compressed size stands 20 bytes into an entry of the list at the archive's end.
	at := bytes.Index(archive, []byte("PK\x01\x02"))
	put32(archive, at+20, uint32(len(archive)+1))
	err := PackZip(io.Discard, bytes.NewReader(archive), int64(len(archive)), onePart())
	if err == nil || !strings.Contains(err.Error(), "more bytes than the archive has") {
		t.Errorf("PackZip = %v, want the bound on the entries' bytes", err)
	}
}

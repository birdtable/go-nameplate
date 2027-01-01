// Package winexe gives a finished Windows program its shown name, version details and icon, and reads
// them back. It changes the .exe itself, so a project's build stays as it is.
//
// Built on: the standard library, with debug/pe's header types, and winres, which reads and writes a
// program's resources and tells whether it is signed.
// Adds: bounds on what a program may name before winres reads it, the details each part gets, the
// exchange of the icon a program shows, and the same work on each part's program in a release's zip,
// which is read as something hostile.
// Configured by: the caller, through Release.
package winexe

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"

	"github.com/birdtable/go-nameplate"
)

// Pictures gives the drawing as a PNG of size by size pixels.
type Pictures func(size int) ([]byte, error)

// ErrSigned is a program that carries a signature, which any change would break.
var ErrSigned = errors.New("the program is already signed and is not changed: pack it before any signing")

const (
	language = 0x409
	// iconName is the icon group's name in a program that has none.
	iconName = winres.Name("APPICON")
)

// iconSizes are the sizes Windows asks an icon for. Each is drawn by the caller, so that winres never
// resizes one.
func iconSizes() []int { return []int{16, 24, 32, 48, 64, 256} }

var versionForm = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)([-+][0-9A-Za-z.+-]+)?$`)

// details is what one program says about itself.
type details struct {
	strings map[string]string
	numbers [4]uint16
}

func detailsOf(plate nameplate.Nameplate, part nameplate.Part, release string) (details, error) {
	found := versionForm.FindStringSubmatch(release)
	if found == nil {
		return details{}, fmt.Errorf("version %q is not of the form 1.2.3 or 1.2.3-rc.1", release)
	}
	var numbers [4]uint16
	for i := range 3 {
		n, err := strconv.ParseUint(found[i+1], 10, 16)
		if err != nil {
			return details{}, fmt.Errorf("version %q: Windows holds no number above 65535", release)
		}
		numbers[i] = uint16(n)
	}
	text := strings.TrimPrefix(release, "v")
	values := map[string]string{
		version.FileDescription:  part.Title,
		version.ProductName:      plate.Parts[0].Title,
		version.FileVersion:      text,
		version.ProductVersion:   text,
		version.InternalName:     part.Name,
		version.OriginalFilename: part.Name + ".exe",
		version.CompanyName:      plate.Windows.Company,
		version.LegalCopyright:   plate.Windows.Copyright,
	}
	for key, value := range values {
		if value == "" {
			delete(values, key)
		}
	}
	return details{strings: values, numbers: numbers}, nil
}

// load reads the resources a program holds. The bytes are hostile: preflight bounds them first, and a
// panic in the reader is an error.
func load(exe []byte) (set *winres.ResourceSet, err error) {
	if err := preflight(exe); err != nil {
		return nil, err
	}
	defer recovered(&err)
	signed, err := winres.IsSignedEXE(bytes.NewReader(exe))
	if err != nil {
		return nil, fmt.Errorf("not a program Windows can run: %w", err)
	}
	if signed {
		return nil, ErrSigned
	}
	set, err = winres.LoadFromEXE(bytes.NewReader(exe))
	if errors.Is(err, winres.ErrNoResources) {
		return &winres.ResourceSet{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("its resources: %w", err)
	}
	return set, nil
}

func recovered(err *error) {
	if r := recover(); r != nil {
		*err = fmt.Errorf("the program is damaged: %v", r)
	}
}

// entry is one resource's place in a set.
type entry struct {
	id   winres.Identifier
	lang uint16
	data []byte
}

func entries(set *winres.ResourceSet, kind winres.Identifier) []entry {
	var all []entry
	set.WalkType(kind, func(id winres.Identifier, lang uint16, data []byte) bool {
		all = append(all, entry{id: id, lang: lang, data: data})
		return true
	})
	return all
}

// images is the ids of the icon images a group names: a header of 6 bytes, then 14 bytes an image,
// its id last.
func images(group []byte) []winres.ID {
	var ids []winres.ID
	for at := 6; at+14 <= len(group); at += 14 {
		ids = append(ids, winres.ID(binary.LittleEndian.Uint16(group[at+12:])))
	}
	return ids
}

// removeShownIcon takes away the icon Windows shows, the first group, and the images no other group
// names. It gives the group's id, for ours to take its place.
func removeShownIcon(set *winres.ResourceSet) (winres.Identifier, error) {
	groups := entries(set, winres.RT_GROUP_ICON)
	if len(groups) == 0 {
		return iconName, nil
	}
	shown := groups[0].id
	// Sets, not lists: hostile groups name millions of images between them.
	gone, kept := map[winres.ID]bool{}, map[winres.ID]bool{}
	for _, group := range groups {
		if group.id != shown {
			for _, id := range images(group.data) {
				kept[id] = true
			}
			continue
		}
		for _, id := range images(group.data) {
			gone[id] = true
		}
		if err := set.Set(winres.RT_GROUP_ICON, group.id, group.lang, nil); err != nil {
			return nil, fmt.Errorf("removing its icon: %w", err)
		}
	}
	for _, image := range entries(set, winres.RT_ICON) {
		id, ok := image.id.(winres.ID)
		if !ok || !gone[id] || kept[id] {
			continue
		}
		if err := set.Set(winres.RT_ICON, id, image.lang, nil); err != nil {
			return nil, fmt.Errorf("removing its icon: %w", err)
		}
	}
	return shown, nil
}

func versionInfo(own details) (version.Info, error) {
	info := version.Info{FileVersion: own.numbers, ProductVersion: own.numbers}
	for key, value := range own.strings {
		if err := info.Set(language, key, value); err != nil {
			return info, fmt.Errorf("%s: %w", key, err)
		}
	}
	return info, nil
}

// stamp gives the program our details and icon. Its other resources stay.
func stamp(exe []byte, own details, icon *winres.Icon) (out []byte, err error) {
	set, err := load(exe)
	if err != nil {
		return nil, err
	}
	defer recovered(&err)
	for _, old := range entries(set, winres.RT_VERSION) {
		if err := set.Set(winres.RT_VERSION, old.id, old.lang, nil); err != nil {
			return nil, fmt.Errorf("removing its version details: %w", err)
		}
	}
	info, err := versionInfo(own)
	if err != nil {
		return nil, err
	}
	set.SetVersionInfo(info)
	id, err := removeShownIcon(set)
	if err != nil {
		return nil, err
	}
	if err := set.SetIcon(id, icon); err != nil {
		return nil, fmt.Errorf("writing its icon: %w", err)
	}
	var written bytes.Buffer
	if err := set.WriteToEXE(&written, bytes.NewReader(exe)); err != nil {
		return nil, fmt.Errorf("writing its resources: %w", err)
	}
	return written.Bytes(), nil
}

// shownIcon is the icon Windows shows for the program, as an .ico file.
func shownIcon(set *winres.ResourceSet) ([]byte, error) {
	groups := entries(set, winres.RT_GROUP_ICON)
	if len(groups) == 0 {
		return nil, errors.New("it has no icon")
	}
	// A group may name one image 65,535 times, and each would be written out again.
	group := groups[0].data
	if len(group) < 6 {
		return nil, errors.New("its icon is damaged")
	}
	if n := int(binary.LittleEndian.Uint16(group[4:])); n != len(iconSizes()) {
		return nil, fmt.Errorf("its icon has %d images, not %d", n, len(iconSizes()))
	}
	// A Windows in another language shows that language's icon, which is not compared here.
	if len(groups) > 1 && groups[1].id == groups[0].id {
		return nil, errors.New("its icon is there in more than one language")
	}
	named := map[winres.Identifier]bool{}
	for _, id := range images(group) {
		named[id] = true
	}
	seen := map[winres.Identifier]bool{}
	for _, image := range entries(set, winres.RT_ICON) {
		if named[image.id] && seen[image.id] {
			return nil, errors.New("an image of its icon is there in more than one language")
		}
		seen[image.id] = true
	}
	icon, err := set.GetIconTranslation(groups[0].id, groups[0].lang)
	if err != nil {
		return nil, fmt.Errorf("its icon: %w", err)
	}
	var file bytes.Buffer
	if err := icon.SaveICO(&file); err != nil {
		return nil, fmt.Errorf("its icon: %w", err)
	}
	return file.Bytes(), nil
}

// verify holds a program to the details and the icon it should carry.
func verify(exe []byte, own details, icon *winres.Icon) (err error) {
	set, err := load(exe)
	if err != nil {
		return err
	}
	defer recovered(&err)
	found := entries(set, winres.RT_VERSION)
	if len(found) != 1 {
		return fmt.Errorf("it has %d sets of version details, not 1", len(found))
	}
	info, err := version.FromBytes(found[0].data)
	if err != nil {
		return fmt.Errorf("its version details: %w", err)
	}
	if info.FileVersion != own.numbers || info.ProductVersion != own.numbers {
		return fmt.Errorf("its version numbers are %v and %v, not %v", info.FileVersion, info.ProductVersion, own.numbers)
	}
	table := info.Table()[language]
	if table == nil {
		return errors.New("its version details are not in English (United States)")
	}
	for _, key := range []string{
		version.FileDescription, version.ProductName, version.FileVersion, version.ProductVersion,
		version.InternalName, version.OriginalFilename, version.CompanyName, version.LegalCopyright,
	} {
		if got, want := (*table)[key], own.strings[key]; got != want {
			return fmt.Errorf("%s is %q, not %q", key, got, want)
		}
	}
	// Another language's table, or an id Windows does not read, shows what was not written.
	want, err := versionInfo(own)
	if err != nil {
		return err
	}
	written := &winres.ResourceSet{}
	written.SetVersionInfo(want)
	if found[0].id != winres.ID(1) || found[0].lang != language ||
		!bytes.Equal(found[0].data, written.Get(winres.RT_VERSION, winres.ID(1), language)) {
		return errors.New("its version details are not the ones written for this release")
	}
	got, err := shownIcon(set)
	if err != nil {
		return err
	}
	ours := &winres.ResourceSet{}
	if err := ours.SetIcon(iconName, icon); err != nil {
		return fmt.Errorf("the drawing's icon: %w", err)
	}
	wantIcon, err := shownIcon(ours)
	if err != nil {
		return err
	}
	if !bytes.Equal(got, wantIcon) {
		return errors.New("its icon is not the drawing's")
	}
	return nil
}

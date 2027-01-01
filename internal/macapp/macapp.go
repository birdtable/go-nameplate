// Package macapp turns the programs of a macOS release into one app, and holds such an app to what it
// was made from.
//
// Built on: the packages archive, plist, icon and machsign.
// Adds: where each file of the app stands.
// Configured by: the caller, through App, and the function that signs.
//
// The main program is the app. Every other program is an app of its own inside it, with its own name,
// identifier and icon, and each has a link at the place where the program was:
//
//	<name>-app/<Title>.app/Contents/Info.plist
//	                                MacOS/<Title>
//	                                Resources/<Title>.icns
//	                                Helpers/<Other>.app/Contents/...
//	<name>  ->  <name>-app/<Title>.app/Contents/MacOS/<Title>
package macapp

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/go-nameplate/internal/archive"
	"github.com/birdtable/go-nameplate/internal/icon"
	"github.com/birdtable/go-nameplate/internal/machsign"
	"github.com/birdtable/go-nameplate/internal/plist"
)

// Part is one program of the release.
type Part struct {
	// Name is the file's name in the archive, Title the name that a person sees.
	Name, Title, Identifier string
}

// App is what the app is made from.
type App struct {
	// Parts are the programs, the main one first.
	Parts []Part
	// Version is three numbers with points between them.
	Version string
}

// File is one file of the app, by its path in the archive.
type File struct {
	Name    string
	Program bool
	Body    []byte
}

// Sign signs the app at that path and every app inside it. It gets all of the app's files, and returns
// them signed, with the seals.
type Sign func(app string, files []File) ([]File, error)

// bundle is where the files of one part's app stand.
type bundle struct {
	part                         Part
	info, program, picture, seal string
}

// folder is where the app lies, beside the release's other files.
func (a App) folder() string { return a.Parts[0].Name + "-app" }

func (a App) path() string { return path.Join(a.folder(), a.Parts[0].Title+".app") }

func (a App) bundles() []bundle {
	all := make([]bundle, 0, len(a.Parts))
	for i, part := range a.Parts {
		contents := path.Join(a.path(), "Contents")
		if i > 0 {
			contents = path.Join(contents, "Helpers", part.Title+".app", "Contents")
		}
		all = append(all, bundle{
			part:    part,
			info:    path.Join(contents, "Info.plist"),
			program: path.Join(contents, "MacOS", part.Title),
			picture: path.Join(contents, "Resources", a.Parts[0].Title+".icns"),
			seal:    path.Join(contents, "_CodeSignature", "CodeResources"),
		})
	}
	return all
}

func (a App) infoOf(b bundle) ([]byte, error) {
	info, err := plist.Of(plist.Info{
		Identifier: b.part.Identifier,
		Title:      b.part.Title,
		Icon:       a.Parts[0].Title,
		Version:    a.Version,
	})
	if err != nil {
		return nil, fmt.Errorf("%s: %w", b.part.Name, err)
	}
	return info, nil
}

// Pack returns the release's entries with each program moved into the app and a link in its place. Every
// other entry stays as it was, in its order. The app's files and the links take the time and the owner of
// the main program.
func Pack(entries []archive.Entry, app App, picture []byte, sign Sign) ([]archive.Entry, error) {
	if len(app.Parts) == 0 {
		return nil, errors.New("there is no part to pack")
	}
	programs, others, err := split(entries, app)
	if err != nil {
		return nil, err
	}
	var files []File
	for _, b := range app.bundles() {
		info, err := app.infoOf(b)
		if err != nil {
			return nil, err
		}
		files = append(files,
			File{Name: b.info, Body: info},
			File{Name: b.program, Program: true, Body: programs[b.part.Name].Body},
			File{Name: b.picture, Body: picture})
	}
	signed, err := sign(app.path(), files)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(signed, func(a, b File) int { return strings.Compare(a.Name, b.Name) })
	main := programs[app.Parts[0].Name]
	packed := others
	for _, file := range signed {
		entry := archive.Entry{Name: file.Name, Kind: archive.File, Mode: 0o644, Time: main.Time, Owner: main.Owner, Body: file.Body}
		if file.Program {
			entry.Mode = 0o755
		}
		packed = append(packed, entry)
	}
	for _, b := range app.bundles() {
		packed = append(packed, archive.Entry{
			Name: b.part.Name, Kind: archive.Link, Mode: 0o777, Time: main.Time, Owner: main.Owner, Target: b.program,
		})
	}
	return packed, nil
}

// split takes the programs out of the release's entries.
func split(entries []archive.Entry, app App) (programs map[string]archive.Entry, others []archive.Entry, err error) {
	programs = map[string]archive.Entry{}
	for _, entry := range entries {
		if within(entry.Name, app.folder()) {
			return nil, nil, fmt.Errorf("the archive has %q already: pack takes what the build tool wrote", entry.Name)
		}
		if !slices.ContainsFunc(app.Parts, func(p Part) bool { return p.Name == entry.Name }) {
			others = append(others, entry)
			continue
		}
		if entry.Kind != archive.File || entry.Mode&0o100 == 0 || !machsign.IsProgram(entry.Body) {
			return nil, nil, fmt.Errorf("%q in the archive is no macOS program that can be run", entry.Name)
		}
		programs[entry.Name] = entry
	}
	for _, part := range app.Parts {
		if _, ok := programs[part.Name]; !ok {
			return nil, nil, fmt.Errorf("the archive has no program %q at its top", part.Name)
		}
	}
	return programs, others, nil
}

func within(name, folder string) bool {
	return name == folder || strings.HasPrefix(name, folder+"/")
}

// Check holds a packed release to what Pack makes of app: each file of it in its place and no other, the
// names, one whole icon in all of them, the links, and signatures that fit what is there. It says all that
// is wrong, and not the first thing alone.
//
// It does not say who packed it, since an ad hoc signature names nobody, and it reads less of a signature
// than a Mac's own codesign does.
func Check(entries []archive.Entry, app App) error {
	if len(app.Parts) == 0 {
		return errors.New("there is no part to check")
	}
	found := map[string]archive.Entry{}
	for _, entry := range entries {
		found[entry.Name] = entry
	}
	bundles := app.bundles()
	known := map[string]bool{}
	var wrong []error
	picture := found[bundles[0].picture].Body
	if err := icon.Check(picture); err != nil {
		wrong = append(wrong, fmt.Errorf("%s: %w", bundles[0].picture, err))
	}
	for _, b := range bundles {
		for _, name := range []string{b.info, b.program, b.picture, b.seal} {
			known[name] = true
		}
		wrong = append(wrong, checkLink(found, b), app.checkBundle(found, b, picture))
	}
	for _, entry := range entries {
		if within(entry.Name, app.folder()) && !known[entry.Name] {
			wrong = append(wrong, fmt.Errorf("%s: it is no part of the app", entry.Name))
		}
	}
	return errors.Join(wrong...)
}

func checkLink(found map[string]archive.Entry, b bundle) error {
	link, ok := found[b.part.Name]
	if !ok || link.Kind != archive.Link || link.Target != b.program {
		return fmt.Errorf("%s: it is no link to %s", b.part.Name, b.program)
	}
	return nil
}

func (a App) checkBundle(found map[string]archive.Entry, b bundle, picture []byte) error {
	for _, name := range []string{b.info, b.program, b.picture, b.seal} {
		if entry, ok := found[name]; !ok || entry.Kind != archive.File {
			return fmt.Errorf("%s: there is no such file", name)
		}
	}
	want, err := a.infoOf(b)
	if err != nil {
		return err
	}
	var wrong []error
	if !bytes.Equal(found[b.info].Body, want) {
		wrong = append(wrong, fmt.Errorf("%s: it is not what the data file and the version %s give", b.info, a.Version))
	}
	if !bytes.Equal(found[b.picture].Body, picture) {
		wrong = append(wrong, fmt.Errorf("%s: it is not the main program's icon", b.picture))
	}
	if found[b.program].Mode&0o111 != 0o111 {
		wrong = append(wrong, fmt.Errorf("%s: not everybody can run it", b.program))
	}
	if err := machsign.Check(found[b.program].Body, machsign.Want{
		Identifier: b.part.Identifier,
		Info:       found[b.info].Body,
		Seal:       found[b.seal].Body,
	}); err != nil {
		wrong = append(wrong, fmt.Errorf("%s: %w", b.program, err))
	}
	sealed, err := plist.Digests(found[b.seal].Body)
	if err != nil {
		wrong = append(wrong, fmt.Errorf("%s: %w", b.seal, err))
	}
	sum := sha256.Sum256(found[b.picture].Body)
	if !slices.ContainsFunc(sealed, func(digest []byte) bool { return bytes.Equal(digest, sum[:]) }) {
		wrong = append(wrong, fmt.Errorf("%s: it changed after the app was signed", b.picture))
	}
	return errors.Join(wrong...)
}

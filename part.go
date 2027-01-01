package nameplate

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Part is one program of a release.
//
// A release lies in one of two forms. In a plain folder the parts lie side by
// side under their Names. In the macOS form the app holds them under their
// Titles, each other part in a bundle of its own:
//
//	<root>/<name>-app/<App>.app/Contents/MacOS/<App>
//	<root>/<name>-app/<App>.app/Contents/Helpers/<Title>.app/Contents/MacOS/<Title>
//	<root>/<name>, a link for each part
//
// <App> is the main part's Title, and that is how the main part is known. So
// renaming the app is not supported: the other parts are then not found, and
// the links break.
type Part struct {
	// Name is the name as it is typed, and the file's in a plain folder.
	Name string `json:"name"`
	// Title is the name as a person is shown it, and the file's in the app.
	Title string `json:"title"`
	// Identifier is the part's own identifier, such as com.example.program. It
	// does not change after the first release: a system keeps a person's
	// answers under it.
	Identifier string `json:"identifier"`
}

const (
	appSuffix     = ".app"
	exeSuffix     = ".exe"
	releaseSuffix = "-app"
)

// Beside gives p's file in the release that path is a program of; a program
// gives the path that os.Executable returns. It follows the links of path, and
// the folder it arrives in decides the form: inside <X>.app/Contents/MacOS the
// parts have their Titles, also when that app lies in an outer app's Helpers,
// and in any other folder they have their Names. It does not decide by the
// system, or by which files are there.
//
// A part that is not there is an error that matches [fs.ErrNotExist]. After an
// update the file is the one that lies there now, which can be of a newer
// release than the caller.
func (p Part) Beside(path string) (string, error) {
	real, err := p.resolve(path)
	if err != nil {
		return "", err
	}
	dir := filepath.Dir(real)
	var file string
	app, inApp := outerApp(dir)
	switch {
	case !inApp:
		file = filepath.Join(dir, p.Name+exeOf(real))
	case filepath.Base(app) == p.Title+appSuffix:
		file = filepath.Join(app, "Contents", "MacOS", p.Title)
	default:
		file = filepath.Join(app, "Contents", "Helpers", p.Title+appSuffix, "Contents", "MacOS", p.Title)
	}
	info, err := os.Stat(file)
	if err != nil {
		return "", fmt.Errorf("nameplate: the part %s: %w", p.Name, err)
	}
	if info.IsDir() {
		return "", fmt.Errorf("nameplate: the part %s: %s is a folder: %w", p.Name, file, fs.ErrNotExist)
	}
	return file, nil
}

// Typed gives the file or link that has p's typed name in the release that path
// is a program of: in a plain folder the file itself, and in the macOS form the
// link in <root>, which is not followed. It is for the way back to an older
// release, which puts its plain program where this one has a link.
//
// No such file or link is an error that matches [fs.ErrNotExist]. So is an app
// that does not lie in a folder whose name ends in "-app"; which name stands
// before that is not checked.
func (p Part) Typed(path string) (string, error) {
	real, err := p.resolve(path)
	if err != nil {
		return "", err
	}
	dir := filepath.Dir(real)
	file := filepath.Join(dir, p.Name+exeOf(real))
	if app, inApp := outerApp(dir); inApp {
		release := filepath.Dir(app)
		if !strings.HasSuffix(release, releaseSuffix) {
			return "", fmt.Errorf("nameplate: the part %s: %s does not lie in a folder <name>-app: %w", p.Name, app, fs.ErrNotExist)
		}
		file = filepath.Join(filepath.Dir(release), p.Name)
	}
	info, err := os.Lstat(file)
	if err != nil {
		return "", fmt.Errorf("nameplate: the part %s: %w", p.Name, err)
	}
	if info.IsDir() {
		return "", fmt.Errorf("nameplate: the part %s: %s is a folder: %w", p.Name, file, fs.ErrNotExist)
	}
	return file, nil
}

// Named reports whether name, a path or a process's argv[0], ends in either of
// p's names. Case does not count on macOS and Windows, and on Windows a final
// ".exe" does not count. Linux cuts the name in its process table at 15 bytes,
// so give argv[0] there.
//
// It is for finding and showing candidates. It is no ground for ending or
// signalling a process, or for trusting one: any program can have the name.
func (p Part) Named(name string) bool {
	if name == "" {
		return false
	}
	base := filepath.Base(name)
	if dropsExe {
		base = base[:len(base)-len(exeOf(base))]
	}
	same := func(of string) bool { return base == of || foldsCase && strings.EqualFold(base, of) }
	return base != "" && (same(p.Name) || same(p.Title))
}

// resolve refuses a part whose names are no file names, and follows the links
// of path.
func (p Part) resolve(path string) (string, error) {
	if err := p.check(); err != nil {
		return "", fmt.Errorf("nameplate: %w", err)
	}
	if path == "" {
		return "", errors.New("nameplate: the path of the program is empty")
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", fmt.Errorf("nameplate: follow the links: %w", err)
	}
	real, err = filepath.Abs(real)
	if err != nil {
		return "", fmt.Errorf("nameplate: %w", err)
	}
	return real, nil
}

// exeOf is the ".exe" a file's name ends in, as it is written there, or "".
func exeOf(file string) string {
	if ext := filepath.Ext(file); strings.EqualFold(ext, exeSuffix) {
		return ext
	}
	return ""
}

// bundleOf gives the app whose Contents/MacOS dir is.
func bundleOf(dir string) (string, bool) {
	contents := filepath.Dir(dir)
	app := filepath.Dir(contents)
	ok := filepath.Base(dir) == "MacOS" && filepath.Base(contents) == "Contents" && strings.HasSuffix(app, appSuffix)
	return app, ok
}

// outerApp gives the release's app for a program's folder: the app that holds
// the folder, or the one in whose Helpers that app lies.
func outerApp(dir string) (string, bool) {
	app, ok := bundleOf(dir)
	if !ok {
		return "", false
	}
	helpers := filepath.Dir(app)
	contents := filepath.Dir(helpers)
	outer := filepath.Dir(contents)
	if filepath.Base(helpers) == "Helpers" && filepath.Base(contents) == "Contents" && strings.HasSuffix(outer, appSuffix) {
		return outer, true
	}
	return app, true
}

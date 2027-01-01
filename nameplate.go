package nameplate

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Nameplate is how a program is shown: the parts of its release, one drawing,
// and what a Linux desktop says about it. A project keeps it in a file named
// nameplate.json, which its build reads and its programs embed and hand to
// [Parse].
type Nameplate struct {
	// Parts are the programs of a release, the main one first. The app has no
	// name of its own: it is shown by the main part's Title.
	Parts []Part `json:"parts"`
	// Drawing is the path of the one drawing, with forward slashes, from the
	// folder that holds the data file.
	Drawing string `json:"drawing"`
	// Linux is what only a Linux desktop shows.
	Linux Linux `json:"linux"`
	// Windows is what only Windows shows.
	Windows Windows `json:"windows"`
}

// Linux is what a Linux desktop shows about a program beside its name and icon.
type Linux struct {
	// Comment is one line that says what the program is for.
	Comment string `json:"comment"`
	// Categories are the desktop menu's categories, such as Utility.
	Categories []string `json:"categories"`
}

// Windows is what Windows shows about a program beside its name and icon. Each field may be left out.
type Windows struct {
	// Company is who makes the program.
	Company string `json:"company"`
	// Copyright is the copyright line.
	Copyright string `json:"copyright"`
	// Picture asks for the drawing as a file beside each program of a Windows zip, <Name>.ico. The
	// package notify shows it in a notification.
	Picture bool `json:"picture"`
}

// maxTitle is the longest Title in bytes: with ".app" behind it, it is still a
// file name everywhere.
const maxTitle = 200

var (
	typedName  = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*$`)
	identifier = regexp.MustCompile(`^[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)+$`)
	category   = regexp.MustCompile(`^[A-Za-z0-9-]+$`)
	// reserved is a name Windows keeps for a device, with any ending.
	reserved = regexp.MustCompile(`(?i)^(con|prn|aux|nul|conin\$|conout\$|com[1-9¹²³]|lpt[1-9¹²³]) *(\.|$)`)
)

// Parse reads the content of a nameplate.json.
//
// It refuses a field it does not know, anything after the one object, a list
// with no part, a part without a name, a title or an identifier, a name or a
// title that cannot be a file's, two parts that share one of the three (case
// does not count), a drawing that is not a relative path inside the folder, and
// a comment or a category that would break a desktop entry.
func Parse(data []byte) (Nameplate, error) {
	var plate Nameplate
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&plate); err != nil {
		return Nameplate{}, fmt.Errorf("nameplate: %w", err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return Nameplate{}, errors.New("nameplate: there is more after the data's one object")
	}
	if err := plate.check(); err != nil {
		return Nameplate{}, fmt.Errorf("nameplate: %w", err)
	}
	return plate, nil
}

func (n Nameplate) check() error {
	if len(n.Parts) == 0 {
		return errors.New("parts: there is none")
	}
	seen := map[string]bool{}
	for i, part := range n.Parts {
		if err := part.check(); err != nil {
			return fmt.Errorf("parts[%d]: %w", i, err)
		}
		if !identifier.MatchString(part.Identifier) {
			return fmt.Errorf("parts[%d]: identifier %q is not of the form com.example.program", i, part.Identifier)
		}
		for _, key := range []string{"name " + part.Name, "title " + part.Title, "identifier " + part.Identifier} {
			if seen[strings.ToLower(key)] {
				return fmt.Errorf("parts[%d]: another part has the %s", i, key)
			}
			seen[strings.ToLower(key)] = true
		}
	}
	if n.Drawing == "." || !fs.ValidPath(n.Drawing) || strings.ContainsAny(n.Drawing, `\:`) {
		return fmt.Errorf("drawing: %q is not a relative path with forward slashes inside the folder", n.Drawing)
	}
	if err := n.Windows.check(); err != nil {
		return err
	}
	return n.Linux.check()
}

func (l Linux) check() error {
	if !utf8.ValidString(l.Comment) || strings.ContainsFunc(l.Comment, unicode.IsControl) {
		return errors.New("linux.comment: it is not one line of text")
	}
	for _, c := range l.Categories {
		if !category.MatchString(c) {
			return fmt.Errorf("linux.categories: %q is not a category's name", c)
		}
	}
	return nil
}

// maxLine is the longest company or copyright line in bytes.
const maxLine = 256

func (w Windows) check() error {
	for _, line := range []struct{ field, text string }{{"company", w.Company}, {"copyright", w.Copyright}} {
		if len(line.text) > maxLine || !utf8.ValidString(line.text) || strings.ContainsFunc(line.text, unicode.IsControl) {
			return fmt.Errorf("windows.%s: it is not one line of text of at most %d bytes", line.field, maxLine)
		}
	}
	return nil
}

// check refuses a part whose names could not be a file's: each becomes one
// element of a path.
func (p Part) check() error {
	if !typedName.MatchString(p.Name) || !typeable(p.Name) {
		return fmt.Errorf("name %q is not a name to type: letters, digits, '.', '_' and '-', not first '.' or '-', not last '.' or \".exe\", and not a name Windows reserves", p.Name)
	}
	if !fileName(p.Title) {
		return fmt.Errorf("title %q cannot be a file's name", p.Title)
	}
	return nil
}

// typeable refuses what typedName lets through and a system reads as another
// name: Windows drops a final ".", and a final ".exe" is no part of the name.
func typeable(s string) bool {
	return len(s) <= maxTitle && !strings.HasSuffix(s, ".") &&
		!strings.HasSuffix(strings.ToLower(s), exeSuffix) && !reserved.MatchString(s)
}

func fileName(s string) bool {
	return s != "" && len(s) <= maxTitle && utf8.ValidString(s) &&
		strings.TrimSpace(s) == s && !strings.HasPrefix(s, ".") && !strings.HasSuffix(s, ".") &&
		!strings.ContainsAny(s, `/\:*?"<>|`) && !strings.ContainsFunc(s, unicode.IsControl) && !reserved.MatchString(s)
}

// Package plist writes the Info.plist of one app bundle, and reads the digests in a bundle's seal.
//
// Built on: encoding/xml.
// Adds: the keys a bundle here has, in one fixed order.
// Configured by: the caller, through Info.
package plist

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Info is what differs from one bundle to the next.
type Info struct {
	Identifier string
	// Title is the name a person sees, and the name of the program file.
	Title string
	// Icon is the .icns file's name without its ending.
	Icon string
	// Version is three numbers with points between them.
	Version string
}

const head = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
`

// LSUIElement keeps a command out of the Dock and the menu bar.
const tail = `	<key>LSUIElement</key>
	<true/>
</dict>
</plist>
`

// Of returns the Info.plist. The same Info gives the same bytes.
func Of(info Info) ([]byte, error) {
	var b bytes.Buffer
	b.WriteString(head)
	for _, pair := range [][2]string{
		{"CFBundleDisplayName", info.Title},
		{"CFBundleExecutable", info.Title},
		{"CFBundleIconFile", info.Icon},
		{"CFBundleIdentifier", info.Identifier},
		{"CFBundleInfoDictionaryVersion", "6.0"},
		{"CFBundleName", info.Title},
		{"CFBundlePackageType", "APPL"},
		{"CFBundleShortVersionString", info.Version},
		{"CFBundleVersion", info.Version},
	} {
		if pair[1] == "" {
			return nil, fmt.Errorf("the Info.plist needs a value for %s", pair[0])
		}
		b.WriteString("\t<key>" + pair[0] + "</key>\n\t<string>")
		if err := xml.EscapeText(&b, []byte(pair[1])); err != nil {
			return nil, fmt.Errorf("the Info.plist's %s: %w", pair[0], err)
		}
		b.WriteString("</string>\n")
	}
	b.WriteString(tail)
	return b.Bytes(), nil
}

// Digests returns every data value of a property list. In a bundle's seal, the CodeResources file,
// those are the digests of the files that it holds.
func Digests(list []byte) ([][]byte, error) {
	from := xml.NewDecoder(bytes.NewReader(list))
	var found [][]byte
	for {
		token, err := from.Token()
		if errors.Is(err, io.EOF) {
			return found, nil
		}
		if err != nil {
			return nil, fmt.Errorf("no property list: %w", err)
		}
		start, ok := token.(xml.StartElement)
		if !ok || start.Name.Local != "data" {
			continue
		}
		var text string
		if err := from.DecodeElement(&text, &start); err != nil {
			return nil, fmt.Errorf("no property list: %w", err)
		}
		digest, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(text), ""))
		if err != nil {
			return nil, fmt.Errorf("a data value is no base64: %w", err)
		}
		found = append(found, digest)
	}
}

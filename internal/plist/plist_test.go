package plist_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/birdtable/go-nameplate/internal/plist"
)

func info() plist.Info {
	return plist.Info{Identifier: "example.demo", Title: "Demo & <Co>", Icon: "Demo", Version: "1.2.3"}
}

// Each key has its value, and a name's signs are text and never markup.
func TestOfWritesEachKeyWithItsValue(t *testing.T) {
	t.Parallel()
	got, err := plist.Of(info())
	if err != nil {
		t.Fatal(err)
	}
	for key, value := range map[string]string{
		"CFBundleDisplayName":        "Demo &amp; &lt;Co&gt;",
		"CFBundleExecutable":         "Demo &amp; &lt;Co&gt;",
		"CFBundleName":               "Demo &amp; &lt;Co&gt;",
		"CFBundleIconFile":           "Demo",
		"CFBundleIdentifier":         "example.demo",
		"CFBundlePackageType":        "APPL",
		"CFBundleShortVersionString": "1.2.3",
		"CFBundleVersion":            "1.2.3",
	} {
		if !bytes.Contains(got, []byte("\t<key>"+key+"</key>\n\t<string>"+value+"</string>\n")) {
			t.Errorf("%s is not %q in\n%s", key, value, got)
		}
	}
	if digests, err := plist.Digests(got); err != nil || len(digests) != 0 {
		t.Errorf("read back: %d digests, %v", len(digests), err)
	}
}

// What it costs when this fails: an app without a name or an identifier, which macOS takes for another one.
func TestOfRefusesAnEmptyValue(t *testing.T) {
	t.Parallel()
	for name, drop := range map[string]func(*plist.Info){
		"CFBundleIdentifier":         func(i *plist.Info) { i.Identifier = "" },
		"CFBundleDisplayName":        func(i *plist.Info) { i.Title = "" },
		"CFBundleIconFile":           func(i *plist.Info) { i.Icon = "" },
		"CFBundleShortVersionString": func(i *plist.Info) { i.Version = "" },
	} {
		without := info()
		drop(&without)
		if _, err := plist.Of(without); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("without %s: %v", name, err)
		}
	}
}

// A seal's digests come back, with the line breaks that Apple's tools put into them, and a broken seal
// is an error.
func TestDigestsReadsASeal(t *testing.T) {
	t.Parallel()
	got, err := plist.Digests([]byte("<plist><dict><key>a</key><data>\n\taGVs\n\tbG8=\n\t</data><key>b</key><data>eA==</data></dict></plist>"))
	if err != nil || len(got) != 2 || string(got[0]) != "hello" || string(got[1]) != "x" {
		t.Errorf("got %q, %v", got, err)
	}
	for name, seal := range map[string]string{
		"no base64": "<plist><data>!</data></plist>",
		"cut short": "<plist><data>eA==",
		"no end":    "<plist><dict>",
	} {
		if _, err := plist.Digests([]byte(seal)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

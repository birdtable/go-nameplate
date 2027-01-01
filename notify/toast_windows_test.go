package notify

import (
	"encoding/xml"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/go-ole/go-ole"
)

// read returns the elements of a message, each with its attributes, and the text in each text element.
func read(t *testing.T, message string) (elements, texts []string) {
	t.Helper()
	in := xml.NewDecoder(strings.NewReader(message))
	for {
		token, err := in.Token()
		if errors.Is(err, io.EOF) {
			return elements, texts
		}
		if err != nil {
			t.Fatalf("%v in %s", err, message)
		}
		switch token := token.(type) {
		case xml.StartElement:
			element := token.Name.Local
			for _, a := range token.Attr {
				element += " " + a.Name.Local + "=" + a.Value
			}
			elements = append(elements, element)
			if element == "text" {
				texts = append(texts, "")
			}
		case xml.CharData:
			if len(texts) == 0 {
				t.Fatalf("%q stands outside the texts in %s", token, message)
			}
			texts[len(texts)-1] += string(token)
		case xml.EndElement:
		default:
			t.Errorf("%T in %s", token, message)
		}
	}
}

// What it costs when this fails: whoever writes the text puts a button, a link or a picture into the message.
func TestTheMessageHoldsTwoTextsAndNothingElse(t *testing.T) {
	t.Parallel()
	want := []string{"toast", "visual", "binding template=ToastGeneric", "text", "text"}
	for _, s := range []string{
		"", "plain", " two\nlines ",
		`</text></binding></visual><actions><action content="Go" arguments="https://example.com"/></actions>`,
		`]]><image src="https://example.com/a.png"/>`, `<!-- -->`, `<?xml version="1.0"?>`, `&amp; &#60; " '`,
		"\U0001F600 é 漢 \uFFFD",
	} {
		message := content(s, s+"!")
		elements, texts := read(t, message)
		if !slices.Equal(elements, want) {
			t.Errorf("%q: the elements are %q, want %q", s, elements, want)
		}
		if !slices.Equal(texts, []string{s, s + "!"}) {
			t.Errorf("%q: the texts are %q", s, texts)
		}
		// An emoji has more UTF-16 units than go-ole counts, so that Windows would read the message cut short.
		if i := strings.IndexFunc(message, func(r rune) bool { return r > 0x7E }); i >= 0 {
			t.Errorf("%q: the message is not ASCII alone at %d: %s", s, i, message)
		}
	}
}

// What it costs when this fails: Windows looks the text up in the program's resources, and the person reads
// "New notification" in its place.
func TestNoTextIsAReference(t *testing.T) {
	t.Parallel()
	for written, want := range map[string]string{
		"ms-resource:Hello":                "\u200bms-resource:Hello",
		"MS-Resource:Hello":                "\u200bMS-Resource:Hello",
		" ms-resource:Hello":               " \u200bms-resource:Hello",
		"\n\u00a0ms-resource:Hello":        "\n\u00a0\u200bms-resource:Hello",
		"\u200bms-resource:Hello":          "\u200b\u200bms-resource:Hello",
		"\ufeff\u2060ms-resource:Hello":    "\ufeff\u2060\u200bms-resource:Hello",
		"ms-resource:ms-resource:Hello":    "\u200bms-resource:\u200bms-resource:Hello",
		"The ms-resource is a word for it": "The ms-resource is a word for it",
	} {
		if _, texts := read(t, content(written, written)); !slices.Equal(texts, []string{want, want}) {
			t.Errorf("%q: the texts are %q, want %q twice", written, texts, want)
		}
	}
}

// What it costs when this fails: a program tells a person to turn on what is on, or goes on sending to nobody.
func TestWhatWindowsAnswersGivesItsError(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		hr      uintptr
		setting int32
		want    error
		taken   bool
	}{
		{hr: 0, setting: 0, taken: true},
		{hr: 0, setting: 1, want: ErrOff},
		{hr: 0, setting: 2, want: ErrOff},
		{hr: 0, setting: 3, want: ErrOff},
		{hr: 0, setting: 4},
		{hr: 0x80070490, taken: true}, // the sender has sent nothing yet
		{hr: 0x80070005},
		// The upper half of a register is no part of the answer.
		{hr: ^uintptr(0xFFFFFFFF), taken: true},
		{hr: ^uintptr(0xFFFFFFFF) | 0x80070490, taken: true},
		{hr: ^uintptr(0xFFFFFFFF) | 0x80040154, want: ErrNoService},
		{hr: 0x80040154, want: ErrNoService},
	} {
		err := allowed(c.hr, 0, c.setting)
		if (err == nil) != c.taken {
			t.Errorf("0x%08X, setting %d: %v, want it taken: %t", c.hr, c.setting, err, c.taken)
		}
		for _, known := range []error{ErrNotAsked, ErrOff, ErrNoApp, ErrNoService} {
			if got := errors.Is(err, known); got != errors.Is(c.want, known) {
				t.Errorf("0x%08X, setting %d: %v is %q: %t", c.hr, c.setting, err, known, got)
			}
		}
	}
	if err := failed("find a class", ole.NewError(0x80040154)); !errors.Is(err, ErrNoService) {
		t.Errorf("a class that Windows does not have gives %v, want ErrNoService", err)
	}
}

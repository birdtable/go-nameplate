package notify_test

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-nameplate/notify"
	"github.com/godbus/dbus/v5"
)

// What it costs when this fails: a notification comes without its name, its icon or its text, or GNOME takes
// it away at once, as it does with the hint desktop-entry.
func TestSendHandsOverEveryField(t *testing.T) {
	s := start(t, &standIn{can: []string{"body"}})
	t.Setenv(busVariable, s.address)
	if err := notify.Send(t.Context(), demo(), "Copy finished", "All 12 files\nare there."); err != nil {
		t.Fatal(err)
	}
	calls := s.stop()
	if got, want := names(calls), []string{"Hello", "GetCapabilities", "Notify"}; !slices.Equal(got, want) {
		t.Fatalf("the calls are %q, want %q", got, want)
	}
	sent := calls[2]
	for field, want := range map[dbus.HeaderField]any{
		dbus.FieldDestination: "org.freedesktop.Notifications",
		dbus.FieldInterface:   "org.freedesktop.Notifications",
		dbus.FieldPath:        dbus.ObjectPath("/org/freedesktop/Notifications"),
	} {
		if got := sent.Headers[field].Value(); got != want {
			t.Errorf("header %d is %v, want %v", field, got, want)
		}
	}
	want := []any{
		"Demo", uint32(0), "com.example.demo", "Copy finished", "All 12 files\nare there.",
		[]string{}, map[string]dbus.Variant{}, int32(-1),
	}
	if !reflect.DeepEqual(sent.Body, want) {
		t.Errorf("Notify has %#v, want %#v", sent.Body, want)
	}
}

// What it costs when this fails: a text from somebody else is shown as markup, or a person reads "&lt;".
func TestSendEscapesTheTextForAServiceThatReadsMarkup(t *testing.T) {
	s := start(t, &standIn{})
	t.Setenv(busVariable, s.address)
	const (
		written = `<b>1 & 2</b> &amp;`
		escaped = `&lt;b&gt;1 &amp; 2&lt;/b&gt; &amp;amp;`
	)
	// One program, one Send after the other: what the service can show is asked each time.
	for _, c := range []struct {
		can  []string
		text string
	}{
		{[]string{"body", "body-markup"}, escaped},
		{[]string{"body"}, written},
		{[]string{"body-markup"}, escaped},
		{nil, written},
	} {
		s.lock.Lock()
		s.can = c.can
		s.lock.Unlock()
		if err := notify.Send(t.Context(), demo(), written, written); err != nil {
			t.Fatal(err)
		}
		if _, title, text := s.last(t); title != written || text != c.text {
			t.Errorf("with %q: title %q and text %q, want %q and %q", c.can, title, text, written, c.text)
		}
	}
}

// What it costs when this fails: a text reads otherwise than it is, as a file's name whose end seems to be
// another one.
func TestNoCharacterThatTurnsTheDirectionArrives(t *testing.T) {
	s := start(t, &standIn{})
	t.Setenv(busVariable, s.address)
	for _, turn := range []rune{
		0x061C, 0x200E, 0x200F, 0x202A, 0x202B, 0x202C, 0x202D, 0x202E, 0x2066, 0x2067, 0x2068, 0x2069,
	} {
		p := demo()
		p.Title = "D" + string(turn) + "emo"
		written := string(turn) + "a" + string(turn) + "b" + string(turn)
		if err := notify.Send(t.Context(), p, written, written); err != nil {
			t.Fatal(err)
		}
		if name, title, text := s.last(t); name != "Demo" || title != "ab" || text != "ab" {
			t.Errorf("with %U: name %q, title %q and text %q, want Demo, ab and ab", turn, name, title, text)
		}
	}
}

// What it costs when this fails: a title runs over more lines, the bus drops the whole message for a NUL, or
// a script that needs the joiners is broken.
func TestSendCleansTitleAndText(t *testing.T) {
	s := start(t, &standIn{})
	t.Setenv(busVariable, s.address)
	for _, c := range []struct{ written, title, text string }{
		{"a\nb", "a b", "a\nb"},
		{"a\r\nb", "a b", "a\nb"},
		{"a\n\r\n\rb", "a   b", "a\n\n\nb"},
		{"a\rb\vc\fd", "a b c d", "a\nb\nc\nd"},
		{"a\u0085b\u2028c\u2029d", "a b c d", "a\nb\nc\nd"},
		{"a\tb", "a b", "a b"},
		{"a\x00b\x1b[1m\x7f\u009b", "a\uFFFDb\uFFFD[1m\uFFFD\uFFFD", "a\uFFFDb\uFFFD[1m\uFFFD\uFFFD"},
		{"a\xffb\xc3", "a\uFFFDb\uFFFD", "a\uFFFDb\uFFFD"},
		{"a\u200Cb\u200Dc", "a\u200Cb\u200Dc", "a\u200Cb\u200Dc"},
		{"", "", ""},
	} {
		if err := notify.Send(t.Context(), demo(), c.written, c.written); err != nil {
			t.Fatal(err)
		}
		if _, title, text := s.last(t); title != c.title || text != c.text {
			t.Errorf("%q: title %q and text %q, want %q and %q", c.written, title, text, c.title, c.text)
		}
	}
}

// What it costs when this fails: an escape or a character is cut in two, and the desktop shows the text with
// its markup, or not at all.
func TestSendCutsATextBeforeItEscapesIt(t *testing.T) {
	s := start(t, &standIn{can: []string{"body-markup"}})
	t.Setenv(busVariable, s.address)
	for _, c := range []struct{ written, title, text string }{
		{strings.Repeat("<", 150), strings.Repeat("<", 150), strings.Repeat("&lt;", 150)},
		{strings.Repeat("<", 850), strings.Repeat("<", 149) + "…", strings.Repeat("&lt;", 850)},
		{strings.Repeat("<", 851), strings.Repeat("<", 149) + "…", strings.Repeat("&lt;", 849) + "…"},
		{strings.Repeat("é", 2000), strings.Repeat("é", 149) + "…", strings.Repeat("é", 849) + "…"},
	} {
		if err := notify.Send(t.Context(), demo(), c.written, c.written); err != nil {
			t.Fatal(err)
		}
		if _, title, text := s.last(t); title != c.title || text != c.text {
			t.Errorf("%d bytes: title %q and text %q, want %q and %q", len(c.written), title, text, c.title, c.text)
		}
	}
}

// What it costs when this fails: a text goes out unescaped to a service that reads markup.
func TestSendSendsNothingWhenTheServiceDoesNotSayWhatItShows(t *testing.T) {
	const name = "org.freedesktop.DBus.Error.Failed"
	s := start(t, &standIn{refuse: map[string]string{"GetCapabilities": name}})
	t.Setenv(busVariable, s.address)
	err := notify.Send(t.Context(), demo(), "title", "<b>text</b>")
	if answer, ok := errors.AsType[dbus.Error](err); !ok || answer.Name != name || errors.Is(err, notify.ErrNoService) {
		t.Errorf("Send = %v, want the service's own error", err)
	}
	if got := names(s.stop()); slices.Contains(got, "Notify") {
		t.Errorf("the calls are %q, want no Notify", got)
	}
}

func TestSendGivesTheErrorOfARefusedNotification(t *testing.T) {
	const name = "org.freedesktop.Notifications.Error.ExcessNotificationGeneration"
	s := start(t, &standIn{refuse: map[string]string{"Notify": name}})
	t.Setenv(busVariable, s.address)
	err := notify.Send(t.Context(), demo(), "title", "text")
	if answer, ok := errors.AsType[dbus.Error](err); !ok || answer.Name != name || errors.Is(err, notify.ErrNoService) {
		t.Errorf("Send = %v, want the service's own error", err)
	}
}

// What it costs when this fails: a program on a server cannot tell that nobody will ever be told.
func TestSendSaysWhenNothingShowsNotifications(t *testing.T) {
	t.Setenv(busVariable, "unix:path="+filepath.Join(t.TempDir(), "none"))
	if err := notify.Send(t.Context(), demo(), "title", "text"); !errors.Is(err, notify.ErrNoService) {
		t.Errorf("without a bus Send = %v, want ErrNoService", err)
	}
	for _, name := range []string{
		"org.freedesktop.DBus.Error.ServiceUnknown",
		"org.freedesktop.DBus.Error.Spawn.ChildExited",
	} {
		s := start(t, &standIn{refuse: map[string]string{"GetCapabilities": name}})
		t.Setenv(busVariable, s.address)
		if err := notify.Send(t.Context(), demo(), "title", "text"); !errors.Is(err, notify.ErrNoService) {
			t.Errorf("for %s Send = %v, want ErrNoService", name, err)
		}
	}
}

// What it costs when this fails: a service that hangs holds the program for good.
func TestSendEndsWithItsContext(t *testing.T) {
	s := start(t, &standIn{})
	t.Setenv(busVariable, s.address)
	for _, silent := range []string{signIn, "Hello", "GetCapabilities", "Notify"} {
		ctx, stop := context.WithCancel(t.Context())
		s.lock.Lock()
		s.silent, s.hang = silent, stop
		s.lock.Unlock()
		if err := notify.Send(ctx, demo(), "title", "text"); !errors.Is(err, context.Canceled) {
			t.Errorf("with no answer to %s: Send = %v, want the context's error", silent, err)
		}
		stop()
	}
}

// What it costs when this fails: a part made by hand reaches the desktop under a name that Parse refuses.
func TestSendReachesNoBusWithARefusedIdentifier(t *testing.T) {
	s := start(t, &standIn{})
	t.Setenv(busVariable, s.address)
	p := demo()
	p.Identifier = "../demo"
	if err := notify.Send(t.Context(), p, "title", "text"); err == nil {
		t.Error("Send = nil, want a refusal")
	}
	if got := names(s.stop()); len(got) != 0 {
		t.Errorf("the calls are %q, want none", got)
	}
}

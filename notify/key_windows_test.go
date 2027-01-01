package notify

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	nameplate "github.com/birdtable/go-nameplate"
)

// sender is a part of its own for each test, whose key goes when the test ends.
func sender(t *testing.T, identifier string) nameplate.Part {
	t.Helper()
	t.Cleanup(func() {
		if err := forget(identifier); err != nil {
			t.Error(err)
		}
	})
	return nameplate.Part{Identifier: identifier, Title: "Demo"}
}

// known is a sender that is registered.
func known(t *testing.T, identifier string) nameplate.Part {
	t.Helper()
	p := sender(t, identifier)
	if err := Register(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	return p
}

// below writes a key below the one of identifier, which is made when it is not there, without a name.
func below(t *testing.T, identifier string) string {
	t.Helper()
	p := sender(t, identifier+`\below`)
	if err := register(t.Context(), p, p.Title); err != nil {
		t.Fatal(err)
	}
	return p.Identifier
}

// What it costs when this fails: Windows shows nothing, without an error, or a key stays behind for good.
func TestRegisterWritesTheNameAndForgetDeletesTheKey(t *testing.T) {
	t.Parallel()
	if place := senders + "<identifier>, " + shownName; place != `Software\Classes\AppUserModelId\<identifier>, DisplayName` {
		t.Errorf("the name goes to %s, where Windows does not look", place)
	}
	p := known(t, "com.example.register")
	p.Title = "Demo\u202e Two"
	if err := Register(t.Context(), p); err != nil {
		t.Errorf("the second Register = %v", err)
	}
	if name, err := registered(p.Identifier, shownName); err != nil || name != "Demo Two" {
		t.Errorf("the key holds %q, %v, want the cleaned name of the second Register", name, err)
	}
	for range 2 { // the second finds nothing, which is no error
		if err := Forget(p); err != nil {
			t.Errorf("Forget = %v", err)
		}
	}
	if name, err := registered(p.Identifier, shownName); !errors.Is(err, ErrNoApp) {
		t.Errorf("after Forget the key holds %q, %v", name, err)
	}
}

// What it costs when this fails: a notification has no icon, or the one of a file that is gone or lies
// elsewhere, or a program without a picture cannot register at all.
func TestRegisterWritesThePictureBesideTheProgram(t *testing.T) {
	t.Parallel()
	if shownIcon != "IconUri" {
		t.Errorf("the picture goes to %s, where Windows does not look", shownIcon)
	}
	self, err := os.Executable()
	if err == nil {
		self, err = filepath.EvalSymlinks(self) // as Beside gives it, without short names
	}
	if err != nil {
		t.Fatal(err)
	}
	p := sender(t, "com.example.picture")
	p.Name = strings.TrimSuffix(filepath.Base(self), ".exe")
	elsewhere := p
	elsewhere.Name = "x/../" + p.Name
	file := filepath.Join(filepath.Dir(self), p.Name+".ico")
	t.Cleanup(func() {
		if err := os.RemoveAll(file); err != nil {
			t.Error(err)
		}
	})
	for _, c := range []struct {
		name    string
		part    nameplate.Part
		prepare func() error
		want    string
	}{
		{"no picture", p, func() error { return nil }, ""},
		{"a folder in its place", p, func() error { return os.Mkdir(file, 0o700) }, ""},
		{"a picture", p, func() error { return errors.Join(os.Remove(file), os.WriteFile(file, []byte("x"), 0o600)) }, file},
		{"a name that is a path", elsewhere, func() error { return nil }, ""},
		{"a picture again", p, func() error { return nil }, file},
		{"the picture is gone", p, func() error { return os.Remove(file) }, ""},
	} {
		if err := c.prepare(); err != nil {
			t.Fatal(err)
		}
		if err := Register(t.Context(), c.part); err != nil {
			t.Errorf("%s: Register = %v", c.name, err)
		}
		got, err := registered(p.Identifier, shownIcon)
		if got != c.want || (c.want == "") != errors.Is(err, ErrNoApp) {
			t.Errorf("%s: the key names %q, %v, want %q", c.name, got, err, c.want)
		}
	}
}

// What it costs when this fails: another program's notifications stop, and nobody is told.
func TestForgetLeavesEveryOtherKey(t *testing.T) {
	t.Parallel()
	p, neighbour := known(t, "com.example.forget"), known(t, "com.example.forget.other")
	if err := Forget(p); err != nil {
		t.Fatal(err)
	}
	if _, err := registered(neighbour.Identifier, shownName); err != nil {
		t.Errorf("the neighbour's key: %v", err)
	}

	parent := known(t, "com.example.parent")
	child := below(t, parent.Identifier)
	if err := Forget(parent); err == nil {
		t.Error("Forget took a key with another one below it, want an error")
	}
	if _, err := registered(child, shownName); err != nil {
		t.Errorf("the key below: %v", err)
	}
}

// What it costs when this fails: a program believes that somebody was told, where Windows showed nothing.
func TestSendWithoutAKeyGivesErrNoApp(t *testing.T) {
	t.Parallel()
	if err := Send(t.Context(), sender(t, "com.example.nokey"), "title", "text"); !errors.Is(err, ErrNoApp) {
		t.Errorf("Send before Register = %v, want ErrNoApp", err)
	}
	nameless := sender(t, "com.example.nameless")
	below(t, nameless.Identifier)
	if err := Send(t.Context(), nameless, "title", "text"); !errors.Is(err, ErrNoApp) {
		t.Errorf("Send with a key that has no name = %v, want ErrNoApp", err)
	}
	empty := sender(t, "com.example.empty")
	if err := register(t.Context(), empty, ""); err != nil {
		t.Fatal(err)
	}
	if err := Send(t.Context(), empty, "title", "text"); !errors.Is(err, ErrNoApp) {
		t.Errorf("Send with a key whose name is empty = %v, want ErrNoApp", err)
	}
}

// What it costs when this fails: the first notification of every program is an error, or a long one is. This
// shows that Windows took them, not that it showed them.
func TestWindowsTakesTheFirstNotificationAndTheLongest(t *testing.T) {
	t.Parallel()
	p := known(t, "com.example.first")
	if err := Send(t.Context(), p, "Copy finished", "All 12 files\nare there."); err != nil {
		t.Errorf("the first Send = %v", err)
	}
	if err := Send(t.Context(), p, strings.Repeat("\U0001F600", 200), strings.Repeat("\U0001F600", 900)); err != nil {
		t.Errorf("Send of the longest title and text = %v", err)
	}
}

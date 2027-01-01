package notify

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	nameplate "github.com/birdtable/go-nameplate"
	"github.com/ebitengine/purego/objc"
)

// What it costs when this fails: macOS ends the whole program, because it asked for a notification center
// without an app. The test's own program is such a one.
func TestOutsideItsAppEveryCallGivesErrNoApp(t *testing.T) {
	t.Parallel()
	p := nameplate.Part{Name: "demo", Title: "Demo", Identifier: "com.example.demo"}
	if err := Register(t.Context(), p); !errors.Is(err, ErrNoApp) {
		t.Errorf("Register = %v, want ErrNoApp", err)
	}
	if err := Send(t.Context(), p, "title", "text"); !errors.Is(err, ErrNoApp) {
		t.Errorf("Send = %v, want ErrNoApp", err)
	}
	if err := Forget(p); err != nil {
		t.Errorf("Forget = %v, want none", err)
	}
}

// What it costs when this fails: a program asks or sends under another part's name, or macOS ends it.
func TestOnlyTheRunningPartIsTaken(t *testing.T) {
	t.Parallel()
	const want = "com.example.demo"
	if err := runs(want, want); err != nil {
		t.Errorf("the running part: %v", err)
	}
	for name, own := range map[string]string{
		"another part of the release": "com.example.demo.engine",
		"an app without a name":       "",
	} {
		if err := runs(own, want); !errors.Is(err, ErrNoApp) {
			t.Errorf("%s: %v, want ErrNoApp", name, err)
		}
	}
}

// What it costs when this fails: whoever sets the environment of a program has it put another app on the
// system's list, or ask in that one's name.
func TestAnAppThatDoesNotHoldTheProgramIsNotTaken(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	for _, app := range []string{"Demo.app", "Other.app"} {
		if err := os.MkdirAll(filepath.Join(folder, app, "Contents", "MacOS"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	program := filepath.Join(folder, "Demo.app", "Contents", "MacOS", "Demo")
	if err := os.WriteFile(program, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	programs, contents := filepath.Join(folder, "Programs.app"), filepath.Join(folder, "Contents.app")
	linked := filepath.Join(folder, "Other.app", "Contents", "MacOS", "Demo")
	for _, app := range []string{filepath.Join(programs, "Contents"), contents} {
		if err := os.MkdirAll(app, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for at, to := range map[string]string{
		link: folder,
		filepath.Join(programs, "Contents", "MacOS"): filepath.Dir(program),
		filepath.Join(contents, "Contents"):          filepath.Join(folder, "Demo.app", "Contents"),
		linked:                                       program,
	} {
		if err := os.Symlink(to, at); err != nil {
			t.Fatal(err)
		}
	}
	for name, c := range map[string]struct {
		app, program string
		good         bool
	}{
		"in its app":                {filepath.Join(folder, "Demo.app"), program, true},
		"its app was moved away":    {"/gone/Demo.app", "/gone/Demo.app/Contents/MacOS/Demo", true},
		"its app through a link":    {filepath.Join(link, "Demo.app"), program, true},
		"another app":               {filepath.Join(folder, "Other.app"), program, false},
		"an app that is not there":  {filepath.Join(folder, "None.app"), program, false},
		"a program outside any app": {folder, filepath.Join(folder, "demo"), false},
		"its programs are a link":   {programs, program, false},
		"its contents are a link":   {contents, program, false},
		"started through that link": {programs, filepath.Join(programs, "Contents", "MacOS", "Demo"), false},
		"its program is a link":     {filepath.Join(folder, "Other.app"), linked, false},
		"a folder that is no app":   {"/opt/demo", "/opt/demo/Contents/MacOS/Demo", false},
	} {
		if got := holds(c.app, c.program); got != c.good {
			t.Errorf("%s: taken is %t, want %t", name, got, c.good)
		}
	}
}

// What it costs when this fails: the program reaches the notification center all the same, and macOS refuses
// it for as long as it runs, with nothing that says why.
func TestAnAppThatMacOSDoesNotListGivesAnError(t *testing.T) {
	t.Parallel()
	err := inPool(func() error {
		none := str("file://" + t.TempDir() + "/None.app")
		return list(objc.ID(objc.GetClass("NSURL")).Send(objc.RegisterName("URLWithString:"), none))
	})
	if err == nil {
		t.Error("an app that is not there is taken on the list")
	}
	for _, known := range []error{ErrNotAsked, ErrOff, ErrNoApp, ErrNoService} {
		if errors.Is(err, known) {
			t.Errorf("%v, want an error of its own", err)
		}
	}
}

// What it costs when this fails: somebody else's text is read as a format, and shows or reaches what the
// program never handed over.
func TestTitleAndTextAreValuesAndNoFormat(t *testing.T) {
	t.Parallel()
	const written = "%@ %n %s 100% é 🙂"
	err := inPool(func() error {
		c := content(message{title: written, text: written})
		if got := goString(c.Send(objc.RegisterName("title"))); got != written {
			t.Errorf("the title is %q, want %q", got, written)
		}
		if got, want := goString(c.Send(objc.RegisterName("body"))), "%%@ %%n %%s 100%% é 🙂"; got != want {
			t.Errorf("the text is %q, want %q", got, want)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// What it costs when this fails: a program takes "nobody was asked yet" for a No, and never asks again.
func TestARefusalThatNobodyGaveIsErrNotAsked(t *testing.T) {
	t.Parallel()
	refused := answer{domain: errorDomain, code: errorNotAllowed}
	for name, c := range map[string]struct {
		answer answer
		status int
		want   error
	}{
		"refused before anybody was asked":   {refused, statusNotAsked, ErrNotAsked},
		"no answer and nobody asked":         {answer{}, statusNotAsked, ErrNotAsked},
		"refused, and turned off":            {refused, statusDenied, ErrOff},
		"a No":                               {answer{}, statusDenied, ErrOff},
		"another error, and nobody asked":    {answer{domain: errorDomain, code: 1401}, statusNotAsked, nil},
		"another error, and turned off":      {answer{domain: "NSCocoaErrorDomain", code: 1}, statusDenied, nil},
		"refused, though the status says on": {refused, 2, nil},
	} {
		err := refusal(c.answer, c.status)
		if err == nil || c.want != nil && !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
		if c.want == nil && (errors.Is(err, ErrNotAsked) || errors.Is(err, ErrOff)) {
			t.Errorf("%s: %v, want an error of its own", name, err)
		}
	}
}

func TestAnErrorOfMacOSIsReadByDomainAndCode(t *testing.T) {
	t.Parallel()
	err := inPool(func() error {
		made := objc.ID(objc.GetClass("NSError")).Send(objc.RegisterName("errorWithDomain:code:userInfo:"),
			str(errorDomain), errorNotAllowed, objc.ID(0))
		if got, want := read(false, made), (answer{domain: errorDomain, code: errorNotAllowed}); got != want {
			t.Errorf("read = %+v, want %+v", got, want)
		}
		if got := read(true, 0); got != (answer{granted: true}) {
			t.Errorf("read without an error = %+v, want granted alone", got)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// What it costs when this fails: a question that nobody answers holds the program for ever.
func TestTheWaitForMacOSEndsWithItsContext(t *testing.T) {
	t.Parallel()
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if _, err := wait(ctx, make(chan answer)); !errors.Is(err, context.Canceled) {
		t.Errorf("wait = %v, want the context's error", err)
	}
}

package notify

import (
	"context"
	"errors"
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
func TestOnlyTheRunningPartInItsAppIsTaken(t *testing.T) {
	t.Parallel()
	const want = "com.example.demo"
	for name, c := range map[string]struct {
		path, own string
		good      bool
	}{
		"the part in its app":         {"/Applications/Demo.app", want, true},
		"inside another app":          {"/Applications/Main.app/Contents/Helpers/Demo.app", want, true},
		"started by its typed name":   {"/usr/local/bin", "", false},
		"a name of its own, no app":   {"/usr/local/bin", want, false},
		"an app without a name":       {"/Applications/Demo.app", "", false},
		"another part of the release": {"/Applications/Main.app", "com.example.main", false},
	} {
		err := runs(c.path, c.own, want)
		if c.good && err != nil || !c.good && !errors.Is(err, ErrNoApp) {
			t.Errorf("%s: %v, want it taken: %t", name, err, c.good)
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

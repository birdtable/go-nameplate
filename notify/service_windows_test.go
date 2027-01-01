package notify_test

import (
	"errors"
	"os/exec"
	"strings"
	"testing"

	nameplate "github.com/birdtable/go-nameplate"
	"github.com/birdtable/go-nameplate/notify"
)

// sender is a part of its own for each test, whose key goes when the test ends.
func sender(t *testing.T, identifier string) nameplate.Part {
	t.Helper()
	p := demo()
	p.Identifier = identifier
	t.Cleanup(func() {
		if err := notify.Forget(p); err != nil {
			t.Error(err)
		}
	})
	return p
}

// registered registers a sender.
func registered(t *testing.T, identifier string) nameplate.Part {
	t.Helper()
	p := sender(t, identifier)
	if err := notify.Register(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	return p
}

// says runs Windows' own reg, and returns what it says and whether it did what it was asked.
func says(t *testing.T, reg *exec.Cmd) (string, bool) {
	t.Helper()
	said, err := reg.CombinedOutput()
	if _, ended := errors.AsType[*exec.ExitError](err); err != nil && !ended {
		t.Fatal(err)
	}
	return string(said), err == nil
}

// What it costs when this fails: Windows shows nothing, without an error, or a key stays behind for good.
func TestRegisterWritesTheNameAndForgetDeletesTheKey(t *testing.T) {
	t.Parallel()
	const key = `HKCU\Software\Classes\AppUserModelId\com.example.register`
	p := registered(t, "com.example.register")
	p.Title = "Demo\u202e Two"
	if err := notify.Register(t.Context(), p); err != nil {
		t.Errorf("the second Register = %v", err)
	}
	said, found := says(t, exec.CommandContext(t.Context(), "reg", "query", key, "/v", "DisplayName"))
	if !found || !strings.Contains(said, "REG_SZ    Demo Two\r\n") {
		t.Errorf("the key holds %q, want the cleaned name of the second Register", said)
	}
	for range 2 { // the second finds nothing, which is no error
		if err := notify.Forget(p); err != nil {
			t.Errorf("Forget = %v", err)
		}
	}
	if said, found := says(t, exec.CommandContext(t.Context(), "reg", "query", key)); found {
		t.Errorf("after Forget the key is still there: %q", said)
	}
}

// What it costs when this fails: another program's notifications stop, and nobody is told.
func TestForgetLeavesEveryOtherKey(t *testing.T) {
	t.Parallel()
	const (
		neighbour = `HKCU\Software\Classes\AppUserModelId\com.example.forget.other`
		below     = `HKCU\Software\Classes\AppUserModelId\com.example.parent\below`
	)
	p := registered(t, "com.example.forget")
	registered(t, "com.example.forget.other")
	if err := notify.Forget(p); err != nil {
		t.Fatal(err)
	}
	if said, found := says(t, exec.CommandContext(t.Context(), "reg", "query", neighbour, "/v", "DisplayName")); !found {
		t.Errorf("the neighbour's key is gone: %q", said)
	}

	parent := registered(t, "com.example.parent")
	if said, made := says(t, exec.CommandContext(t.Context(), "reg", "add", below, "/f")); !made {
		t.Fatal(said)
	}
	if err := notify.Forget(parent); err == nil {
		t.Error("Forget took a key with another one below it, want an error")
	}
	if said, found := says(t, exec.CommandContext(t.Context(), "reg", "query", below)); !found {
		t.Errorf("the key below is gone: %q", said)
	}
	if said, gone := says(t, exec.CommandContext(t.Context(), "reg", "delete", below, "/f")); !gone {
		t.Error(said)
	}
}

// What it costs when this fails: a program believes that somebody was told, where Windows showed nothing.
func TestSendWithoutAKeyGivesErrNoApp(t *testing.T) {
	t.Parallel()
	const nameless = `HKCU\Software\Classes\AppUserModelId\com.example.nameless`
	p := sender(t, "com.example.nokey")
	if err := notify.Send(t.Context(), p, "title", "text"); !errors.Is(err, notify.ErrNoApp) {
		t.Errorf("Send before Register = %v, want ErrNoApp", err)
	}
	p = sender(t, "com.example.nameless")
	if said, made := says(t, exec.CommandContext(t.Context(), "reg", "add", nameless, "/f")); !made {
		t.Fatal(said)
	}
	if err := notify.Send(t.Context(), p, "title", "text"); !errors.Is(err, notify.ErrNoApp) {
		t.Errorf("Send with a key that has no name = %v, want ErrNoApp", err)
	}
}

// What it costs when this fails: the first notification of every program is an error, or a long one is. This
// shows that Windows took them, not that it showed them.
func TestWindowsTakesTheFirstNotificationAndTheLongest(t *testing.T) {
	t.Parallel()
	p := registered(t, "com.example.first")
	if err := notify.Send(t.Context(), p, "Copy finished", "All 12 files\nare there."); err != nil {
		t.Errorf("the first Send = %v", err)
	}
	if err := notify.Send(t.Context(), p, strings.Repeat("\U0001F600", 200), strings.Repeat("\U0001F600", 900)); err != nil {
		t.Errorf("Send of the longest title and text = %v", err)
	}
}

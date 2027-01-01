// Package notify shows a notification under the name and the icon of a [nameplate.Part].
//
// [Register] makes the part known to the system, [Send] hands it a title and a text, and [Forget] takes
// back what Register did. This version sends on Linux, to the desktop's own service on the session bus
// (org.freedesktop.Notifications), and on Windows. On every other system Send gives [ErrNoService], and the
// other two calls do nothing.
//
// No error from Send means that the system took the notification, never that a person saw it: a desktop may
// hold it back or file it without a word.
//
// On GNOME a notification can go again at once when GNOME knows the sending program as an app: because it
// has a window open, for example, or because an app's desktop file is called like the part's title. Send
// gives no error then. This is read from GNOME's code, not tried.
//
// On Windows a sender has a key in the registry, under Software\Classes\AppUserModelId of the user who runs
// the program, named by the part's identifier. Register writes it, Forget deletes it, and without it Send
// gives [ErrNoApp] and sends nothing. The icon is the file <Name>.ico beside the part's program, in the
// release that the running program is of. The command nameplate puts it there when nameplate.json asks for
// it, with "picture" under "windows". Without that file the notification has the name alone, and Register
// gives no error. A title or a text that starts with "ms-resource:" is a reference for Windows, so Send puts
// an invisible character, U+200B, before each "ms-resource:" there. After the program's notifications were
// turned off or on, Windows may give Send the old answer for a while. What it makes of a text in braces,
// {name} for example, is not tried.
//
// Title and text may come from somebody else, so Send takes out the characters that turn the direction of
// writing, puts U+FFFD for other control characters and for bytes that are no UTF-8, makes the title one
// line, and cuts a title after 150 characters and a text after 850. A text is shown as it is written, never
// as markup. What stays open to whoever writes it: on GNOME a web address in the text can be clicked, and a
// name can be made to look like another one.
//
// Send starts no program and no shell. The session bus itself may start the desktop's notification service
// when that is not running yet, as it does for every program that sends. Where DBUS_SESSION_BUS_ADDRESS is not
// set and /run/user/<uid> has a bus, the bus library sets that variable in this program's own environment.
//
// Built on: github.com/godbus/dbus/v5, on Linux; github.com/go-ole/go-ole and golang.org/x/sys, on Windows.
// Adds: one call for a notification with a part's name and icon, and the cleaning of its title and text.
// Configured by: the calling program, through its arguments.
package notify

import (
	"context"
	"errors"
	"fmt"
	"regexp"

	nameplate "github.com/birdtable/go-nameplate"
)

// The errors a program can act on. Each call gives them wrapped: ask with [errors.Is]. This version
// gives ErrNotAsked on no system: it is for macOS, which it does not send on yet.
var (
	// ErrNotAsked says that nobody has answered yet whether this program may notify: try again later.
	ErrNotAsked = errors.New("notify: nobody has answered yet whether this program may notify")
	// ErrOff says that a person or an administrator has turned this program's notifications off.
	ErrOff = errors.New("notify: the notifications of this program are turned off")
	// ErrNoApp says that the system does not know the program as an app that notifies: see [Register].
	ErrNoApp = errors.New("notify: the system does not know this program as an app that notifies")
	// ErrNoService says that nothing here shows notifications: a server without a desktop, for example.
	ErrNoService = errors.New("notify: nothing here shows notifications")
)

// The longest title and text, in characters. They are GNOME's own limits.
const (
	longestTitle = 150
	longestText  = 850
)

// identifier is the form that nameplate.Parse holds an identifier to. It stands here again because the
// fields of a Part are open, so one may come from elsewhere than Parse.
var identifier = regexp.MustCompile(`^[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)+$`)

// message is one notification as the system gets it: cleaned and cut, and not yet escaped.
type message struct {
	identifier string
	name       string
	title      string
	text       string
}

// Register makes p known to the system as a sender of notifications: call it before the first [Send]. On
// Windows it writes p's name into the user's registry, and the path of p's picture when that file is there.
// Call it there each time the program starts: an update can move the file. On Linux and macOS it does
// nothing in this version. On macOS a later version is meant to ask the person whether p may notify, so call
// it there at a moment when a person is present, and not when a service starts.
//
// It refuses a part whose identifier is not of the form com.example.program.
func Register(ctx context.Context, p nameplate.Part) error {
	if err := check(p); err != nil {
		return err
	}
	if err := ended(ctx); err != nil {
		return err
	}
	return register(ctx, p, clean(p.Title, longestTitle, ' '))
}

// Send hands the system a notification of p with this title and text. The package's own text says what it
// changes in them. On Linux and Windows p may be any part, not only the one that is running. On macOS a
// later version is expected to send for the running part alone, which is not tried yet.
//
// It waits for the system's answer while ctx allows, so give it one that ends. On Linux ctx does not end
// the dialling of the session bus before that. Windows may still show a notification whose ctx ended while
// Send waited. Send sends nothing for a part whose identifier is not of the form com.example.program.
func Send(ctx context.Context, p nameplate.Part, title, text string) error {
	if err := check(p); err != nil {
		return err
	}
	if err := ended(ctx); err != nil {
		return err
	}
	return send(ctx, message{
		identifier: p.Identifier,
		name:       clean(p.Title, longestTitle, ' '),
		title:      clean(title, longestTitle, ' '),
		text:       clean(text, longestText, '\n'),
	})
}

// Forget takes back what [Register] did for p, and nothing else. On Windows it deletes that one key of the
// registry, and a key that is not there is no error. On Linux there is nothing to take back, nor yet on macOS.
//
// It refuses a part whose identifier is not of the form com.example.program.
func Forget(p nameplate.Part) error {
	if err := check(p); err != nil {
		return err
	}
	return forget(p.Identifier)
}

// check refuses a part whose identifier cannot name it to a system. Every call starts with it.
func check(p nameplate.Part) error {
	if !identifier.MatchString(p.Identifier) {
		return fmt.Errorf("notify: identifier %q is not of the form com.example.program", p.Identifier)
	}
	return nil
}

// ended gives the error of a context that has ended, and nil for one that has not.
func ended(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("notify: %w", err)
	}
	return nil
}

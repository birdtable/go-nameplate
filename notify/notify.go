// Package notify shows a notification under the name and the icon of a [nameplate.Part].
//
// [Register] makes the part known to the system, [Send] hands it a title and a text, and [Forget] takes
// back what Register did. It sends on Linux, to the desktop's own service on the session bus
// (org.freedesktop.Notifications), on macOS and on Windows. On every other system Send gives
// [ErrNoService], and the other two calls do nothing.
//
// No error from Send means that the system took the notification, never that a person saw it: a desktop may
// hold it back or file it without a word. That a notification appears on a screen is tested on no system. A
// notification has no buttons, replies, sounds or pictures, and cannot be taken back.
//
// # Linux
//
// The name is the part's title. The icon is the one that the command nameplate linux writes, so it shows once
// the package is installed. Sending from a sandboxed app, a Flatpak for example, is not tested.
//
// On GNOME a notification can go again at once when GNOME knows the sending program as an app: because it
// has a window open, for example, or because an app's desktop file is called like the part's title. The one
// that nameplate linux writes is called by the identifier. Send gives no error then. GNOME treats the
// notifications of every other program as those of one it does not know, and does not list it in its
// notification settings because of this package. This is read from GNOME's code, not tried.
//
// # macOS
//
// Here the person is asked. Register puts the system's question on the screen, once, and waits for the answer
// while its context allows. Before the question Send gives [ErrNotAsked]. While it is open, and after a No,
// both calls give [ErrOff]: macOS does not tell those two apart. So give Register a context with an end that
// suits a person, and when it ends call Send as usual later on.
//
// Only the part that is running can ask and send, and only as a program in its own app, as nameplate pack
// makes it. For another part, and for a program that was started by its typed name or lies outside an app,
// both calls give [ErrNoApp]. Start a service by the real file inside the app. The app needs a signature,
// which nameplate pack gives it.
//
// macOS refuses a program whose app it does not know yet, without asking anybody, and keeps to that while the
// program runs. So both calls first put the program's own app on the user's list of apps, in the database of
// Launch Services, where it can be missing right after it was installed. That entry stays: Forget does not
// take it back. Of two copies of one app macOS may go by either, which is not tried. Should macOS refuse all
// the same, Register gives ErrNotAsked: nobody was asked, so ask the next time the program starts.
//
// This was tried on hosted Macs with macOS 15 and 26 and an ad hoc signature, not with a Developer ID
// signature and not on a person's own Mac. CI checks that macOS takes the question of a packed app, and the
// errors outside the app, before the question and while it is open. Nobody can answer there, so neither what
// comes after a Yes nor a person's No is tested, nor what an update does to an answer. What was seen is that
// a question nobody had answered was still there after an update with a new ad hoc signature.
//
// # Windows
//
// A sender has a key in the registry, under Software\Classes\AppUserModelId of the user who runs
// the program, named by the part's identifier. Register writes it, Forget deletes it, and without it Send
// gives [ErrNoApp] and sends nothing. The icon is the file <Name>.ico beside the part's program, in the
// release that the running program is of. The command nameplate puts it there when nameplate.json asks for
// it, with "picture" under "windows". Without that file the notification has the name alone, and Register
// gives no error. A title or a text that starts with "ms-resource:" is a reference for Windows, so Send puts
// an invisible character, U+200B, before each "ms-resource:" there. After the program's notifications were
// turned off or on, Windows may give Send the old answer for a while: on hosted Windows, with the setting
// changed in the registry and not by a person in Settings, Send still went through right after "off", and
// still gave [ErrOff] 18 seconds after "on". What Windows makes of a text in braces, {name} for example, is
// not tried, nor how this package does on Windows 10 or for a user who is no administrator.
//
// # Title and text
//
// Title and text may come from somebody else, so Send takes out the characters that turn the direction of
// writing, puts U+FFFD for other control characters and for bytes that are no UTF-8, makes the title one
// line, and cuts a title after 150 characters and a text after 850. A text is shown as it is written, never
// as markup or as a format. What stays open to whoever writes it: on GNOME a web address in the text can be
// clicked, so don't pass on text from people you don't trust as if your program said it. And a name can be
// made to look like another one: https://bank.example@other.example/ leads to other.example.
//
// # What it starts
//
// Send starts no program and no shell. The session bus itself may start the desktop's notification service
// when that is not running yet, as it does for every program that sends. Where DBUS_SESSION_BUS_ADDRESS is not
// set and /run/user/<uid> has a bus, the bus library sets that variable in this program's own environment.
//
// Built on: github.com/godbus/dbus/v5, on Linux; github.com/ebitengine/purego, on macOS;
// github.com/go-ole/go-ole and golang.org/x/sys, on Windows.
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

// The errors a program can act on. Each call gives them wrapped: ask with [errors.Is].
var (
	// ErrNotAsked says that nobody was asked yet whether this program may notify: see [Register]. It is for
	// macOS alone.
	ErrNotAsked = errors.New("notify: nobody was asked yet whether this program may notify")
	// ErrOff says that a person or an administrator has turned this program's notifications off. On macOS
	// it is also the answer while the question of Register is open.
	ErrOff = errors.New("notify: the notifications of this program are turned off")
	// ErrNoApp says that the system does not know the program as an app that notifies: on Windows [Register]
	// comes first, and on macOS a program notifies from its own app alone.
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
// Call it there each time the program starts: an update can move the file. On macOS it asks the person
// whether p may notify and waits for the answer, so call it there at a moment when a person is present, and
// not when a service starts. Once there is an answer it gives that one and asks no more. On Linux it does
// nothing: call it all the same, and your program is right on every system.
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
// changes in them. On Linux and Windows p may be any part, not only the one that is running. On macOS it is
// the running part alone.
//
// It waits for the system's answer while ctx allows, so give it one that ends. On Linux ctx does not end
// the dialling of the session bus before that. macOS and Windows may still show a notification whose ctx
// ended while Send waited, so a second try can show it twice. Send sends nothing for a part whose identifier
// is not of the form com.example.program.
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
// registry, and a key that is not there is no error. On Linux there is nothing to take back, and on macOS the
// answer is the person's.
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

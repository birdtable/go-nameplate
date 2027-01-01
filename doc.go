// Package nameplate is for showing a program as itself on every system: its
// names, its icon and the notices it sends.
//
// A project describes its program once, in a file nameplate.json; [Parse] reads
// it. A [Part] finds the other parts of a release while a program runs.
//
// What the first version cannot do: its icon does not show in Login Items on
// macOS without an Apple certificate, though its name does; macOS does not open
// a copy that a browser downloaded without one either; and GNOME System Monitor
// shows the file's name. It is not known whether a notification is seen on the
// screen, whether macOS shows its "can run in the background" notice, or
// whether Activity Monitor shows the icon. Renaming the app is not supported.
//
// On Windows, the command nameplate puts each program's name, version details and
// icon into a release's zip, before any signing. A PC with Smart App Control can
// refuse an unsigned program outright.
//
// It takes the Go standard library alone, so that a program which imports it
// gets no other module with it.
//
// Built on: the Go standard library. Adds: one description of a program's names,
// drawing and identifiers, and finding the parts of a release in a plain folder
// and in a macOS app. Configured by: the calling project, through nameplate.json.
package nameplate

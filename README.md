<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/mark/go-nameplate-banner-dark.svg">
  <img src="docs/mark/go-nameplate-banner-light.svg" alt="go-nameplate" width="404" height="64">
</picture>

# go-nameplate

A Go library and command that show a program as itself, its names and its icon, for releases of more
than one program.

- One description of a program, `nameplate.json`: shown names, one drawing, an identifier for each part.
- A finished macOS archive becomes an app with a bundle for each part, its icon and an ad hoc signature.
- A finished Windows zip gets each program's name, version details and icon.
- A desktop entry and icons for each part of a deb or an rpm, from the same description.
- A check that reads the names and the icon back from what you packed.
- A running program finds the other parts of its release, in a plain folder or in a macOS app.
- A notification under a part's name and icon, on Linux, macOS and Windows.
- A program that imports the root package alone gets no other module with it.

It is not for windows or any other user interface, installing or moving a service, terminal output or
updates.

## Install

    go get github.com/birdtable/go-nameplate

It needs Go 1.27.4 or later.

## Quick start

A program reads the description it was built with, and looks for another part of its release. This is
the package's `Example`, which the tests run. In your program the description comes from your
`nameplate.json`, through `//go:embed`.

```go
func Example() {
	plate, err := nameplate.Parse([]byte(`{"drawing": "demo.svg", "parts": [
		{"name": "demo", "title": "Demo", "identifier": "com.example.demo"},
		{"name": "demo-engine", "title": "Demo Engine", "identifier": "com.example.demo.engine"}]}`))
	if err != nil {
		fmt.Println(err)
		return
	}
	self, err := os.Executable()
	if err != nil {
		fmt.Println(err)
		return
	}
	engine := plate.Parts[1]
	path, err := engine.Beside(self)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		fmt.Println(engine.Title, "is not installed")
	case err != nil:
		fmt.Println(err)
	default:
		fmt.Println(engine.Title, "is at", path)
	}
	// Output: Demo Engine is not installed
}
```

Run with no engine beside it, it prints:

    Demo Engine is not installed

A project calls the command at two points of its own build: `nameplate linux` before the build tool
makes its Linux packages, and `nameplate pack` after it has written the macOS archives and Windows zips.

## Packages

| Package | What you get | Built on |
|---|---|---|
| `github.com/birdtable/go-nameplate` | `Parse` the description, and find the parts of a release with `Part` | the standard library alone |
| `github.com/birdtable/go-nameplate/notify` | `Send` a notification under a part's name and icon | godbus, on Linux; purego, on macOS; go-ole and x/sys, on Windows |
| `github.com/birdtable/go-nameplate/cmd/nameplate` | the command a project calls from its build | go-files, go-proc, icns, winres |

The command requires [go-files](https://github.com/birdtable/go-files), to read your project's files
without leaving its folder, [go-proc](https://github.com/birdtable/go-proc), to run the programs
you give it, [icns](https://github.com/jackmordaunt/icns), to write the macOS icon file, and
[winres](https://github.com/tc-hib/winres), to write a Windows program's resources. `notify` requires
[godbus](https://github.com/godbus/dbus), to speak to a Linux desktop,
[purego](https://github.com/ebitengine/purego), to call macOS without cgo, and
[go-ole](https://github.com/go-ole/go-ole) and [x/sys](https://pkg.go.dev/golang.org/x/sys), to speak to
Windows. A program that imports the root package alone compiles none of them in.

## Packing a release

`nameplate` stands for `go run github.com/birdtable/go-nameplate/cmd/nameplate`:

```sh
# Is the description right, and does the drawing look the same on every machine?
nameplate check --data nameplate.json --resvg <path>

# Before your build tool makes a deb or an rpm: desktop entries and icons to put into it.
nameplate linux --data nameplate.json --resvg <path> --out dist/linux

# After it has written its archives: once for each macOS archive and each Windows zip.
nameplate pack --data nameplate.json --version v1.2.3 --checksums checksums.txt \
    --resvg <path> --rcodesign <path> demo_darwin_arm64.tar.gz
nameplate pack --data nameplate.json --version v1.2.3 --checksums checksums.txt \
    --resvg <path> demo_windows_amd64.zip
```

`pack` writes the archive anew in its place, and its line in the checksum file. Run it before any signing of
a Windows program. You bring [resvg](https://github.com/linebender/resvg) and
[rcodesign](https://github.com/indygreg/apple-platform-rs), pinned by your project.
[The command's own page](https://pkg.go.dev/github.com/birdtable/go-nameplate/cmd/nameplate) has every step,
the checks of what was packed, and the optional fields for Windows.

## Sending a notification

```go
part := plate.Parts[0]
if err := notify.Register(ctx, part); err != nil { // before the first Send
	return err
}
err := notify.Send(ctx, part, "Copy finished", "All 12 files are there.")
```

No error means that the system took the notification, never that somebody saw it. `Send` cleans title and text,
and shows them as written, never as markup. On GNOME a web address in the text can be clicked, also when
somebody else wrote it. Don't pass on text from people you don't trust as if your program said it.

- **Linux:** it goes to the desktop's own service. `Register` has nothing to do.
- **Windows:** `Register` writes the name and the icon's path into the user's registry. Call it at each start,
  and `Forget` when your program is removed.
- **macOS:** `Register` asks the person, so call it when somebody is there, and not when a service starts. A
  part sends only for itself, from its own app. `Send` gives `ErrOff` while the question is open. Both calls
  put the app on the user's Launch Services list, and `Forget` leaves it there.

[The package's page](https://pkg.go.dev/github.com/birdtable/go-nameplate/notify) has the errors, and what each
system does with a notification.

## Platforms

- **The library** is tested on Linux, macOS and Windows.
- **`nameplate pack`** runs on Linux and macOS. CI packs on both, holds the macOS apps to
  `codesign --verify --deep --strict` and starts the arm64 programs. Windows zips are packed in CI on Linux;
  hosted amd64 and arm64 Windows then starts a packed program and reads its details.
- **`nameplate linux`** writes and checks what a deb or an rpm holds. CI builds both on Linux.
- **`notify`, Linux:** CI sends to a stand-in service and reads back every field.
- **`notify`, Windows:** CI checks the message and the registry key, and that Windows takes a notification.
- **`notify`, macOS:** CI checks that macOS takes the question, and the errors outside the app, before the
  question and while it is open. Nobody can answer there, so neither what follows a Yes nor a person's No is
  tested, nor what an update does to an answer. A question that nobody had answered was still there after an
  update with a new ad hoc signature. Tried on macOS 15 and 26 with an ad hoc signature, not with a Developer ID.
- That a notification appears on a screen is tested on no system.

## Compared with

- **[GoReleaser's app bundles](https://goreleaser.com/customization/app_bundles/)** are part of
  GoReleaser Pro. Pick them when you have Pro and want a DMG: they take an `.icns` you bring, and as
  of v2.4 they can only be used together with DMGs.
- **[go-macos/appbundle](https://github.com/go-macos/appbundle)** is a Go package that assembles an
  `.app` around an executable. Pick it when your app is one program.
- **[cargo-packager](https://github.com/crabnebula-dev/cargo-packager)** makes installers and bundles:
  DMG and `.app`, deb, AppImage and Pacman, NSIS and MSI. Pick it when you want an installer.
- **[fyne package](https://github.com/fyne-io/tools)** packages an application for distribution. Pick
  it when your program is a [Fyne](https://fyne.io) app.

## Status

The latest release is v0.3.0. Every exported name, and every flag of the command, is experimental and
can change in a later 0.x release; [CHANGELOG.md](CHANGELOG.md) and the
[releases](https://github.com/birdtable/go-nameplate/releases) say what changed.

What it doesn't do:

- Its icon does not show in Login Items on macOS without an Apple certificate. Its name does.
- macOS does not open a copy that a browser downloaded without one either.
- Its signature is ad hoc: it shows that nothing changed, not who made it.
- A PC with Smart App Control can block an unsigned Windows program, packed or not.
- GNOME System Monitor shows the file's name.
- Notifications have no buttons, replies, sounds or pictures, and can't be taken back.

## Docs

[The API on pkg.go.dev](https://pkg.go.dev/github.com/birdtable/go-nameplate).

## Security

Report a vulnerability privately, through GitHub's private vulnerability reporting, never in a public
issue. [SECURITY.md](SECURITY.md) says how.

## Licence

[Apache License 2.0](LICENSE). See [NOTICE](NOTICE).

[CONTRIBUTING.md](CONTRIBUTING.md) says how to help.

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
- A notification under a part's name and icon, on Linux and Windows.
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
| `github.com/birdtable/go-nameplate/notify` | `Send` a notification under a part's name and icon | godbus, on Linux; go-ole and x/sys, on Windows |
| `github.com/birdtable/go-nameplate/cmd/nameplate` | the command a project calls from its build | go-files, go-proc, icns, winres |

The command requires [go-files](https://github.com/birdtable/go-files), to read your project's files
without leaving its folder, [go-proc](https://github.com/birdtable/go-proc), to run the programs
you give it, [icns](https://github.com/jackmordaunt/icns), to write the macOS icon file, and
[winres](https://github.com/tc-hib/winres), to write a Windows program's resources. `notify` requires
[godbus](https://github.com/godbus/dbus), to speak to a Linux desktop, and
[go-ole](https://github.com/go-ole/go-ole) and [x/sys](https://pkg.go.dev/golang.org/x/sys), to speak to
Windows. A program that imports the root package alone compiles none of them in.

## Platforms

- **The library** is tested on Linux, macOS and Windows.
- **`nameplate pack`** packs macOS archives and Windows zips. macOS archives are packed on Linux and
  macOS: CI packs on both, and on a Mac holds the apps to `codesign --verify --deep --strict` and starts
  the arm64 programs.
- **`nameplate linux`** writes and checks what a deb or an rpm holds. CI builds both on Linux.
- **Windows zips** are packed and checked in CI on Linux. On hosted amd64 and arm64 Windows, CI starts a
  packed program and reads its details with Windows' own `VersionInfo`.
- **`notify`** sends on Linux and Windows in this version; on macOS `Send` gives `ErrNoService`. For Linux, CI
  sends to a stand-in service and reads back every field. On Windows, CI checks the message and the registry
  key, and that Windows takes a notification. That one appears on a screen is tested on neither.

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

The latest release is v0.2.0. Every exported name, and every flag of the command, is experimental and
can change in a later 0.x release; [CHANGELOG.md](CHANGELOG.md) and the
[releases](https://github.com/birdtable/go-nameplate/releases) say what changed.

## Checking a description and its drawing

    go run github.com/birdtable/go-nameplate/cmd/nameplate check --data nameplate.json --resvg <path of resvg>

It is red, with exit code 1, for a description that `Parse` refuses, and for a drawing that would come out
otherwise on another machine: one that is not square, that has a `<text>`, or that takes in a picture.
Turn text into paths first, and take out a DOCTYPE line, which some drawing programs write. With `--resvg` it also draws the drawing, at 16 and at 1024 pixels.

## Packing a macOS release

After the build tool has written its archives and their checksum file, once for each macOS archive:

    nameplate pack --data nameplate.json --version v1.2.3 --checksums checksums.txt \
        --resvg <path> --rcodesign <path> demo_darwin_arm64.tar.gz

The archive must hold each program under its typed name. `pack` writes a new archive in its place: the
programs lie in an app with their shown names and the icon, each app has an ad hoc signature, and a link
with the typed name leads to each program. Every other file stays as it was. The archive's line in the
checksum file is then written again. It runs on Linux and on macOS, the same input gives the same bytes,
and it installs and registers nothing. An archive that is packed already is refused.

    nameplate check --data nameplate.json --version v1.2.3 --checksums checksums.txt demo_darwin_arm64.tar.gz

It reads the names, the identifiers, the version, the icon and the signatures back from the packed archive.

Run one `pack` at a time for one checksum file. A run that is cut between its two writes leaves an archive
that its checksum does not fit: `check` and `pack` both refuse it, and the release is built again.

`nameplate` fetches no program. A project pins [resvg](https://github.com/linebender/resvg) and
[rcodesign](https://github.com/indygreg/apple-platform-rs) by their sha256 and gives the paths; this
repository tries 0.51.0 and 0.29.0.

## Packing a Windows release

Once for each Windows zip that the build tool has written, and before any signing:

    nameplate pack --data nameplate.json --version v1.2.3 --checksums checksums.txt \
        --resvg <path> demo_windows_amd64.zip

The zip must hold each program as `<typed name>.exe`. `pack` writes a new zip in its place: each of these
programs then shows its part's name, its version details and the drawing as its icon. Every other file
stays as it was, and so do a program's other resources, a manifest for example. The zip's line in the
checksum file is then written again. It runs on Linux too, and the same input gives the same bytes. A
signed `.exe` is refused: packing changes the file.

    nameplate check --data nameplate.json --version v1.2.3 --checksums checksums.txt --resvg <path> \
        demo_windows_amd64.zip

It reads the names, the version details and the icon back from the zip.

Two optional fields of the data file add who makes the program; one that is empty is left out:

```json
"windows": {"company": "Example Company", "copyright": "© Example Company"}
```

One more puts the drawing into the zip as a file too, `<typed name>.ico` beside each program, for the
notifications of the package `notify`:

```json
"windows": {"picture": true}
```

Without it the zip holds the files it held before. A zip that has a file of that name already is refused, so
pack such a zip once. `check` holds each picture to the drawing. An installer has to put it beside the
program.

These details sign nothing. A PC with Smart App Control can refuse an unsigned program outright; see
[Microsoft's page on Smart App Control](https://learn.microsoft.com/en-us/windows/apps/develop/smart-app-control/overview).

## A deb and an rpm

Before the project's build tool makes its packages:

    go run github.com/birdtable/go-nameplate/cmd/nameplate linux --data nameplate.json --resvg <path of resvg> --out dist/linux

`dist/linux` then holds `usr/share/applications` and `usr/share/icons/hicolor`: for each part a desktop
entry, hidden from the menu (`NoDisplay=true`), and its icon as SVG and PNG, named by the part's
identifier. The entry starts the part by its typed name, so the package puts the program on the PATH under
that name. With [nfpm](https://nfpm.goreleaser.com), add the tree to the contents:

```yaml
contents:
  - src: ./dist/linux/usr/share/
    dst: /usr/share/
    type: tree
```

To check a built package, unpack it into a folder and hold that folder to the same description, drawing
and resvg:

    dpkg-deb -x demo.deb unpacked
    go run github.com/birdtable/go-nameplate/cmd/nameplate linux --data nameplate.json --resvg <path of resvg> --unpacked unpacked

It does not stand in for `desktop-file-validate`. This repository's CI builds a deb and an rpm this way with
nfpm 2.49.2, unpacks both and runs the two checks.

## Sending a notification

```go
part := plate.Parts[0]
if err := notify.Register(ctx, part); err != nil { // before the first Send
	return err
}
err := notify.Send(ctx, part, "Copy finished", "All 12 files are there.")
if errors.Is(err, notify.ErrNoService) {
	// Nothing here shows notifications: a server, or a system that this version does not send on.
}
```

On Linux `Send` hands the notification to the desktop's own service, over the session bus. It starts no
program and no shell; the bus itself may start that service when it is not running yet. The name is the
part's title. The icon is the one that `nameplate linux` writes, so it shows once the package is installed.
Give `Send` a context that ends: it waits for the service's answer. The context does not end the dialling
of the bus, which comes before that.

On Windows `Register` writes the part's title into the registry, for the user who runs the program, in a key
named by the part's identifier under `HKCU\Software\Classes\AppUserModelId`. `Forget` deletes that key and
no other: call it when your program is removed, because nothing else does. Without the key `Send` gives
`ErrNoApp` and sends nothing.

For an icon on Windows, ask for the picture in `nameplate.json`, as [above](#packing-a-windows-release).
`Register` finds it beside the program by itself and writes its path into the same key. Where the file is not
there, the notification carries the name alone, and `Register` gives no error. On Windows, call `Register`
each time the program starts: an update can move the file.

On Linux `Register` and `Forget` have nothing to do. Call them all the same, and your program is right on both.

On macOS this version sends nothing, and `Register` and `Forget` do nothing. A later version is meant to ask
the person there, in `Register`, whether the program may notify. So on macOS call it at a moment when a
person is present, and not when a service starts.

On Linux and Windows `Send` takes any part of the release, not only the one that is running. A later version
is expected to send on macOS for the running part alone. That is not tried yet.

No error means that the system took the notification, never that a person saw it.

Title and text can come from somebody else. `Send` takes out the characters that turn the direction of
writing, replaces other control characters, keeps the title to one line, and cuts a title after 150
characters and a text after 850. A text is shown as it is written, never as markup. What that does not stop:

- On GNOME a web address in the text can be clicked, also when somebody else wrote it. Don't pass on text
  from people you don't trust as if your program said it.
- A name can be written to look like another one, and `https://bank.example@other.example/` leads to
  `other.example`.

## What it cannot do

- `notify` does not send on macOS yet.
- `notify` has no buttons, replies, sounds or pictures, and does not take a notification back. Sending from
  a sandboxed Linux app, a Flatpak for example, is not tested.
- On GNOME a notification can go again at once when GNOME knows the sending program as an app: because it has a
  window open, for example, or because an app's desktop file is called like the part's title. The one that
  `nameplate linux` writes is called by the identifier. `Send` gives no error then. GNOME treats the
  notifications of every other program as those of one it does not know, and does not list it in its
  notification settings because of `notify`. This is read from GNOME's code, not tried.
- On Windows `Send` gives `ErrOff` once the program's notifications are turned off, but it goes by what Windows
  says, and that can be the old answer after a change. On hosted Windows, with the setting changed in the
  registry and not by a person in Settings, `Send` still went through right after "off", and still gave
  `ErrOff` 18 seconds after "on". It is not tried what Windows makes of a text in braces, `{name}` for example, or
  how `notify` does on Windows 10 or for a user who is no administrator.
- Its icon does not show in Login Items on macOS without an Apple certificate. Its name does.
- macOS does not open a copy that a browser downloaded without one either.
- GNOME System Monitor shows the file's name.
- A PC with Smart App Control can refuse an unsigned Windows program outright, packed or not.
- A signed `.exe` is not packed: run `pack` before any signing.
- Renaming the app is not supported: the parts are then not found.
- An ad hoc signature shows that nothing changed since it was made. It does not say who made it, and
  anybody can change an app and sign it again this way.
- `check` reads the signatures of a macOS app itself, and looks at less than `codesign --verify --strict` does
  on a Mac. It holds that app's icon to its form and its sizes, and does not compare it with the drawing.

Not known: whether macOS shows its "can run in the background" notice, whether Activity Monitor shows the
icon, and what Windows Task Manager shows.

## Docs

[The API on pkg.go.dev](https://pkg.go.dev/github.com/birdtable/go-nameplate).

## Security

Report a vulnerability privately, through GitHub's private vulnerability reporting, never in a public
issue. [SECURITY.md](SECURITY.md) says how.

## Licence

[Apache License 2.0](LICENSE). See [NOTICE](NOTICE).

[CONTRIBUTING.md](CONTRIBUTING.md) says how to help.

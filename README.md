<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/mark/go-nameplate-banner-dark.svg">
  <img src="docs/mark/go-nameplate-banner-light.svg" alt="go-nameplate" width="404" height="64">
</picture>

# go-nameplate

A Go library and command that show a program as itself, its names and its icon, for releases of more
than one program.

- One description of a program, `nameplate.json`: shown names, one drawing, an identifier for each part.
- A running program finds the other parts of its release, in a plain folder or in a macOS app.
- A desktop entry and icons for each part of a deb or an rpm, from that description.
- A check that reads them back from the unpacked package.
- A program that imports the library gets no other module with it.

It is not for windows or any other user interface, installing or moving a service, terminal output,
updates, or, in this version, notifications.

## Install

    go get github.com/birdtable/go-nameplate

It needs Go 1.27.4 or later.

## Quick start

A program reads the description it was built with, and looks for another part of its release. This is
the package's `Example`, which the tests run. In your program the description comes from your
`nameplate.json`, through `//go:embed`.

```go
func Example() {
	plate, err := nameplate.Parse([]byte(`{
		"parts": [
			{"name": "demo", "title": "Demo", "identifier": "com.example.demo"},
			{"name": "demo-engine", "title": "Demo Engine", "identifier": "com.example.demo.engine"}
		],
		"drawing": "demo.svg",
		"linux": {"comment": "Shows a demo", "categories": ["Utility"]}
	}`))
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
makes its Linux packages, and `nameplate pack` after it has written the macOS archives.

## Packages

| Package | What you get | Built on |
|---|---|---|
| `github.com/birdtable/go-nameplate` | `Parse` the description, and find the parts of a release with `Part` | the standard library alone |
| `github.com/birdtable/go-nameplate/cmd/nameplate` | the command a project calls from its build | go-files, go-proc |

The command requires [go-files](https://github.com/birdtable/go-files), to read your project's files
without leaving its folder, and [go-proc](https://github.com/birdtable/go-proc), to run the programs
you give it. A program that imports the root package alone compiles neither of them in.

## Platforms

- **The library** is tested on Linux, macOS and Windows.
- **`nameplate linux`** writes and checks what a deb or an rpm holds. CI builds both on Linux.
- **Windows programs** are not packed.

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

v0.1.0 is the first release. Every exported name, and every flag of the command, is experimental and
can change in a later 0.x release; [CHANGELOG.md](CHANGELOG.md) and the
[releases](https://github.com/birdtable/go-nameplate/releases) say what changed.

## Checking a description and its drawing

    go run github.com/birdtable/go-nameplate/cmd/nameplate check --data nameplate.json --resvg <path of resvg>

It is red, with exit code 1, for a description that `Parse` refuses, and for a drawing that would come out
otherwise on another machine: one that is not square, that has a `<text>`, or that takes in a picture.
Turn text into paths first. With `--resvg` it also draws the drawing, at 16 and at 1024 pixels.

`nameplate` fetches no program. A project pins [resvg](https://github.com/linebender/resvg) by its sha256
and gives the path; this repository tries 0.51.0.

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

## What the first version cannot do

- Its icon does not show in Login Items on macOS without an Apple certificate. Its name does.
- macOS does not open a copy that a browser downloaded without one either.
- GNOME System Monitor shows the file's name.
- Renaming the app is not supported: the parts are then not found.

Not known: whether a notification is seen on the screen, whether macOS shows its "can run in the
background" notice, and whether Activity Monitor shows the icon.

## Docs

[The API on pkg.go.dev](https://pkg.go.dev/github.com/birdtable/go-nameplate).

## Licence

[Apache License 2.0](LICENSE). See [NOTICE](NOTICE).

[CONTRIBUTING.md](CONTRIBUTING.md) says how to help, and [SECURITY.md](SECURITY.md) how to report a
vulnerability.

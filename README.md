<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/mark/go-nameplate-banner-dark.svg">
  <img src="docs/mark/go-nameplate-banner-light.svg" alt="go-nameplate" width="404" height="64">
</picture>

# go-nameplate

A Go library that shows a program as itself on every system: its names, its icon, and the notices it
sends.

**Status: not released.** The package reads the description of a program (`Parse`) and finds the parts
of a release while it runs (`Part`). The command `nameplate` has `check`, which reads the description
and the drawing, and `linux`, which writes what a Linux package holds and checks an unpacked one.
Packing for macOS is not built yet. Every exported name is experimental in v0.1.0.

## What the first version is for

macOS and Linux:

- one description of a program: its shown names, one drawing, and an identifier for each part of a
  release;
- finding the other parts of a release while the program runs;
- a packing command a project calls from its own build;
- a check that reads the names, the icon and the identifier back from the packed files.

Sending notifications comes later.

It is not for windows or any other user interface, installing or moving a service, terminal output,
or updates.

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

## Windows

Each `.exe` of a release is to show the name of its part, its version details and the drawing as its
icon. The code that writes them into a finished `.exe` and reads them back from the zip is here; the
packing command that calls it is not built yet. Two optional fields of the data file add who makes the
program; one that is empty is left out:

```json
"windows": {"company": "Example Company", "copyright": "© Example Company"}
```

Other resources of a program, a manifest for example, stay as they are. A signed `.exe` is refused:
packing changes the file, so it runs before any signing.

These details sign nothing. A PC with Smart App Control can refuse an unsigned program outright; see
[Microsoft's page on Smart App Control](https://learn.microsoft.com/en-us/windows/apps/develop/smart-app-control/overview).

## What the first version cannot do

- Its icon does not show in Login Items on macOS without an Apple certificate. Its name does.
- macOS does not open a copy that a browser downloaded without one either.
- GNOME System Monitor shows the file's name.
- Renaming the app is not supported: the parts are then not found.

Not known: whether a notification is seen on the screen, whether macOS shows its "can run in the
background" notice, and whether Activity Monitor shows the icon.

## Licence

[Apache License 2.0](LICENSE). See [NOTICE](NOTICE).

[CONTRIBUTING.md](CONTRIBUTING.md) says how to help, and [SECURITY.md](SECURITY.md) how to report a
vulnerability.

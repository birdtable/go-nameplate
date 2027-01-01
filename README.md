<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/mark/go-nameplate-banner-dark.svg">
  <img src="docs/mark/go-nameplate-banner-light.svg" alt="go-nameplate" width="404" height="64">
</picture>

# go-nameplate

A Go library that shows a program as itself on every system: its names, its icon, and the notices it
sends.

**Status: not released.** The package reads the description of a program (`Parse`) and finds the parts
of a release while it runs (`Part`). The command `nameplate` packs a release for macOS (`pack`), holds
it to its description (`check`), and writes what a Linux package holds and checks an unpacked one
(`linux`). Every exported name is experimental in v0.1.0.

## What the first version is for

macOS, Linux and Windows:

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

## What the first version cannot do

- Its icon does not show in Login Items on macOS without an Apple certificate. Its name does.
- macOS does not open a copy that a browser downloaded without one either.
- GNOME System Monitor shows the file's name.
- Renaming the app is not supported: the parts are then not found.
- An ad hoc signature shows that nothing changed since it was made. It does not say who made it.
- `check` reads the signatures of a macOS app itself, and looks at less than `codesign --verify --strict` does on a Mac. It
  holds that app's icon to its form and its sizes, and does not compare it with the drawing.

Not known: whether a notification is seen on the screen, whether macOS shows its "can run in the
background" notice, and whether Activity Monitor shows the icon.

## Licence

[Apache License 2.0](LICENSE). See [NOTICE](NOTICE).

[CONTRIBUTING.md](CONTRIBUTING.md) says how to help, and [SECURITY.md](SECURITY.md) how to report a
vulnerability.

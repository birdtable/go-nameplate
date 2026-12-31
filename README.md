<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/mark/go-nameplate-banner-dark.svg">
  <img src="docs/mark/go-nameplate-banner-light.svg" alt="go-nameplate" width="404" height="64">
</picture>

# go-nameplate

A Go library that shows a program as itself on every system: its names, its icon, and the notices it
sends.

**Status: nothing to use yet.** This repository holds its setup and an empty package. There is no
release, and no name is exported.

## What the first version is for

macOS and Linux:

- one description of a program: its shown names, one drawing, and an identifier for each part of a
  release;
- finding the other parts of a release while the program runs;
- a packing command a project calls from its own build;
- a check that reads the names, the icon and the identifier back from the packed files.

Windows and sending notifications come later.

It is not for windows or any other user interface, installing or moving a service, terminal output,
or updates.

## Licence

[Apache License 2.0](LICENSE). See [NOTICE](NOTICE).

[CONTRIBUTING.md](CONTRIBUTING.md) says how to help, and [SECURITY.md](SECURITY.md) how to report a
vulnerability.

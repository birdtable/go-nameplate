<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/mark/go-nameplate-banner-dark.svg">
  <img src="docs/mark/go-nameplate-banner-light.svg" alt="go-nameplate" width="404" height="64">
</picture>

# go-nameplate

A Go library that shows a program as itself on every system: its names, its icon, and the notices it
sends.

**Status: not released.** The package reads the description of a program (`Parse`) and finds the parts
of a release while it runs (`Part`). The packing command and the check are not built yet. Every exported
name is experimental in v0.1.0.

## What the first version is for

macOS and Linux:

- one description of a program: its shown names, one drawing, and an identifier for each part of a
  release;
- finding the other parts of a release while the program runs;
- a packing command a project calls from its own build;
- a check that reads the names, the icon and the identifier back from the packed files.

Sending notifications comes later.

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

It is not for windows or any other user interface, installing or moving a service, terminal output,
or updates.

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

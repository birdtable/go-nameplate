# Contributing

Thanks for helping. Issues and pull requests are both welcome.

## Issues

- **A bug:** say the go-nameplate version, the Go version and the system, and give the shortest
  program or data file that shows it.
- **A feature:** say what you're trying to do, not only the API you'd like. A need can often be
  met another way.
- **A security problem:** please don't open an issue. See [SECURITY.md](SECURITY.md).

## Running the checks

You need Go (the version in `go.mod`). Every other tool is pinned in `tools/<tool>.mod` and built
by `go tool` on first use, so nothing is installed on your machine.

```sh
git clone https://github.com/birdtable/go-nameplate && cd go-nameplate
go tool -modfile=tools/task.mod task hooks      # on main: arms the clone with main's git hook
go tool -modfile=tools/task.mod task release    # the tests and the checks
```

`go tool -modfile=tools/task.mod task` lists every task.

- `pre-commit` is the one to run before a commit: formatting, vet, lint and a scan of the staged
  files for secrets. It runs no tests.
- `pre-push` checks what a push would publish (private names and paths, secrets), then formatting.
  It reads the private-names list from the file `GRAGAS_NAMES_FILE` names, and refuses a push
  without it.
- `release` runs the tests and every check.

For a pull request, CI runs the tests on Linux, macOS and Windows with the shared `birdtable/ci`
go-lib workflow (`.github/workflows/test.yml`). The full run starts on the label `ci:full`.

## Pull requests

- Keep a pull request to one change, and say in its description what it changes and why.
- A change a user would notice gets a changelog entry: `go tool -modfile=tools/changie.mod changie new`.
- A new exported name needs a doc comment and a test, and a refusal needs a test that it refuses.
- Every exported default must be safe, documented and overridable: a value only a caller can know
  comes from the caller.
- Write commit messages as a short summary line, then a blank line and the why.

By contributing, you agree that your contribution is licensed under the
[Apache License 2.0](LICENSE).

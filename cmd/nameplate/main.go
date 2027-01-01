// Command nameplate puts a project's names and its icon into the files of a release, and checks them.
//
//	go run github.com/birdtable/go-nameplate/cmd/nameplate <command> <flags>
//
// A project calls it at two points of its own build: nameplate linux before the build tool makes its Linux
// packages, and nameplate pack after it has written the macOS archives and Windows zips. It fetches no
// program. The project pins [resvg] and [rcodesign] by their sha256 and gives the paths; this repository
// tries 0.51.0 and 0.29.0.
//
// # A description and its drawing
//
//	nameplate check --data nameplate.json --resvg <path>
//
// The exit code is 1 for a description that Parse refuses, and for a drawing that would come out otherwise on
// another machine: one that is not square, that has a <text>, or that takes in a picture. Turn text into
// paths first, and take out a DOCTYPE line, which some drawing programs write. With --resvg it also draws the
// drawing, at 16 and at 1024 pixels.
//
// # A macOS archive
//
// Once for each archive, after the build tool has written its archives and their checksum file:
//
//	nameplate pack --data nameplate.json --version v1.2.3 --checksums checksums.txt \
//	    --resvg <path> --rcodesign <path> demo_darwin_arm64.tar.gz
//
// The archive must hold each program under its typed name. pack writes a new archive in its place: the
// programs lie in an app with their shown names and the icon, each app has an ad hoc signature, and a link
// with the typed name leads to each program. Every other file stays as it was. The archive's line in the
// checksum file is then written again. It runs on Linux and on macOS, the same input gives the same bytes,
// and it installs and registers nothing. An archive that is packed already is refused.
//
//	nameplate check --data nameplate.json --version v1.2.3 --checksums checksums.txt demo_darwin_arm64.tar.gz
//
// reads the names, the identifiers, the version, the icon and the signatures back from the packed archive. It
// reads the signatures itself, and looks at less than codesign --verify --strict does on a Mac. It holds the
// app's icon to its form and its sizes, and does not compare it with the drawing.
//
// Run one pack at a time for one checksum file. A run that is cut between its two writes leaves an archive
// that its checksum does not fit: check and pack both refuse it, and the release is built again.
//
// An ad hoc signature shows that nothing changed since it was made. It does not say who made it, and anybody
// can change an app and sign it again this way. Renaming the app is not supported: the parts are then not
// found. It is not known whether macOS shows its "can run in the background" notice, nor whether Activity
// Monitor shows the icon.
//
// # A Windows zip
//
// Once for each zip, before any signing:
//
//	nameplate pack --data nameplate.json --version v1.2.3 --checksums checksums.txt \
//	    --resvg <path> demo_windows_amd64.zip
//
// The zip must hold each program as <typed name>.exe. pack writes a new zip in its place: each of these
// programs then shows its part's name, its version details and the drawing as its icon. Every other file
// stays as it was, and so do a program's other resources, a manifest for example. The zip's line in the
// checksum file is then written again. It runs on Linux too, and the same input gives the same bytes. A
// signed .exe is refused: packing changes the file.
//
//	nameplate check --data nameplate.json --version v1.2.3 --checksums checksums.txt --resvg <path> \
//	    demo_windows_amd64.zip
//
// reads the names, the version details and the icon back from the zip.
//
// Three optional fields of nameplate.json are for Windows:
//
//	"windows": {"company": "Example Company", "copyright": "© Example Company", "picture": true}
//
// The first two say who makes the program; one that is empty is left out. The third puts the drawing into the
// zip as a file too, <typed name>.ico beside each program, for the notifications of the package notify.
// Without it the zip holds the files it held before. A zip that has a file of that name already is refused, so
// pack such a zip once. check holds each picture to the drawing. An installer has to put it beside the
// program.
//
// These details sign nothing. A PC with [Smart App Control] can refuse an unsigned program outright, packed
// or not. It is not known what Windows Task Manager shows.
//
// # A deb and an rpm
//
// Before the build tool makes its packages:
//
//	nameplate linux --data nameplate.json --resvg <path> --out dist/linux
//
// dist/linux then holds usr/share/applications and usr/share/icons/hicolor: for each part a desktop entry,
// hidden from the menu (NoDisplay=true), and its icon as SVG and PNG, named by the part's identifier. The
// entry starts the part by its typed name, so the package puts the program on the PATH under that name. With
// [nfpm], add the tree to the contents:
//
//	contents:
//	  - src: ./dist/linux/usr/share/
//	    dst: /usr/share/
//	    type: tree
//
// To check a built package, unpack it into a folder and hold that folder to the same description, drawing and
// resvg:
//
//	dpkg-deb -x demo.deb unpacked
//	nameplate linux --data nameplate.json --resvg <path> --unpacked unpacked
//
// It does not stand in for desktop-file-validate. This repository's CI builds a deb and an rpm this way with
// nfpm 2.49.2, unpacks both and runs the two checks.
//
// Built on: the package nameplate, which reads nameplate.json, and the packages under internal/.
// Adds: the commands and their exit codes.
// Configured by: the calling project, through nameplate.json and each command's flags.
//
// [resvg]: https://github.com/linebender/resvg
// [rcodesign]: https://github.com/indygreg/apple-platform-rs
// [Smart App Control]: https://learn.microsoft.com/en-us/windows/apps/develop/smart-app-control/overview
// [nfpm]: https://nfpm.goreleaser.com
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/birdtable/go-proc/proc"
)

// The exit codes.
const (
	exitGood  = 0
	exitRed   = 1
	exitUsage = 2
)

// command is one word after nameplate. Each has a file of its own in this folder, and its row in
// commands.
type command struct {
	name string
	// does is its line in the usage text.
	does string
	run  func(ctx context.Context, args []string, out io.Writer) error
}

func commands() []command {
	return []command{
		{name: "pack", does: "put the names and the icon into a finished macOS archive or Windows zip", run: pack},
		{name: "check", does: "hold nameplate.json, its drawing and packed archives to what a release needs", run: check},
		{name: "linux", does: "write what a Linux package holds, or check an unpacked one", run: linuxPackage},
	}
}

// usageError is a call that names a command or a flag wrongly. It ends the program with exitUsage.
type usageError struct{ err error }

func (e usageError) Error() string { return e.err.Error() }
func (e usageError) Unwrap() error { return e.err }

func main() {
	ctx, stop := proc.StopContext(context.Background())
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, out, errOut io.Writer) int {
	if len(args) == 0 {
		return end(errOut, exitUsage, usage())
	}
	if args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		return end(out, exitGood, usage())
	}
	for _, c := range commands() {
		if c.name != args[0] {
			continue
		}
		err := c.run(ctx, args[1:], out)
		if help, ok := errors.AsType[helpWanted](err); ok {
			return end(out, exitGood, help.text)
		}
		if _, ok := errors.AsType[usageError](err); ok {
			return end(errOut, exitUsage, fmt.Sprintf("nameplate %s: %v\n", c.name, err))
		}
		if err != nil {
			return end(errOut, exitRed, fmt.Sprintf("nameplate %s: %v\n", c.name, err))
		}
		return exitGood
	}
	return end(errOut, exitUsage, fmt.Sprintf("nameplate: there is no command %q\n\n%s", args[0], usage()))
}

// end writes the program's last words. Words that can't be written make a good end a red one.
func end(to io.Writer, code int, text string) int {
	if _, err := io.WriteString(to, text); err != nil && code == exitGood {
		return exitRed
	}
	return code
}

func usage() string {
	var lines strings.Builder
	for _, c := range commands() {
		fmt.Fprintf(&lines, "  %-8s %s\n", c.name, c.does)
	}
	return "usage: nameplate <command> [flags]\n\n" + lines.String() + `
nameplate <command> -h prints a command's flags.

exit codes:
  0  good
  1  red: what is wrong is on stderr
  2  a wrong call
`
}

// helpWanted carries a command's own usage text, when -h asked for it.
type helpWanted struct{ text string }

func (helpWanted) Error() string { return "help was asked for" }

// parse reads a command's flags. It returns helpWanted for -h, and a usageError for a flag it does not
// know.
func parse(flags *flag.FlagSet, args []string) error {
	var said textWriter
	flags.SetOutput(&said)
	err := flags.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		return helpWanted{text: string(said)}
	}
	if err != nil {
		return usageError{err: err}
	}
	return nil
}

// textWriter keeps what is written to it.
type textWriter []byte

func (t *textWriter) Write(p []byte) (int, error) {
	*t = append(*t, p...)
	return len(p), nil
}

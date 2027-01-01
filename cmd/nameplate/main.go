// Command nameplate puts a project's names and its icon into the files of a release, and checks them.
//
// Built on: the package nameplate, which reads nameplate.json, and the packages under internal/.
// Adds: the commands and their exit codes.
// Configured by: the calling project, through nameplate.json and each command's flags.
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

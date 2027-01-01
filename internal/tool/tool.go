// Package tool runs a program that packing calls, such as the one that draws the icon.
//
// Built on: go-proc.
// Adds: a run with no home and no settings of the person's, so that none of them changes a release.
// Configured by: the caller, through Call.
package tool

import (
	"bytes"
	"context"
	"fmt"
	"path/filepath"
	"time"

	"github.com/birdtable/go-proc/proc"
)

// shown is how much of what a failed program said goes into the error.
const shown = 2 << 10

// Call is one run of a program.
type Call struct {
	// Path is the program's absolute path. Nothing is looked up in PATH.
	Path string
	Args []string
	// Home is the folder that it runs in, and its HOME. Empty is a folder that is no project's, and no HOME.
	Home  string
	Stdin []byte
	// Timeout and MostOutput, in bytes, end a run that goes past them. Both are more than zero.
	Timeout    time.Duration
	MostOutput int
}

// Run runs the program to its end and returns its stdout. An exit other than 0 is an error, with the
// end of what the program wrote to stderr.
func Run(ctx context.Context, call Call) ([]byte, error) {
	name := filepath.Base(call.Path)
	if !filepath.IsAbs(call.Path) {
		return nil, fmt.Errorf("%s: the path of a program must be absolute: %q", name, call.Path)
	}
	dir, env := proc.NeutralDir(), []string{}
	if call.Home != "" {
		dir, env = call.Home, []string{"HOME=" + call.Home}
	}
	result, err := proc.Run(ctx, proc.Cmd{
		Path:      call.Path,
		Args:      call.Args,
		Dir:       dir,
		Env:       env,
		Stdin:     bytes.NewReader(call.Stdin),
		Timeout:   call.Timeout,
		MaxOutput: call.MostOutput,
	})
	if err != nil {
		return nil, fmt.Errorf("%s: %w%s", name, err, said(result.Stderr))
	}
	if result.End != proc.EndExited || result.Code != 0 {
		return nil, fmt.Errorf("%s ended with %d%s", name, result.ShellStatus(), said(result.Stderr))
	}
	return result.Stdout, nil
}

func said(text []byte) string {
	text = bytes.TrimSpace(text)
	if len(text) == 0 {
		return ""
	}
	return fmt.Sprintf(", and said: %q", text[max(0, len(text)-shown):])
}

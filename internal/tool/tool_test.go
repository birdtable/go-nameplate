package tool_test

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-nameplate/internal/tool"
)

// TestMain lets this test binary stand in for the program that is run: "stand-in" as its first argument
// says so, since the program gets no variable of ours.
func TestMain(m *testing.M) {
	if len(os.Args) > 2 && os.Args[1] == "stand-in" {
		os.Exit(standIn(os.Args[2], os.Stdin, os.Stdout, os.Stderr)) //nolint:forbidigo // cli.errors.3: the stand-in's own streams, read by the run that started it
	}
	os.Exit(m.Run())
}

func standIn(what string, in io.Reader, out, errOut io.Writer) int {
	var err error
	switch what {
	case "home":
		folder, wrong := os.Getwd()
		if wrong != nil {
			return 9
		}
		_, err = fmt.Fprintf(out, "%s\n%s", os.Getenv("HOME"), folder)
	case "names":
		for _, pair := range os.Environ() {
			name, _, _ := strings.Cut(pair, "=")
			if _, err = fmt.Fprintln(out, name); err != nil {
				return 9
			}
		}
	case "echo":
		_, err = io.Copy(out, in)
	case "much":
		_, err = io.WriteString(out, strings.Repeat("a", 4<<10))
	case "fails":
		_, err = io.WriteString(errOut, strings.Repeat("a", 4<<10)+"the end")
		if err == nil {
			return 4
		}
	default:
		return 9
	}
	if err != nil {
		return 9
	}
	return 0
}

func call(t *testing.T, what string) tool.Call {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return tool.Call{Path: self, Args: []string{"stand-in", what}, Timeout: time.Minute, MostOutput: 1 << 10}
}

// What it costs when this fails: a settings file or a variable of the person who packs changes what a
// release holds.
func TestAProgramGetsNoVariableOfThePersons(t *testing.T) {
	t.Setenv("NAMEPLATE_TEST_LEAK", "seen")
	c := call(t, "names")
	c.MostOutput = 1 << 20
	out, err := tool.Run(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	names := strings.Fields(string(out))
	if slices.Contains(names, "NAMEPLATE_TEST_LEAK") || slices.Contains(names, "PATH") || slices.Contains(names, "HOME") {
		t.Errorf("the program saw %q", names)
	}
}

// The home that a call names is the program's HOME and the folder it runs in.
func TestAProgramGetsTheHomeOfItsCall(t *testing.T) {
	t.Parallel()
	c := call(t, "home")
	c.Home = t.TempDir()
	out, err := tool.Run(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	home, folder, _ := strings.Cut(string(out), "\n")
	want, err := os.Stat(c.Home)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.Stat(folder)
	if err != nil {
		t.Fatal(err)
	}
	if home != c.Home || !os.SameFile(want, got) {
		t.Errorf("HOME %q and folder %q, want %q", home, folder, c.Home)
	}
}

// What a program reads is the call's Stdin, and what it writes comes back whole.
func TestRunPassesStdinAndReturnsStdout(t *testing.T) {
	t.Parallel()
	c := call(t, "echo")
	c.Stdin = []byte("a drawing")
	if out, err := tool.Run(t.Context(), c); err != nil || string(out) != "a drawing" {
		t.Errorf("%q, %v", out, err)
	}
}

// What it costs when this fails: a program that failed, or was cut off, is taken for one that did its
// work.
func TestAProgramThatDoesNotEndWellIsAnError(t *testing.T) {
	t.Parallel()
	relative := call(t, "echo")
	relative.Path = "resvg"
	fails := call(t, "fails")
	fails.MostOutput = 8 << 10
	for _, c := range []struct {
		name string
		call tool.Call
		want string
	}{
		{"an exit that is not 0", fails, "ended with 4, and said: \"aaa"},
		{"the end of what it said", fails, "the end\""},
		{"more output than the cap", call(t, "much"), "output cap"},
		{"a path that is not absolute", relative, "must be absolute"},
	} {
		out, err := tool.Run(t.Context(), c.call)
		if err == nil || !strings.Contains(err.Error(), c.want) || out != nil {
			t.Errorf("%s: %d bytes, %v, want an error with %q", c.name, len(out), err, c.want)
			continue
		}
		if len(err.Error()) > 3<<10 {
			t.Errorf("%s: the error is %d bytes long", c.name, len(err.Error()))
		}
	}
}

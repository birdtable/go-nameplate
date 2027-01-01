package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	goodData = `{"parts":[{"name":"demo","title":"Demo","identifier":"example.demo"},` +
		`{"name":"demo-engine","title":"Demo Engine","identifier":"example.demo.engine"}],` +
		`"drawing":"art/demo.svg","linux":{"comment":"A demo","categories":["Utility"]}}`
	goodDrawing = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 8 8"><path d="M1 1h6v6h-6z"/></svg>`
)

// writeProject makes a project's folder with that data file and drawing, and returns the data file's path.
func writeProject(t *testing.T, data, drawing string) string {
	t.Helper()
	folder := t.TempDir()
	if err := os.Mkdir(filepath.Join(folder, "art"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{dataName: data, "art/demo.svg": drawing} {
		if err := os.WriteFile(filepath.Join(folder, filepath.FromSlash(name)), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(folder, dataName)
}

// call runs the command and returns its exit code and what it wrote.
func call(t *testing.T, args ...string) (code int, out, errOut string) {
	t.Helper()
	var good, bad bytes.Buffer
	code = run(t.Context(), args, &good, &bad)
	return code, good.String(), bad.String()
}

// The exit code tells a red check from a wrong call, and the words go to stdout only when they were
// asked for.
func TestTheExitCodeTellsAWrongCallFromARedCheck(t *testing.T) {
	t.Parallel()
	good := writeProject(t, goodData, goodDrawing)
	for _, c := range []struct {
		name        string
		args        []string
		code        int
		out, errOut string
	}{
		{"no command", nil, exitUsage, "", "usage: nameplate <command>"},
		{"a command that is not there", []string{"chekc"}, exitUsage, "", `no command "chekc"`},
		{"help", []string{"help"}, exitGood, "usage: nameplate <command>", ""},
		{"a command's help", []string{"check", "-h"}, exitGood, "-data", ""},
		{"a flag that is not there", []string{"check", "--date", good}, exitUsage, "", "-date"},
		{"an archive without its version", []string{"check", "--data", good, "x.tar.gz"}, exitUsage, "", "go together"},
		{"a version without an archive", []string{"check", "--data", good, "--version", "v1.2.3"}, exitUsage, "", "go together"},
		{"checksums without an archive", []string{"check", "--data", good, "--checksums", "x"}, exitUsage, "", "--checksums is for archives"},
		{"pack without an archive", []string{"pack", "--data", good}, exitUsage, "", "it takes one tar.gz or zip"},
		{"a good project", []string{"check", "--data", good}, exitGood, "good: ", ""},
		{"no data file", []string{"check", "--data", good + "x"}, exitRed, "", "nameplate.jsonx"},
	} {
		code, out, errOut := call(t, c.args...)
		if code != c.code || !strings.Contains(out, c.out) || !strings.Contains(errOut, c.errOut) ||
			(c.out == "") != (out == "") || (c.errOut == "") != (errOut == "") {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", c.name, code, out, errOut)
		}
	}
}

// What it costs when this fails: a project learns at its release that its names or its drawing can't be
// packed.
func TestCheckIsRedForAProjectThatCannotBePacked(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, data, drawing, want string }{
		{"a data file that Parse refuses", strings.Replace(goodData, `"Demo"`, `"De/mo"`, 1), goodDrawing, dataName},
		{"a drawing that is not there", strings.Replace(goodData, "demo.svg", "none.svg", 1), goodDrawing, "read the drawing"},
		{"a drawing with text", goodData, strings.Replace(goodDrawing, "<path", "<text/><path", 1), "<text>"},
		{"a drawing past the cap", goodData, goodDrawing + strings.Repeat(" ", mostDrawing), "read the drawing"},
		{"a data file past the cap", goodData + strings.Repeat(" ", mostData), goodDrawing, dataName},
	} {
		code, out, errOut := call(t, "check", "--data", writeProject(t, c.data, c.drawing))
		if code != exitRed || out != "" || !strings.Contains(errOut, c.want) {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", c.name, code, out, errOut)
		}
	}
}

// With --resvg, check draws, and a resvg that is not there is red.
func TestCheckDrawsWithTheResvgItIsGiven(t *testing.T) {
	t.Parallel()
	good := writeProject(t, goodData, goodDrawing)
	code, _, errOut := call(t, "check", "--data", good, "--resvg", filepath.Join(filepath.Dir(good), "resvg"))
	if code != exitRed || !strings.Contains(errOut, "draw at 16 pixels") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
}

// brokenWriter takes nothing.
type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, errors.New("the pipe is closed") }

// An answer that could not be written is not a good end.
func TestAnAnswerThatIsNotWrittenIsRed(t *testing.T) {
	t.Parallel()
	good := writeProject(t, goodData, goodDrawing)
	for _, args := range [][]string{{"help"}, {"check", "-h"}, {"check", "--data", good}} {
		if code := run(t.Context(), args, brokenWriter{}, &bytes.Buffer{}); code != exitRed {
			t.Errorf("%q: exit %d", args, code)
		}
	}
}

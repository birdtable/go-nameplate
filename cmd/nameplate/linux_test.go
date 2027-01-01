package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A call that is wrong or cannot draw writes nothing. A written tree is made and checked with the pinned
// resvg by the task ci-linux.
func TestLinuxRefusesACallAndWritesNothing(t *testing.T) {
	t.Parallel()
	good := writeProject(t, goodData, goodDrawing)
	folder := filepath.Dir(good)
	tree, resvg := filepath.Join(folder, "tree"), filepath.Join(folder, "resvg")
	for _, c := range []struct {
		name string
		args []string
		code int
		want string
	}{
		{"neither", []string{"--resvg", resvg}, exitUsage, "one of --out and --unpacked"},
		{"both", []string{"--resvg", resvg, "--out", tree, "--unpacked", folder}, exitUsage, "one of --out and --unpacked"},
		{"no resvg", []string{"--out", tree}, exitUsage, "needs --resvg"},
		{"a file", []string{"--resvg", resvg, "--out", tree, "x.deb"}, exitUsage, "no files"},
		{"a resvg that is not there", []string{"--resvg", resvg, "--out", tree}, exitRed, "draw at 16 pixels"},
		{"no unpacked folder", []string{"--resvg", resvg, "--unpacked", tree}, exitRed, "open the unpacked package"},
	} {
		code, out, errOut := call(t, append([]string{"linux", "--data", good}, c.args...)...)
		if code != c.code || out != "" || !strings.Contains(errOut, c.want) {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", c.name, code, out, errOut)
		}
		if _, err := os.Stat(tree); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: the folder is there: %v", c.name, err)
		}
	}
}

// What it costs when this fails: a project copies an entry for nfpm that CI never tried.
func TestTheCommandsTextShowsTheNfpmContentsThatCITries(t *testing.T) {
	t.Parallel()
	config, err := os.ReadFile("testdata/nfpm.yaml")
	if err != nil {
		t.Fatal(err)
	}
	source, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	_, contents, found := strings.Cut(strings.ReplaceAll(string(config), "\r\n", "\n"), "\ncontents:\n")
	shown := "\n//\n//\tcontents:\n//\t" + strings.ReplaceAll(strings.TrimSuffix(contents, "\n"), "\n", "\n//\t") + "\n//\n"
	if !found || !strings.Contains(strings.ReplaceAll(string(source), "\r\n", "\n"), shown) {
		t.Errorf("the text of the command does not show the contents of testdata/nfpm.yaml:\n%s", contents)
	}
}

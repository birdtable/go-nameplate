package nameplate_test

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
)

// outside lists the imports of the package in the root of tree, its tests
// apart, that are not of the standard library: those whose first element holds
// a dot. It also gives the number of files it read.
func outside(tree fs.FS) (found []string, files int, err error) {
	names, err := fs.Glob(tree, "*.go")
	if err != nil {
		return nil, 0, fmt.Errorf("list the files: %w", err)
	}
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := fs.ReadFile(tree, name)
		if err != nil {
			return nil, files, fmt.Errorf("read %s: %w", name, err)
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, src, parser.ImportsOnly)
		if err != nil {
			return nil, files, fmt.Errorf("parse %s: %w", name, err)
		}
		files++
		for _, spec := range file.Imports {
			path, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return nil, files, fmt.Errorf("an import of %s: %w", name, err)
			}
			if first, _, _ := strings.Cut(path, "/"); strings.Contains(first, ".") {
				found = append(found, name+" imports "+path)
			}
		}
	}
	return found, files, nil
}

// What it costs when this fails: a program that only asks where its parts are
// takes other modules, and their licences, into its build.
func TestTheRootPackageImportsTheStandardLibraryAlone(t *testing.T) {
	t.Parallel()
	found, files, err := outside(os.DirFS("."))
	if err != nil || files == 0 || len(found) != 0 {
		t.Errorf("%d files, %q, %v", files, found, err)
	}
	planted := fstest.MapFS{
		"a.go":      {Data: []byte("package nameplate\n\nimport (\n\t\"strings\"\n\n\t\"golang.org/x/sys/cpu\"\n)\n")},
		"a_test.go": {Data: []byte("package nameplate\n\nimport \"golang.org/x/mod/semver\"\n")},
	}
	found, _, err = outside(planted)
	if want := []string{"a.go imports golang.org/x/sys/cpu"}; err != nil || !slices.Equal(found, want) {
		t.Errorf("a planted import: %q, %v, want %q", found, err, want)
	}
}

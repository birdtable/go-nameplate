package notify_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strconv"
	"testing"
)

const registryPath = "golang.org/x/sys/windows/registry"

// otherRoots returns each place of a file where the registry is asked for anything but the user's own part. A
// call starts from registry.CURRENT_USER, written out, and no function or type of the package stands outside
// one: a root is a number, so a variable or a conversion can hold any.
func otherRoots(t *testing.T, name string, source any) []string {
	t.Helper()
	set := token.NewFileSet()
	file, err := parser.ParseFile(set, name, source, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, spec := range file.Imports {
		if path, err := strconv.Unquote(spec.Path.Value); err != nil || path == registryPath && spec.Name != nil {
			found = append(found, set.Position(spec.Pos()).String()+": another name for the package")
		}
	}
	of := func(node ast.Node) string {
		if s, ok := node.(*ast.SelectorExpr); ok {
			if from, ok := s.X.(*ast.Ident); ok && from.Name == "registry" {
				return s.Sel.Name
			}
		}
		return ""
	}
	good := map[ast.Node]bool{}
	ast.Inspect(file, func(node ast.Node) bool {
		if call, ok := node.(*ast.CallExpr); ok && len(call.Args) > 0 && of(call.Args[0]) == "CURRENT_USER" {
			good[call.Fun] = true
		}
		plain := []string{"", "CURRENT_USER", "SET_VALUE", "QUERY_VALUE", "ErrNotExist"}
		if used := of(node); !good[node] && !slices.Contains(plain, used) {
			found = append(found, set.Position(node.Pos()).String()+": registry."+used)
		}
		return true
	})
	return found
}

// What it costs when this fails: a program that runs as administrator writes or deletes what belongs to every
// user of the machine.
func TestTheRegistryIsTheUsersAlone(t *testing.T) {
	t.Parallel()
	if found := otherRoots(t, "key_windows.go", nil); len(found) > 0 {
		t.Errorf("not from registry.CURRENT_USER: %q", found)
	}
	const open = `, "a", registry.QUERY_VALUE)`
	for body, want := range map[string]int{
		`registry.OpenKey(registry.CURRENT_USER` + open:                     0,
		`registry.OpenKey(0x80000002` + open:                                1,
		`registry.OpenKey(registry.LOCAL_MACHINE` + open:                    2,
		`registry.OpenKey(registry.CURRENT_USER+1` + open:                   1,
		`var root registry.Key = 0x80000002; registry.DeleteKey(root, "a")`: 2,
		`open := registry.OpenKey; open(0x80000002` + open:                  1,
	} {
		source := "package p\n\nimport \"" + registryPath + "\"\n\nfunc f() { " + body + " }\n"
		if found := otherRoots(t, "case.go", source); len(found) != want {
			t.Errorf("%s: found %q, want %d", body, found, want)
		}
	}
	renamed := "package p\n\nimport r \"" + registryPath + "\"\n\nfunc f() { r.DeleteKey(0x80000002, \"a\") }\n"
	if found := otherRoots(t, "case.go", renamed); len(found) != 1 {
		t.Errorf("the package under another name: found %q, want 1", found)
	}
}

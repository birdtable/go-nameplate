// Package sign signs a macOS app ad hoc, on any system.
//
// Built on: rcodesign, which the caller has pinned and fetched, and go-files for the folder it works in.
// Adds: a folder of its own for each run, and a look at what comes back.
// Configured by: the caller, who gives the path of rcodesign.
//
// An ad hoc signature names nobody. macOS asks for one before it runs a program on Apple's processors,
// and that is all it is for.
package sign

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"time"

	"github.com/birdtable/go-files/confine"
	"github.com/birdtable/go-files/scratch"
	"github.com/birdtable/go-nameplate/internal/tool"
)

const (
	// prefix begins the name of each folder this package works in.
	prefix = ".nameplate-"
	// mostFile is far above any program, and a limit on what is read back.
	mostFile   = 1 << 30
	mostOutput = 1 << 20
	timeout    = 5 * time.Minute
)

// File is one file of an app.
type File struct {
	// Name is the path below the folder the app is in, with /, and clean.
	Name string
	// Program says that the file is one to run.
	Program bool
	Body    []byte
}

// App signs the app, a folder whose name ends in .app, and every app inside it. files are all that it
// holds. It returns what it holds afterwards, sorted by name: the same files, the programs with their
// signatures, and each app's seal. The work is done in a new folder inside work, which is gone when App returns.
// One that a killed run left there is removed first.
func App(ctx context.Context, rcodesign, work, app string, files []File) (_ []File, err error) {
	root, err := os.OpenRoot(work)
	if err != nil {
		return nil, fmt.Errorf("sign: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	if _, err := scratch.Sweep(root, prefix, scratch.Options{}); err != nil {
		return nil, fmt.Errorf("sign: remove what a killed run left: %w", err)
	}
	folder, err := scratch.Make(root, prefix)
	if err != nil {
		return nil, fmt.Errorf("sign: make a folder to work in: %w", err)
	}
	defer func() { err = errors.Join(err, folder.Remove()) }()
	inside, err := root.OpenRoot(folder.Name())
	if err != nil {
		return nil, fmt.Errorf("sign: %w", err)
	}
	defer func() { err = errors.Join(err, inside.Close()) }()
	return signIn(ctx, rcodesign, inside, app, files)
}

// signIn works in two folders: the tree that is signed, and an empty one that is rcodesign's home, where
// it finds no settings.
func signIn(ctx context.Context, rcodesign string, folder *os.Root, app string, files []File) (_ []File, err error) {
	for _, name := range []string{"home", "tree"} {
		if err := folder.Mkdir(name, 0o700); err != nil {
			return nil, fmt.Errorf("sign: %w", err)
		}
	}
	tree, err := folder.OpenRoot("tree")
	if err != nil {
		return nil, fmt.Errorf("sign: %w", err)
	}
	defer func() { err = errors.Join(err, tree.Close()) }()
	if err := put(tree, files); err != nil {
		return nil, err
	}
	place, err := filepath.Abs(folder.Name())
	if err != nil {
		return nil, fmt.Errorf("sign: %w", err)
	}
	if _, err := tool.Run(ctx, tool.Call{
		Path:       rcodesign,
		Args:       []string{"sign", filepath.Join(place, "tree", filepath.FromSlash(app))},
		Home:       filepath.Join(place, "home"),
		Timeout:    timeout,
		MostOutput: mostOutput,
	}); err != nil {
		return nil, fmt.Errorf("sign: %w", err)
	}
	return take(tree, files)
}

func put(tree *os.Root, files []File) error {
	for _, file := range files {
		name, mode := filepath.FromSlash(file.Name), fs.FileMode(0o600)
		if file.Program {
			mode = 0o700
		}
		if err := tree.MkdirAll(filepath.Dir(name), 0o700); err != nil {
			return fmt.Errorf("sign: %w", err)
		}
		if err := tree.WriteFile(name, file.Body, mode); err != nil {
			return fmt.Errorf("sign: %w", err)
		}
	}
	return nil
}

// take reads the tree back. What is a program stays one, whatever its mode on this machine is now, and
// no other file becomes one.
func take(tree *os.Root, files []File) ([]File, error) {
	programs := map[string]bool{}
	for _, file := range files {
		programs[file.Name] = file.Program
	}
	var signed []File
	err := fs.WalkDir(tree.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		body, err := confine.ReadCapped(tree, filepath.FromSlash(path.Clean(name)), mostFile)
		if err != nil {
			return fmt.Errorf("read %s back: %w", name, err)
		}
		signed = append(signed, File{Name: name, Program: programs[name], Body: body})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("sign: %w", err)
	}
	return signed, nil
}

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/birdtable/go-files/confine"

	"github.com/birdtable/go-nameplate"
	"github.com/birdtable/go-nameplate/internal/draw"
)

const (
	dataName    = "nameplate.json"
	mostData    = 1 << 20
	mostDrawing = 4 << 20
)

// project is what every command reads first: a project's nameplate.json, and the drawing it names.
type project struct {
	nameplate nameplate.Nameplate
	drawing   draw.Drawing
}

// readProject reads the data file at that path, and the drawing beside it or below. No link is
// followed to either from the data file's folder on.
func readProject(path string) (_ project, err error) {
	folder, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return project{}, fmt.Errorf("open the folder of %s: %w", path, err)
	}
	defer func() { err = errors.Join(err, folder.Close()) }()
	data, err := confine.ReadCapped(folder, filepath.Base(path), mostData)
	if err != nil {
		return project{}, fmt.Errorf("read %s: %w", path, err)
	}
	plate, err := nameplate.Parse(data)
	if err != nil {
		return project{}, fmt.Errorf("%s: %w", path, err)
	}
	svg, err := confine.ReadCapped(folder, filepath.FromSlash(plate.Drawing), mostDrawing)
	if err != nil {
		return project{}, fmt.Errorf("read the drawing that %s names: %w", path, err)
	}
	drawing, err := draw.Parse(svg)
	if err != nil {
		return project{}, fmt.Errorf("%s: %w", plate.Drawing, err)
	}
	return project{nameplate: plate, drawing: drawing}, nil
}

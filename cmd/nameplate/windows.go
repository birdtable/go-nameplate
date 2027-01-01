package main

import (
	"bytes"
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/birdtable/go-nameplate/internal/winexe"
)

// isZip says whether an archive is a Windows release's zip. Every other archive is taken for the tar.gz
// of a macOS release.
func isZip(path string) bool { return strings.EqualFold(filepath.Ext(path), ".zip") }

// windowsRelease is what the programs of a zip are to show. resvg is an absolute path.
func windowsRelease(ctx context.Context, read project, version, resvg string) winexe.Release {
	return winexe.Release{Plate: read.nameplate, Version: version, Pictures: func(size int) ([]byte, error) {
		return read.drawing.PNG(ctx, resvg, size)
	}}
}

// packZip returns the packed zip's bytes, read back and checked.
func packZip(content []byte, release winexe.Release) ([]byte, error) {
	var packed bytes.Buffer
	if err := winexe.PackZip(&packed, bytes.NewReader(content), int64(len(content)), release); err != nil {
		return nil, fmt.Errorf("pack: %w", err)
	}
	if err := checkZip(packed.Bytes(), release); err != nil {
		return nil, fmt.Errorf("what was packed is not good, and nothing is replaced: %w", err)
	}
	return packed.Bytes(), nil
}

func checkZip(content []byte, release winexe.Release) error {
	if err := winexe.CheckZip(bytes.NewReader(content), int64(len(content)), release); err != nil {
		return fmt.Errorf("check: %w", err)
	}
	return nil
}

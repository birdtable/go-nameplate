package main

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-nameplate/internal/sample"
)

const zipName = "demo_windows_amd64.zip"

// zipped makes a project and a release's zip with its checksum file.
func zipped(t *testing.T) built {
	t.Helper()
	var file bytes.Buffer
	archive := zip.NewWriter(&file)
	// In this order every time: the same input is the same bytes.
	for _, name := range []string{"demo.exe", "demo-engine.exe"} {
		w, err := archive.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(sample.Windows(name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	folder := t.TempDir()
	b := built{data: writeProject(t, goodData, goodDrawing), archive: filepath.Join(folder, zipName), sums: filepath.Join(folder, "checksums.txt")}
	put(t, b.archive, file.Bytes())
	put(t, b.sums, []byte(otherLine+zipLine(file.Bytes())))
	return b
}

func zipLine(content []byte) string {
	return strings.Replace(lineOf(content), archiveName, zipName, 1)
}

// What it costs when this fails: a Windows release goes out without its names, or its checksum file does
// not fit the zip.
func TestPackAndCheckTakeAWindowsZip(t *testing.T) {
	t.Parallel()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var packed [2][]byte
	for i := range packed {
		b := zipped(t)
		old := read(t, b.archive)
		code, _, errOut := call(t, "pack", "--data", b.data, "--version", "v1.2.3", "--checksums", b.sums, "--resvg", self, b.archive)
		if code != exitGood {
			t.Fatalf("pack = %d, %s", code, errOut)
		}
		packed[i] = read(t, b.archive)
		if bytes.Equal(packed[i], old) {
			t.Error("pack left the zip as it was")
		}
		if got, want := string(read(t, b.sums)), otherLine+zipLine(packed[i]); got != want {
			t.Errorf("the checksum file is %q, want %q", got, want)
		}
		check := []string{"check", "--data", b.data, "--checksums", b.sums, "--resvg", self, "--version"}
		if code, _, errOut := call(t, append(check, "v1.2.3", b.archive)...); code != exitGood {
			t.Errorf("check = %d, %s", code, errOut)
		}
		if code, _, errOut := call(t, append(check, "v1.2.4", b.archive)...); code != exitRed {
			t.Errorf("check of another version = %d, %s", code, errOut)
		}
	}
	if !bytes.Equal(packed[0], packed[1]) {
		t.Error("the same input gave other bytes")
	}
}

// What it costs when this fails: a wrong call does half of its work.
func TestACallThatLacksAToolChangesNothing(t *testing.T) {
	t.Parallel()
	b := zipped(t)
	old, sums := read(t, b.archive), read(t, b.sums)
	for says, args := range map[string][]string{
		"a zip needs --resvg":        {"check", "--data", b.data, "--version", "v1.2.3", b.archive},
		"a tar.gz needs --rcodesign": {"pack", "--data", b.data, "--version", "v1.2.3", "--checksums", b.sums, "--resvg", "resvg", "demo.tar.gz"},
	} {
		code, _, errOut := call(t, args...)
		if code != exitUsage || !strings.Contains(errOut, says) {
			t.Errorf("%s = %d, %q, want a wrong call that says %q", args[0], code, errOut, says)
		}
	}
	if !b.unchanged(t, old, sums) {
		t.Error("a wrong call changed a file")
	}
}

// What it costs when this fails: a zip that the check refuses is left in the release's place.
func TestAZipThatDoesNotReadBackIsNotWritten(t *testing.T) {
	t.Parallel()
	b := zipped(t)
	project, err := readProject(b.data)
	if err != nil {
		t.Fatal(err)
	}
	release := windowsRelease(t.Context(), project, "v1.2.3", "")
	// Packing asks for each size once; every later picture is another one, so the check finds another icon.
	asked := map[int]bool{}
	release.Pictures = func(size int) ([]byte, error) {
		picture := image.NewGray(image.Rect(0, 0, size, size))
		if asked[size] {
			picture.SetGray(0, 0, color.Gray{Y: 255})
		}
		asked[size] = true
		var file bytes.Buffer
		err := png.Encode(&file, picture)
		return file.Bytes(), err
	}
	if _, err := packZip(read(t, b.archive), release); err == nil || !strings.Contains(err.Error(), "what was packed is not good") {
		t.Errorf("packZip = %v, want what was packed refused", err)
	}
}

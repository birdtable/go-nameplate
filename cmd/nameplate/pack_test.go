package main

import (
	"bytes"
	"crypto/sha256"
	"debug/macho"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-nameplate/internal/archive"
	"github.com/birdtable/go-nameplate/internal/sample"
)

// TestMain lets this test binary stand in for resvg and for rcodesign: both are called by their path, with
// no variable of ours in the environment, so the arguments are what tells the uses apart.
func TestMain(m *testing.M) {
	if slices.Contains(os.Args, "--resources-dir") {
		os.Exit(drawsOne(os.Args, os.Stdout)) //nolint:forbidigo // cli.errors.3: the stand-in's own stream, read by the run that started it
	}
	if len(os.Args) == 3 && os.Args[1] == "sign" {
		os.Exit(signs(os.Args[2]))
	}
	os.Exit(m.Run())
}

func exitOf(err error) int {
	if err != nil {
		return 4
	}
	return 0
}

// must ends the stand-in, with the error on its stderr.
func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

// drawsOne stands in for resvg.
func drawsOne(args []string, out io.Writer) int {
	size := must(strconv.Atoi(args[slices.Index(args, "--width")+1]))
	return exitOf(png.Encode(out, image.NewGray(image.Rect(0, 0, size, size))))
}

// signs stands in for rcodesign. An identifier with "fails" makes it fail, and one with "forgets" makes it
// leave that program as it was.
func signs(app string) int {
	main := filepath.Join(app, "Contents")
	for _, contents := range append(must(filepath.Glob(filepath.Join(main, "Helpers", "*", "Contents"))), main) {
		info := must(os.ReadFile(filepath.Join(contents, "Info.plist")))
		_, rest, _ := strings.Cut(string(info), "<key>CFBundleIdentifier</key>\n\t<string>")
		identifier, _, _ := strings.Cut(rest, "</string>")
		if strings.Contains(identifier, "fails") {
			return 3
		}
		if strings.Contains(identifier, "forgets") {
			continue
		}
		if code := signOne(contents, identifier, info); code != 0 {
			return code
		}
	}
	return 0
}

func signOne(contents, identifier string, info []byte) int {
	picture := must(os.ReadFile(must(filepath.Glob(filepath.Join(contents, "Resources", "*.icns")))[0]))
	program := must(filepath.Glob(filepath.Join(contents, "MacOS", "*")))[0]
	seal, folder := sample.Seal(picture), filepath.Join(contents, "_CodeSignature")
	signed := sample.Sign(must(os.ReadFile(program)), sample.Signature{Identifier: identifier, Info: info, Seal: seal})
	return exitOf(errors.Join(
		os.Mkdir(folder, 0o700),
		os.WriteFile(filepath.Join(folder, "CodeResources"), seal, 0o600),
		os.WriteFile(program, signed, 0o700)))
}

const (
	archiveName = "demo_1.2.3_darwin_arm64.tar.gz"
	otherLine   = "1111111111111111111111111111111111111111111111111111111111111111  demo_1.2.3_linux_arm64.tar.gz\n"
)

// built is what a build tool leaves: a folder with one macOS archive and a checksum file.
type built struct{ data, archive, sums string }

func build(t *testing.T, data string) built {
	t.Helper()
	at := time.Unix(1_700_000_000, 0)
	var file bytes.Buffer
	if err := archive.Write(&file, []archive.Entry{
		{Name: "LICENSE", Kind: archive.File, Mode: 0o644, Time: at, Body: []byte("licence")},
		{Name: "demo", Kind: archive.File, Mode: 0o755, Time: at, Body: sample.Program(macho.CpuArm64, "main")},
		{Name: "demo-engine", Kind: archive.File, Mode: 0o755, Time: at, Body: sample.Program(macho.CpuArm64, "engine")},
	}); err != nil {
		t.Fatal(err)
	}
	folder := t.TempDir()
	b := built{data: writeProject(t, data, goodDrawing), archive: filepath.Join(folder, archiveName), sums: filepath.Join(folder, "checksums.txt")}
	put(t, b.archive, file.Bytes())
	put(t, b.sums, []byte(otherLine+lineOf(file.Bytes())))
	return b
}

func lineOf(content []byte) string {
	return fmt.Sprintf("%x  %s\n", sha256.Sum256(content), archiveName)
}

func put(t *testing.T, path string, content []byte) {
	t.Helper()
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) []byte {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return content
}

// pack calls the command pack for the release, with this test binary as both programs.
func (b built) pack(t *testing.T) (code int, out, errOut string) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return call(t, "pack", "--data", b.data, "--version", "v1.2.3", "--checksums", b.sums, "--resvg", self, "--rcodesign", self, b.archive)
}

func (b built) check(t *testing.T, version string) (code int, out, errOut string) {
	t.Helper()
	return call(t, "check", "--data", b.data, "--version", version, "--checksums", b.sums, b.archive)
}

// unchanged says whether the folder holds the archive and the checksum file as they were, and no more.
func (b built) unchanged(t *testing.T, oldArchive, oldSums []byte) bool {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(b.archive))
	if err != nil {
		t.Fatal(err)
	}
	return len(entries) == 2 && bytes.Equal(read(t, b.archive), oldArchive) && bytes.Equal(read(t, b.sums), oldSums)
}

// A release is packed in its place, twice to the same bytes, its line is written and no other, and check
// takes it. A packed one is not packed again.
func TestPackReplacesTheArchiveAndItsLine(t *testing.T) {
	t.Parallel()
	var packed [][]byte
	for range 2 {
		b := build(t, goodData)
		if code, out, errOut := b.pack(t); code != exitGood || !strings.Contains(out, "packed: ") {
			t.Fatalf("pack: exit %d, stdout %q, stderr %q", code, out, errOut)
		}
		content := read(t, b.archive)
		packed = append(packed, content)
		if got, want := string(read(t, b.sums)), otherLine+lineOf(content); got != want {
			t.Errorf("the checksum file is\n%s\nwant\n%s", got, want)
		}
		if code, out, errOut := b.check(t, "v1.2.3"); code != exitGood || !strings.Contains(out, "1 archives") {
			t.Errorf("check: exit %d, stdout %q, stderr %q", code, out, errOut)
		}
		sums := read(t, b.sums)
		if code, _, errOut := b.pack(t); code != exitRed || !strings.Contains(errOut, "already") || !b.unchanged(t, content, sums) {
			t.Errorf("pack again: exit %d, stderr %q", code, errOut)
		}
	}
	if !bytes.Equal(packed[0], packed[1]) {
		t.Error("two packings gave two archives")
	}
}

// What it costs when this fails: a release is replaced by one that is broken, or by one that was made from
// another file than the build tool wrote.
func TestAPackThatFailsChangesNothing(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, data string
		change     func(t *testing.T, b built)
		says       string
	}{
		{"the signer fails", strings.Replace(goodData, "demo.engine", "demo.fails", 1), nil, "ended with 3"},
		{"the signer forgets a program", strings.Replace(goodData, "demo.engine", "demo.forgets", 1), nil, "nothing is replaced"},
		{"a part is not in the archive", strings.Replace(goodData, "demo-engine", "demo-store", 1), nil, `no program "demo-store"`},
		{"the archive is another one", goodData, func(t *testing.T, b built) {
			t.Helper()
			put(t, b.archive, append(read(t, b.archive), 0))
		}, "it is not the file that its checksum is for"},
		{"there is no line for it", goodData, func(t *testing.T, b built) {
			t.Helper()
			put(t, b.sums, []byte(otherLine))
		}, "no sha256 line"},
	} {
		b := build(t, c.data)
		if c.change != nil {
			c.change(t, b)
		}
		oldArchive, oldSums := read(t, b.archive), read(t, b.sums)
		code, out, errOut := b.pack(t)
		if code != exitRed || out != "" || !strings.Contains(errOut, c.says) {
			t.Errorf("%s: exit %d, stdout %q, stderr %q, want %q", c.name, code, out, errOut, c.says)
		}
		if !b.unchanged(t, oldArchive, oldSums) {
			t.Errorf("%s: the release's folder changed", c.name)
		}
	}
}

// What it costs when this fails: a release goes out under another version, or after somebody changed it.
func TestCheckRefusesAReleaseThatIsNotTheOnePacked(t *testing.T) {
	t.Parallel()
	b := build(t, goodData)
	if code, _, errOut := b.check(t, "v1.2.3"); code != exitRed || !strings.Contains(errOut, "it is no link to") {
		t.Errorf("not packed: exit %d, stderr %q", code, errOut)
	}
	if code, _, errOut := b.pack(t); code != exitGood {
		t.Fatalf("pack: exit %d, stderr %q", code, errOut)
	}
	if code, _, errOut := b.check(t, "v1.2.4"); code != exitRed || !strings.Contains(errOut, "the version 1.2.4 give") {
		t.Errorf("another version: exit %d, stderr %q", code, errOut)
	}
	good := read(t, b.sums)
	for _, c := range []struct{ name, sums, says string }{
		{"another checksum", otherLine + lineOf(nil), "it is not the file that its checksum is for"},
		{"no line", otherLine, "no sha256 line"},
		{"an empty checksum file", "", "the checksum file is empty"},
	} {
		put(t, b.sums, []byte(c.sums))
		if code, _, errOut := b.check(t, "v1.2.3"); code != exitRed || !strings.Contains(errOut, c.says) {
			t.Errorf("%s: exit %d, stderr %q", c.name, code, errOut)
		}
	}
	put(t, b.sums, good)
	if code, _, errOut := call(t, "check", "--data", b.data, "--version", "v1.2.3", b.archive, b.archive+"x"); code != exitRed || !strings.Contains(errOut, archiveName+"x") {
		t.Errorf("one of two is missing: exit %d, stderr %q", code, errOut)
	}
}

// A version is a tag's three numbers; macOS takes no more than those.
func TestAVersionIsThreeNumbers(t *testing.T) {
	t.Parallel()
	for tag, want := range map[string]string{"v1.2.3": "1.2.3", "0.10.0": "0.10.0", "v1.2.3-rc.1": "1.2.3"} {
		if got, err := versionNumbers(tag); err != nil || got != want {
			t.Errorf("%q: %q, %v", tag, got, err)
		}
	}
	for _, tag := range []string{"", "v1.2", "1.2.3.4", "v01.2.3", "v1.2.3\n", "v1.2.3 ", "vv1.2.3", "latest"} {
		if got, err := versionNumbers(tag); !errors.Is(err, errVersion) {
			t.Errorf("%q: %q, %v", tag, got, err)
		}
	}
	b := build(t, goodData)
	if code, _, errOut := b.check(t, "latest"); code != exitUsage || !strings.Contains(errOut, "a version looks like") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
}

// Package machsign reads the signature inside a macOS program and holds it to the bytes it is for.
//
// Built on: debug/macho, and the layout of a signature in Apple's cs_blobs.h.
// Adds: whether the signature still fits the program, its Info.plist and its bundle's seal.
// Configured by: the caller, through Want.
//
// It says nothing of who signed. An ad hoc signature names nobody: anyone can make one.
package machsign

import (
	"bytes"
	"crypto/sha256"
	"debug/macho"
	"encoding/binary"
	"errors"
	"fmt"
)

// Want is what the signature must name and cover.
type Want struct {
	Identifier string
	// Info is the bundle's Info.plist, and Seal its CodeResources.
	Info, Seal []byte
}

const (
	loadCodeSignature = 0x1d

	magicSuperBlob     = 0xfade0cc0
	magicCodeDirectory = 0xfade0c02

	flagLinkerSigned = 0x20000

	hashSHA256 = 2

	// The special slots stand before the first page's digest, counted backwards.
	slotInfo = 1
	slotSeal = 3

	// directoryHead is the part of a code directory that every version has.
	directoryHead = 44
	// Page sizes are powers of two. Apple's tools write 4 KiB and 16 KiB.
	leastPageShift, mostPageShift = 12, 16
)

// IsProgram says whether the bytes are a macOS program, for one processor or several.
func IsProgram(program []byte) bool {
	slices, err := slicesOf(program)
	return err == nil && len(slices) > 0
}

// Check holds the signature of each processor's half of the program to want and to the program's own
// bytes. A program with no signature is an error, and so is one that only the linker signed.
func Check(program []byte, want Want) error {
	slices, err := slicesOf(program)
	if err != nil {
		return err
	}
	for _, slice := range slices {
		if err := checkSlice(slice, want); err != nil {
			return fmt.Errorf("%s: %w", slice.file.Cpu, err)
		}
	}
	return nil
}

type slice struct {
	file  *macho.File
	bytes []byte
}

func slicesOf(program []byte) ([]slice, error) {
	fat, err := macho.NewFatFile(bytes.NewReader(program))
	if errors.Is(err, macho.ErrNotFat) {
		one, err := sliceOf(program)
		if err != nil {
			return nil, err
		}
		return []slice{one}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("no macOS program: %w", err)
	}
	var all []slice
	for _, arch := range fat.Arches {
		part, ok := cut(program, uint64(arch.Offset), uint64(arch.Size))
		if !ok {
			return nil, errors.New("no macOS program: a processor's part lies outside the file")
		}
		one, err := sliceOf(part)
		if err != nil {
			return nil, err
		}
		all = append(all, one)
	}
	return all, nil
}

func sliceOf(program []byte) (slice, error) {
	file, err := macho.NewFile(bytes.NewReader(program))
	if err != nil {
		return slice{}, fmt.Errorf("no macOS program: %w", err)
	}
	if file.Type != macho.TypeExec {
		return slice{}, fmt.Errorf("no macOS program, but a Mach-O file of type %s", file.Type)
	}
	return slice{file: file, bytes: program}, nil
}

func checkSlice(s slice, want Want) error {
	start, signature, err := signatureOf(s)
	if err != nil {
		return err
	}
	directory, err := directoryOf(signature)
	if err != nil {
		return err
	}
	if directory.flags&flagLinkerSigned != 0 {
		return errors.New("only the linker signed it")
	}
	if directory.identifier != want.Identifier {
		return fmt.Errorf("it is signed as %q, and not as %q", directory.identifier, want.Identifier)
	}
	if !directory.holds(slotInfo, want.Info) {
		return errors.New("its signature is for another Info.plist")
	}
	if !directory.holds(slotSeal, want.Seal) {
		return errors.New("its signature is for another CodeResources")
	}
	return directory.checkPages(s.bytes, start)
}

// signatureOf returns where the signature begins, and the signature.
func signatureOf(s slice) (uint64, []byte, error) {
	for _, load := range s.file.Loads {
		raw := load.Raw()
		if len(raw) < 16 || s.file.ByteOrder.Uint32(raw) != loadCodeSignature {
			continue
		}
		start := uint64(s.file.ByteOrder.Uint32(raw[8:]))
		signature, ok := cut(s.bytes, start, uint64(s.file.ByteOrder.Uint32(raw[12:])))
		if !ok {
			return 0, nil, errors.New("its signature lies outside the file")
		}
		return start, signature, nil
	}
	return 0, nil, errors.New("it has no signature")
}

type directory struct {
	flags      uint32
	identifier string
	limit      uint64
	pageShift  uint8
	pages      uint64
	special    uint64
	digests    uint64 // where the first page's digest stands in raw
	raw        []byte
}

// directoryOf returns the signature's code directory with sha256 digests. One with sha1 can stand
// beside it for systems before macOS 10.12, and is not looked at.
func directoryOf(signature []byte) (directory, error) {
	broken := errors.New("its signature cannot be read")
	head, ok := cut(signature, 0, 12)
	if !ok || binary.BigEndian.Uint32(head) != magicSuperBlob {
		return directory{}, broken
	}
	for i := range uint64(binary.BigEndian.Uint32(head[8:])) {
		index, ok := cut(signature, 12+8*i, 8)
		if !ok {
			return directory{}, broken
		}
		at := uint64(binary.BigEndian.Uint32(index[4:]))
		blob, ok := cut(signature, at, directoryHead)
		if !ok || binary.BigEndian.Uint32(blob) != magicCodeDirectory {
			continue
		}
		if blob[37] != hashSHA256 {
			continue
		}
		whole, ok := cut(signature, at, uint64(binary.BigEndian.Uint32(blob[4:])))
		if !ok || len(whole) < directoryHead {
			return directory{}, broken
		}
		return parseDirectory(whole)
	}
	return directory{}, errors.New("its signature has no sha256 code directory")
}

func parseDirectory(raw []byte) (directory, error) {
	field := func(at int) uint64 { return uint64(binary.BigEndian.Uint32(raw[at:])) }
	d := directory{
		flags:     binary.BigEndian.Uint32(raw[12:]),
		digests:   field(16),
		special:   field(24),
		pages:     field(28),
		limit:     field(32),
		pageShift: raw[39],
		raw:       raw,
	}
	name, ok := cut(raw, field(20), uint64(len(raw))-min(field(20), uint64(len(raw))))
	end := bytes.IndexByte(name, 0)
	if !ok || end < 0 || raw[36] != sha256.Size || d.pageShift < leastPageShift || d.pageShift > mostPageShift {
		return directory{}, errors.New("its code directory cannot be read")
	}
	d.identifier = string(name[:end])
	return d, nil
}

// holds says whether the special slot has the digest of content.
func (d directory) holds(slot uint64, content []byte) bool {
	if slot > d.special || d.digests < slot*sha256.Size {
		return false
	}
	digest, ok := cut(d.raw, d.digests-slot*sha256.Size, sha256.Size)
	sum := sha256.Sum256(content)
	return ok && bytes.Equal(digest, sum[:])
}

// checkPages holds each page of the program, up to where its signature starts, to its digest.
func (d directory) checkPages(program []byte, start uint64) error {
	size := uint64(1) << d.pageShift
	if d.limit != start || d.pages != (start+size-1)/size {
		return errors.New("its signature covers another length than the program's")
	}
	for page := range d.pages {
		from := page * size
		code, inside := cut(program, from, min(size, start-from))
		digest, ok := cut(d.raw, d.digests+page*sha256.Size, sha256.Size)
		sum := sha256.Sum256(code)
		if !inside || !ok || !bytes.Equal(digest, sum[:]) {
			return fmt.Errorf("the program changed after it was signed, at byte %d or after", from)
		}
	}
	return nil
}

// cut returns size bytes from at, or false when they don't all lie inside.
func cut(from []byte, at, size uint64) ([]byte, bool) {
	length := uint64(len(from))
	if at > length || size > length-at {
		return nil, false
	}
	return from[at : at+size], true
}

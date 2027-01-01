// Package machsign reads the signature inside a macOS program and holds it to the bytes it is for.
//
// Built on: the layout of a program in Apple's loader.h and fat.h, and of a signature in its cs_blobs.h.
// debug/macho gives the names of the numbers, and reads nothing here: it is not made for a hostile file,
// and copies a program's symbols with no bound.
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

	// mostProcessors is far above the processors macOS ever ran on at one time.
	mostProcessors = 8
	fatHead        = 8
	fatPart        = 20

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
			return fmt.Errorf("%s: %w", slice.cpu, err)
		}
	}
	return nil
}

// slice is the program for one processor.
type slice struct {
	cpu   macho.Cpu
	from  uint64 // where it begins in the file
	bytes []byte
	count uint32 // how many load commands it says it has
	loads []byte // and their bytes
}

func slicesOf(program []byte) ([]slice, error) {
	head, ok := cut(program, 0, fatHead)
	if !ok || binary.BigEndian.Uint32(head) != macho.MagicFat {
		one, err := sliceOf(program)
		if err != nil {
			return nil, err
		}
		return []slice{one}, nil
	}
	count := uint64(binary.BigEndian.Uint32(head[4:]))
	if count == 0 || count > mostProcessors {
		return nil, fmt.Errorf("no macOS program: it says it is for %d processors", count)
	}
	var all []slice
	kinds := map[uint64]bool{}
	for i := range count {
		entry, ok := cut(program, fatHead+i*fatPart, fatPart)
		if !ok {
			return nil, errors.New("no macOS program: its list of processors is cut short")
		}
		// The processor and its variant together: arm64 and arm64e are two.
		kind := binary.BigEndian.Uint64(entry)
		if kinds[kind] {
			return nil, errors.New("no macOS program: it has one processor twice")
		}
		kinds[kind] = true
		one, err := partOf(program, entry, all)
		if err != nil {
			return nil, err
		}
		all = append(all, one)
	}
	return all, nil
}

// partOf returns the part of a file for several processors that the entry of its list names. It may share
// no byte with those before it.
func partOf(program, entry []byte, before []slice) (slice, error) {
	from, size := uint64(binary.BigEndian.Uint32(entry[8:])), uint64(binary.BigEndian.Uint32(entry[12:]))
	part, ok := cut(program, from, size)
	if !ok {
		return slice{}, errors.New("no macOS program: a processor's part lies outside the file")
	}
	for _, other := range before {
		if from < other.from+uint64(len(other.bytes)) && other.from < from+size {
			return slice{}, errors.New("no macOS program: the parts of two processors overlap")
		}
	}
	one, err := sliceOf(part)
	one.from = from
	return one, err
}

// sliceOf reads the head of a program for one processor. Every processor that macOS runs on today has the
// lowest byte of a number first, and a program for another is refused.
func sliceOf(program []byte) (slice, error) {
	head, ok := cut(program, 0, 28)
	if !ok {
		return slice{}, errors.New("no macOS program: it is too short")
	}
	field := func(at int) uint32 { return binary.LittleEndian.Uint32(head[at:]) }
	size := uint64(len(head))
	switch field(0) {
	case macho.Magic32:
	case macho.Magic64:
		size += 4
	default:
		return slice{}, errors.New("no macOS program: it does not begin like one")
	}
	if kind := macho.Type(field(12)); kind != macho.TypeExec {
		return slice{}, fmt.Errorf("no macOS program, but a Mach-O file of type %s", kind)
	}
	loads, ok := cut(program, size, uint64(field(20)))
	if !ok {
		return slice{}, errors.New("no macOS program: its load commands lie outside the file")
	}
	return slice{cpu: macho.Cpu(field(4)), bytes: program, count: field(16), loads: loads}, nil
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
	rest := s.loads
	// Each turn takes eight bytes or more off rest, or ends, whatever the count says.
	for range s.count {
		head, ok := cut(rest, 0, 8)
		if !ok {
			return 0, nil, errors.New("its load commands cannot be read")
		}
		size := uint64(binary.LittleEndian.Uint32(head[4:]))
		load, ok := cut(rest, 0, size)
		if !ok || size < 8 {
			return 0, nil, errors.New("its load commands cannot be read")
		}
		rest = rest[size:]
		if len(load) < 16 || binary.LittleEndian.Uint32(load) != loadCodeSignature {
			continue
		}
		start := uint64(binary.LittleEndian.Uint32(load[8:]))
		signature, ok := cut(s.bytes, start, uint64(binary.LittleEndian.Uint32(load[12:])))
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

package machsign_test

import (
	"bytes"
	"debug/macho"
	"encoding/binary"
	"strings"
	"testing"

	"github.com/birdtable/go-nameplate/internal/machsign"
	"github.com/birdtable/go-nameplate/internal/sample"
)

func want() machsign.Want {
	return machsign.Want{Identifier: "example.demo", Info: []byte("info"), Seal: []byte("seal")}
}

func signature() sample.Signature {
	w := want()
	return sample.Signature{Identifier: w.Identifier, Info: w.Info, Seal: w.Seal}
}

func signed(cpu macho.Cpu) []byte { return sample.Sign(sample.Program(cpu, "hello"), signature()) }

// put returns the program with a big-endian number written at that place.
func put(program []byte, at int, value uint32) []byte {
	changed := bytes.Clone(program)
	binary.BigEndian.PutUint32(changed[at:], value)
	return changed
}

// little is put for the numbers of a program's own head, which have their lowest byte first.
func little(program []byte, at int, values ...uint32) []byte {
	changed := bytes.Clone(program)
	for i, value := range values {
		binary.LittleEndian.PutUint32(changed[at+4*i:], value)
	}
	return changed
}

// A signature that fits is good, for one processor and for each of two.
func TestCheckTakesASignatureThatFits(t *testing.T) {
	t.Parallel()
	for name, program := range map[string][]byte{
		"one processor":  signed(macho.CpuArm64),
		"two processors": sample.Universal(signed(macho.CpuArm64), signed(macho.CpuAmd64)),
	} {
		if err := machsign.Check(program, want()); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if !machsign.IsProgram(program) {
			t.Errorf("%s: it is no program", name)
		}
	}
}

// What it costs when this fails: a release goes out that macOS kills at its start.
func TestCheckRefusesASignatureThatDoesNotFit(t *testing.T) {
	t.Parallel()
	good, plain := signed(macho.CpuArm64), sample.Program(macho.CpuArm64, "hello")
	byLinker := signature()
	byLinker.Linker = true
	library := bytes.Clone(good)
	binary.LittleEndian.PutUint32(library[12:], uint32(macho.TypeDylib))
	const directory = sample.CodeSize + 20
	two := sample.Universal(good, signed(macho.CpuAmd64))
	// A second load command, LC_SYMTAB, with symbols and names far outside the file. Who reads it fails on
	// it, and who doesn't comes as far as the digests of the pages.
	symbols := little(little(good, 16, 2, 16+24), 32+16, 0x2, 24, 1<<30, 1<<20, 1<<30, 1<<20)
	for _, c := range []struct {
		name    string
		program []byte
		want    machsign.Want
		says    string
	}{
		{"no program", []byte("#!/bin/sh\n"), want(), "no macOS program"},
		{"a file that begins like no program", bytes.Repeat([]byte("text"), 20), want(), "does not begin like one"},
		{"a program with the highest byte first", put(good, 0, macho.Magic64), want(), "does not begin like one"},
		{"load commands longer than the file", little(good, 20, 1<<30), want(), "load commands lie outside the file"},
		{"a load command of no length", little(good, 36, 0), want(), "load commands cannot be read"},
		{"more load commands than there are", little(plain, 16, 1), want(), "load commands cannot be read"},
		{"no load command", little(good, 16, 0), want(), "it has no signature"},
		{"symbols that are not there", symbols, want(), "changed after it was signed, at byte 0"},
		{"no processor", put(two, 4, 0), want(), "it is for 0 processors"},
		{"too many processors", put(two, 4, 9), want(), "it is for 9 processors"},
		{"a list of processors that is cut short", two[:8], want(), "its list of processors is cut short"},
		{"a processor twice", sample.Universal(good, good), want(), "one processor twice"},
		{"two processors' parts that overlap", put(two, 36, binary.BigEndian.Uint32(two[16:])+1), want(), "two processors overlap"},
		{"a library", library, want(), "a Mach-O file of type"},
		{"no signature", plain, want(), "it has no signature"},
		{"the linker's signature", sample.Sign(plain, byLinker), want(), "only the linker signed it"},
		{"another identifier", good, machsign.Want{Identifier: "example.other", Info: want().Info, Seal: want().Seal}, `signed as "example.demo"`},
		{"another Info.plist", good, machsign.Want{Identifier: "example.demo", Info: []byte("x"), Seal: want().Seal}, "another Info.plist"},
		{"another seal", good, machsign.Want{Identifier: "example.demo", Info: want().Info, Seal: []byte("x")}, "another CodeResources"},
		{"a shorter length", put(good, directory+32, sample.CodeSize-1), want(), "covers another length"},
		{"fewer pages", put(good, directory+28, 2), want(), "covers another length"},
		{"no sha256 directory", put(good, directory, 0), want(), "no sha256 code directory"},
		{"pages of no size that is known", put(good, directory+36, 0x20020063), want(), "its code directory cannot be read"},
		{"no blob", put(good, sample.CodeSize, 0), want(), "its signature cannot be read"},
		{"cut short", good[:len(good)-1], want(), "its signature lies outside the file"},
		{"a processor's part that is longer than the file", put(two, 20, 1<<30), want(), "lies outside the file"},
		{"one processor of two has none", sample.Universal(good, sample.Program(macho.CpuAmd64, "hello")), want(), "CpuAmd64: it has no signature"},
	} {
		if err := machsign.Check(c.program, c.want); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v, want an error with %q", c.name, err, c.says)
		}
	}
}

// Every byte of the program is covered: one that changed is found, wherever it is.
func TestCheckFindsEveryChangedByteOfTheProgram(t *testing.T) {
	t.Parallel()
	program := signed(macho.CpuArm64)
	for at := range sample.CodeSize {
		program[at] ^= 1
		if err := machsign.Check(program, want()); err == nil {
			t.Fatalf("byte %d changed, and nothing was said", at)
		}
		program[at] ^= 1
	}
}

// A signature comes from an archive that may be hostile: no byte of it makes Check panic.
func TestABrokenSignatureIsNeverAPanic(t *testing.T) {
	t.Parallel()
	program := signed(macho.CpuArm64)
	for at := sample.CodeSize; at < len(program); at++ {
		was := program[at]
		for _, value := range []byte{0, 0x7f, 0xff} {
			program[at] = value
			_ = machsign.Check(program, want())
		}
		program[at] = was
		if err := machsign.Check(program[:at], want()); err == nil {
			t.Errorf("cut at byte %d, and nothing was said", at)
		}
	}
}

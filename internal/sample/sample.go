// Package sample makes small macOS programs, and signatures that fit them, for this module's tests. The
// lint keeps it out of every other file.
//
// Built on: the layout of a Mach-O file and of a signature in it.
// Adds: programs on any system, with no compiler for macOS.
// Configured by: the test.
package sample

import (
	"bytes"
	"crypto/sha256"
	"debug/macho"
	"encoding/base64"
	"encoding/binary"
	"math"
	"strings"
)

const (
	headSize = 32
	loadSize = 16
	page     = 4096
	// CodeSize is how long a Program is before it is signed: two pages and a part of a third.
	CodeSize = 2*page + 1616

	directoryHead = 44
	specials      = 3
)

// Program returns a program for one processor, with no signature. Another text is another program.
func Program(cpu macho.Cpu, text string) []byte {
	program := make([]byte, CodeSize)
	binary.LittleEndian.PutUint32(program[0:], macho.Magic64)
	binary.LittleEndian.PutUint32(program[4:], uint32(cpu))
	binary.LittleEndian.PutUint32(program[12:], uint32(macho.TypeExec))
	copy(program[headSize+loadSize:], strings.Repeat(text+"\n", CodeSize/(len(text)+1)))
	return program
}

// Signature is what Sign writes.
type Signature struct {
	Identifier string
	Info, Seal []byte
	// Linker marks it as one that only the linker made.
	Linker bool
}

// Sign returns a Program with that signature.
func Sign(program []byte, s Signature) []byte {
	identifier := append([]byte(s.Identifier), 0)
	pages := (CodeSize + page - 1) / page
	digests := directoryHead + len(identifier) + specials*sha256.Size
	length := digests + pages*sha256.Size
	const blobHead = 20

	signed := bytes.Clone(program[:CodeSize])
	binary.LittleEndian.PutUint32(signed[16:], 1)
	binary.LittleEndian.PutUint32(signed[20:], loadSize)
	for i, value := range []int{0x1d, loadSize, CodeSize, blobHead + length} {
		binary.LittleEndian.PutUint32(signed[headSize+4*i:], number(value))
	}

	flags := 0x2
	if s.Linker {
		flags |= 0x20000
	}
	blob := make([]byte, blobHead+directoryHead)
	for i, value := range []int{0xfade0cc0, blobHead + length, 1, 0, blobHead} {
		binary.BigEndian.PutUint32(blob[4*i:], number(value))
	}
	head := blob[blobHead:]
	for i, value := range []int{0xfade0c02, length, 0x20400, flags, digests, directoryHead, specials, pages, CodeSize} {
		binary.BigEndian.PutUint32(head[4*i:], number(value))
	}
	head[36], head[37], head[39] = sha256.Size, 2, 12

	blob = append(blob, identifier...)
	info, seal := sha256.Sum256(s.Info), sha256.Sum256(s.Seal)
	blob = append(blob, seal[:]...)
	blob = append(blob, make([]byte, sha256.Size)...)
	blob = append(blob, info[:]...)
	for from := 0; from < CodeSize; from += page {
		digest := sha256.Sum256(signed[from:min(from+page, CodeSize)])
		blob = append(blob, digest[:]...)
	}
	return append(signed, blob...)
}

// Universal returns one file with a program for each of several processors.
func Universal(programs ...[]byte) []byte {
	file := make([]byte, page)
	binary.BigEndian.PutUint32(file[0:], macho.MagicFat)
	binary.BigEndian.PutUint32(file[4:], number(len(programs)))
	for i, program := range programs {
		for j, value := range []uint32{binary.LittleEndian.Uint32(program[4:]), 0, number(len(file)), number(len(program)), 12} {
			binary.BigEndian.PutUint32(file[8+20*i+4*j:], value)
		}
		file = append(file, program...)
		file = append(file, make([]byte, page-len(file)%page)...)
	}
	return file
}

// Seal returns a CodeResources file with the digests of those files.
func Seal(files ...[]byte) []byte {
	var seal strings.Builder
	seal.WriteString(`<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict>`)
	for _, file := range files {
		digest := sha256.Sum256(file)
		seal.WriteString("<key>file</key><data>" + base64.StdEncoding.EncodeToString(digest[:]) + "</data>")
	}
	seal.WriteString("</dict></plist>\n")
	return []byte(seal.String())
}

// number returns n as the four bytes' number that these files hold. What is here is far below the most.
func number(n int) uint32 {
	if n < 0 || n > math.MaxUint32 {
		return 0
	}
	return uint32(n)
}

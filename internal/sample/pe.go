package sample

import (
	"debug/pe"
	"encoding/binary"
)

// Windows returns a 64-bit Windows program of one section and no resources. It does not run. Another
// text, of at most 512 bytes, is another program.
func Windows(text string) []byte {
	const (
		align = 512
		// The headers start behind a stub of 64 bytes and the signature.
		file     = 64 + 4
		optional = file + 20
		section  = optional + 240
	)
	program := make([]byte, 2*align)
	put16 := func(at int, value uint16) { binary.LittleEndian.PutUint16(program[at:], value) }
	put32 := func(at int, value uint32) { binary.LittleEndian.PutUint32(program[at:], value) }
	copy(program, "MZ")
	put32(0x3c, 64)
	copy(program[64:], "PE\x00\x00")
	put16(file, pe.IMAGE_FILE_MACHINE_AMD64)
	put16(file+2, 1) // one section
	put16(file+16, section-optional)
	put16(file+18, pe.IMAGE_FILE_EXECUTABLE_IMAGE|pe.IMAGE_FILE_LARGE_ADDRESS_AWARE)
	put16(optional, 0x20b)
	put32(optional+4, align)     // the size of its code
	put32(optional+32, 8*align)  // the section alignment
	put32(optional+36, align)    // the file alignment
	put16(optional+48, 6)        // the Windows it needs
	put32(optional+56, 16*align) // its size in memory
	put32(optional+60, align)    // the size of its headers
	put16(optional+68, pe.IMAGE_SUBSYSTEM_WINDOWS_CUI)
	put32(optional+108, 16) // the data directories
	copy(program[section:], ".text")
	put32(section+8, align)
	put32(section+12, 8*align)
	put32(section+16, align)
	put32(section+20, align)
	put32(section+36, pe.IMAGE_SCN_CNT_CODE)
	copy(program[align:], text)
	return program
}

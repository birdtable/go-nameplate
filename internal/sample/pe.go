package sample

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
)

// Windows returns a 64-bit Windows program of one section and no resources. It does not run. Another
// text, of at most 512 bytes, is another program.
func Windows(text string) []byte {
	const align = 512
	var file bytes.Buffer
	stub := make([]byte, 64)
	copy(stub, "MZ")
	stub[0x3c] = 64
	file.Write(stub)
	file.WriteString("PE\x00\x00")
	headers := []any{
		pe.FileHeader{Machine: pe.IMAGE_FILE_MACHINE_AMD64, NumberOfSections: 1, SizeOfOptionalHeader: 240, Characteristics: 0x22},
		pe.OptionalHeader64{
			Magic: 0x20b, SizeOfCode: align, SectionAlignment: 8 * align, FileAlignment: align,
			MajorSubsystemVersion: 6, SizeOfImage: 16 * align, SizeOfHeaders: align, Subsystem: 3, NumberOfRvaAndSizes: 16,
		},
		pe.SectionHeader32{
			Name: [8]uint8{'.', 't', 'e', 'x', 't'}, VirtualSize: align, VirtualAddress: 8 * align,
			SizeOfRawData: align, PointerToRawData: align, Characteristics: pe.IMAGE_SCN_CNT_CODE,
		},
	}
	for _, header := range headers {
		// A buffer takes every write, and each header has a fixed size.
		if err := binary.Write(&file, binary.LittleEndian, header); err != nil {
			panic(err)
		}
	}
	program := make([]byte, 2*align)
	copy(program, file.Bytes())
	copy(program[align:], text)
	return program
}

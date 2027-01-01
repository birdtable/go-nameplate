package winexe

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"errors"
	"fmt"
)

// The bounds on a program's resources. A directory can point at another more than once, and many entries
// at one name, so a small file can name far more than it holds: the walk counts what it visits, not what
// the file's size is.
const (
	maxResources     = 4096
	maxResourceBytes = 64 << 20
	directories      = 16
	// The file alignments the PE format allows.
	minAlignment    = 512
	maxAlignment    = 64 << 10
	fileHeaderBytes = 20
)

// preflight refuses a file whose headers or resource tree would make the reader or the writer of them
// take memory or time out of proportion, before they see them.
func preflight(exe []byte) (err error) {
	defer recovered(&err)
	h, err := readHeaders(exe)
	if err != nil {
		return err
	}
	if err := sectionsInFile(h.sections, uint64(len(exe))); err != nil {
		return err
	}
	resources := h.dirs[pe.IMAGE_DIRECTORY_ENTRY_RESOURCE]
	if resources.VirtualAddress == 0 {
		// The reader takes a directory with a size and no address for one at address 0.
		if resources.Size != 0 {
			return errors.New("the program is damaged: its resources have a size and no address")
		}
		return nil
	}
	for _, s := range h.sections {
		if s.VirtualAddress == resources.VirtualAddress {
			tree := resourceTree{data: exe[s.PointerToRawData : uint64(s.PointerToRawData)+uint64(s.SizeOfRawData)]}
			return tree.walk(0, 0)
		}
	}
	return errors.New("the program is damaged: its resources are in no section")
}

// headers are what preflight needs of a program, and no more.
type headers struct {
	dirs     []pe.DataDirectory
	sections []pe.SectionHeader32
}

// readHeaders reads the file header, the optional header and the section headers. It does not use
// pe.NewFile, which also copies every symbol's name and every section's relocations before anything
// can be bounded: a file of a megabyte can name gigabytes of both.
func readHeaders(exe []byte) (headers, error) {
	var none headers
	if len(exe) < 64 || string(exe[:2]) != "MZ" {
		return none, errors.New("not a program Windows can run: it does not start as one")
	}
	at := uint64(binary.LittleEndian.Uint32(exe[0x3c:]))
	if at+4 > uint64(len(exe)) || string(exe[at:at+4]) != "PE\x00\x00" {
		return none, errors.New("not a program Windows can run: it has no PE signature")
	}
	r := bytes.NewReader(exe[at+4:])
	var file pe.FileHeader
	if err := binary.Read(r, binary.LittleEndian, &file); err != nil {
		return none, fmt.Errorf("the program is damaged: its file header is cut short: %w", err)
	}
	optional := at + 4 + fileHeaderBytes
	dirs, err := dataDirectories(exe[optional:])
	if err != nil {
		return none, err
	}
	table := min(optional+uint64(file.SizeOfOptionalHeader), uint64(len(exe)))
	sections := make([]pe.SectionHeader32, file.NumberOfSections)
	if err := binary.Read(bytes.NewReader(exe[table:]), binary.LittleEndian, sections); err != nil {
		return none, fmt.Errorf("the program is damaged: its section table is cut short: %w", err)
	}
	return headers{dirs: dirs, sections: sections}, nil
}

// dataDirectories is the program's directories, once its optional header's numbers are ones the writer
// can take.
func dataDirectories(optional []byte) ([]pe.DataDirectory, error) {
	var magic uint16
	if len(optional) >= 2 {
		magic = binary.LittleEndian.Uint16(optional)
	}
	var h32 pe.OptionalHeader32
	var h64 pe.OptionalHeader64
	var header any
	switch magic {
	case 0x10b:
		header = &h32
	case 0x20b:
		header = &h64
	default:
		return nil, errors.New("not a program Windows can run: it has no optional header of one")
	}
	if err := binary.Read(bytes.NewReader(optional), binary.LittleEndian, header); err != nil {
		return nil, fmt.Errorf("the program is damaged: its optional header is cut short: %w", err)
	}
	dirs, count, fileAlignment, sectionAlignment := h64.DataDirectory[:], h64.NumberOfRvaAndSizes, h64.FileAlignment, h64.SectionAlignment
	if magic == 0x10b {
		dirs, count, fileAlignment, sectionAlignment = h32.DataDirectory[:], h32.NumberOfRvaAndSizes, h32.FileAlignment, h32.SectionAlignment
	}
	if count != directories {
		return nil, fmt.Errorf("the program is damaged: it names %d data directories, not %d", count, directories)
	}
	// The writer pads the file to these.
	if fileAlignment < minAlignment || fileAlignment > maxAlignment || fileAlignment&(fileAlignment-1) != 0 {
		return nil, fmt.Errorf("the program is damaged: its file alignment is %d", fileAlignment)
	}
	if sectionAlignment < fileAlignment {
		return nil, fmt.Errorf("the program is damaged: its section alignment %d is below its file alignment", sectionAlignment)
	}
	return dirs, nil
}

// sectionsInFile holds every section's place to the file: the writer fills any gap up to it with zeros.
// A section with no data has a place too, and a program with no data at all has its first one at 4 GiB.
func sectionsInFile(sections []pe.SectionHeader32, size uint64) error {
	var withData bool
	for _, s := range sections {
		if uint64(s.PointerToRawData)+uint64(s.SizeOfRawData) > size {
			name := bytes.TrimRight(s.Name[:], "\x00")
			return fmt.Errorf("the program is damaged: section %q ends behind the file's end", name)
		}
		withData = withData || s.SizeOfRawData != 0 && s.Characteristics&pe.IMAGE_SCN_CNT_UNINITIALIZED_DATA == 0
	}
	if !withData {
		return errors.New("the program is damaged: it has no section with data")
	}
	return nil
}

type resourceTree struct {
	data  []byte
	seen  int
	bytes uint64
}

// walk visits one directory: a header of 16 bytes, then 8 bytes an entry. The three levels are type,
// name and language.
func (t *resourceTree) walk(at uint32, depth int) error {
	if uint64(at)+16 > uint64(len(t.data)) {
		return errors.New("the program is damaged: a resource directory lies outside its section")
	}
	entries := int(binary.LittleEndian.Uint16(t.data[at+12:])) + int(binary.LittleEndian.Uint16(t.data[at+14:]))
	for i := range entries {
		t.seen++
		if t.seen > maxResources {
			return fmt.Errorf("the program has more than %d resources", maxResources)
		}
		entry := uint64(at) + 16 + 8*uint64(i)
		if entry+8 > uint64(len(t.data)) {
			return errors.New("the program is damaged: a resource directory is cut short")
		}
		if err := t.name(binary.LittleEndian.Uint32(t.data[entry:])); err != nil {
			return err
		}
		if err := t.target(binary.LittleEndian.Uint32(t.data[entry+4:]), depth); err != nil {
			return err
		}
	}
	return nil
}

// name counts an entry's name, if it has one: the reader makes a copy of it for each entry.
func (t *resourceTree) name(id uint32) error {
	if id&0x80000000 == 0 {
		return nil
	}
	at := uint64(id &^ 0x80000000)
	if at+2 > uint64(len(t.data)) {
		return errors.New("the program is damaged: a resource's name lies outside its section")
	}
	return t.count(2 * uint64(binary.LittleEndian.Uint16(t.data[at:])))
}

// target follows an entry to its directory, or on the third level counts the bytes of its data.
func (t *resourceTree) target(target uint32, depth int) error {
	directory := target&0x80000000 != 0
	target &^= 0x80000000
	if directory != (depth < 2) {
		return errors.New("the program is damaged: its resource tree is not three levels deep")
	}
	if directory {
		return t.walk(target, depth+1)
	}
	if uint64(target)+16 > uint64(len(t.data)) {
		return errors.New("the program is damaged: a resource lies outside its section")
	}
	return t.count(uint64(binary.LittleEndian.Uint32(t.data[target+4:])))
}

func (t *resourceTree) count(n uint64) error {
	t.bytes += n
	if t.bytes > maxResourceBytes {
		return fmt.Errorf("the program's resources are larger than %d bytes", maxResourceBytes)
	}
	return nil
}

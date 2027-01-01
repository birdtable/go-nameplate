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
	minAlignment = 512
	maxAlignment = 64 << 10
)

// preflight refuses a file whose headers or resource tree would make the reader or the writer of them
// take memory or time out of proportion, before they see them.
func preflight(exe []byte) (err error) {
	defer recovered(&err)
	file, err := pe.NewFile(bytes.NewReader(exe))
	if err != nil {
		return fmt.Errorf("not a program Windows can run: %w", err)
	}
	dirs, err := dataDirectories(file)
	if err != nil {
		return err
	}
	if err := sectionsInFile(file, uint64(len(exe))); err != nil {
		return err
	}
	resources := dirs[pe.IMAGE_DIRECTORY_ENTRY_RESOURCE]
	if resources.VirtualAddress == 0 {
		// The reader takes a directory with a size and no address for one at address 0.
		if resources.Size != 0 {
			return errors.New("the program is damaged: its resources have a size and no address")
		}
		return nil
	}
	for _, s := range file.Sections {
		if s.VirtualAddress == resources.VirtualAddress {
			tree := resourceTree{data: exe[s.Offset : uint64(s.Offset)+uint64(s.Size)]}
			return tree.walk(0, 0)
		}
	}
	return errors.New("the program is damaged: its resources are in no section")
}

// dataDirectories is the program's directories, once its header's numbers are ones the writer can take.
func dataDirectories(file *pe.File) ([]pe.DataDirectory, error) {
	var dirs []pe.DataDirectory
	var count, fileAlignment, sectionAlignment uint32
	switch h := file.OptionalHeader.(type) {
	case *pe.OptionalHeader32:
		dirs, count, fileAlignment, sectionAlignment = h.DataDirectory[:], h.NumberOfRvaAndSizes, h.FileAlignment, h.SectionAlignment
	case *pe.OptionalHeader64:
		dirs, count, fileAlignment, sectionAlignment = h.DataDirectory[:], h.NumberOfRvaAndSizes, h.FileAlignment, h.SectionAlignment
	default:
		return nil, errors.New("not a program Windows can run: it has no optional header")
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
func sectionsInFile(file *pe.File, size uint64) error {
	var withData bool
	for _, s := range file.Sections {
		if uint64(s.Offset)+uint64(s.Size) > size {
			return fmt.Errorf("the program is damaged: section %s ends behind the file's end", s.Name)
		}
		withData = withData || s.Size != 0 && s.Characteristics&pe.IMAGE_SCN_CNT_UNINITIALIZED_DATA == 0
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

func (t *resourceTree) count(bytes uint64) error {
	t.bytes += bytes
	if t.bytes > maxResourceBytes {
		return fmt.Errorf("the program's resources are larger than %d bytes", maxResourceBytes)
	}
	return nil
}

package winexe

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"errors"
	"fmt"
)

// The bounds on a program's resources. A directory can point at another more than once, so a small file
// can name far more resources than it holds: the walk counts what it visits, not what the file's size is.
const (
	maxResources     = 4096
	maxResourceBytes = 64 << 20
	directories      = 16
)

// preflight refuses a file whose headers or resource tree would make the reader of them take memory or
// time out of proportion, before it sees them.
func preflight(exe []byte) (err error) {
	defer recovered(&err)
	file, err := pe.NewFile(bytes.NewReader(exe))
	if err != nil {
		return fmt.Errorf("not a program Windows can run: %w", err)
	}
	var dirs []pe.DataDirectory
	var count uint32
	switch header := file.OptionalHeader.(type) {
	case *pe.OptionalHeader32:
		dirs, count = header.DataDirectory[:], header.NumberOfRvaAndSizes
	case *pe.OptionalHeader64:
		dirs, count = header.DataDirectory[:], header.NumberOfRvaAndSizes
	default:
		return errors.New("not a program Windows can run: it has no optional header")
	}
	if count != directories {
		return fmt.Errorf("the program is damaged: it names %d data directories, not %d", count, directories)
	}
	for _, s := range file.Sections {
		if s.Size != 0 && uint64(s.Offset)+uint64(s.Size) > uint64(len(exe)) {
			return fmt.Errorf("the program is damaged: section %s ends behind the file's end", s.Name)
		}
	}
	at := dirs[pe.IMAGE_DIRECTORY_ENTRY_RESOURCE].VirtualAddress
	if at == 0 {
		return nil
	}
	for _, s := range file.Sections {
		if s.VirtualAddress != at {
			continue
		}
		data, err := s.Data()
		if err != nil {
			return fmt.Errorf("the program is damaged: %w", err)
		}
		tree := resourceTree{data: data}
		return tree.walk(0, 0)
	}
	return errors.New("the program is damaged: its resources are in no section")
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
		target := binary.LittleEndian.Uint32(t.data[entry+4:])
		directory := target&0x80000000 != 0
		target &^= 0x80000000
		if directory != (depth < 2) {
			return errors.New("the program is damaged: its resource tree is not three levels deep")
		}
		if directory {
			if err := t.walk(target, depth+1); err != nil {
				return err
			}
			continue
		}
		if uint64(target)+16 > uint64(len(t.data)) {
			return errors.New("the program is damaged: a resource lies outside its section")
		}
		t.bytes += uint64(binary.LittleEndian.Uint32(t.data[target+4:]))
		if t.bytes > maxResourceBytes {
			return fmt.Errorf("the program's resources are larger than %d bytes", maxResourceBytes)
		}
	}
	return nil
}

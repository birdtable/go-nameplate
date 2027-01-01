// Package sums reads and replaces one archive's line in a release's checksum file.
//
// Built on: the standard library.
// Adds: nothing beyond that one line: every other byte of the file stays.
// Configured by: nothing. The form is sha256sum's: 64 hex digits, a space, a space or a star, the name.
package sums

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// digits is how long a sha256 is in hex.
const digits = 2 * sha256.Size

// Of returns the sha256 that the file gives for name. No line for it, or more than one, is an error.
func Of(file []byte, name string) ([sha256.Size]byte, error) {
	at, err := find(file, name)
	if err != nil {
		return [sha256.Size]byte{}, err
	}
	var sum [sha256.Size]byte
	if _, err := hex.Decode(sum[:], file[at:at+digits]); err != nil {
		return [sha256.Size]byte{}, fmt.Errorf("the checksum of %q is no sha256 in hex: %w", name, err)
	}
	return sum, nil
}

// With returns the file with sum in name's line, and every other byte as it was.
func With(file []byte, name string, sum [sha256.Size]byte) ([]byte, error) {
	at, err := find(file, name)
	if err != nil {
		return nil, err
	}
	changed := bytes.Clone(file)
	hex.Encode(changed[at:at+digits], sum[:])
	return changed, nil
}

// find returns where name's one line begins.
func find(file []byte, name string) (int, error) {
	found, at := -1, 0
	for line := range bytes.Lines(file) {
		if named(line, name) {
			if found >= 0 {
				return 0, fmt.Errorf("the checksum file has more than one line for %q", name)
			}
			found = at
		}
		at += len(line)
	}
	if found < 0 {
		return 0, fmt.Errorf("the checksum file has no sha256 line for %q", name)
	}
	return found, nil
}

func named(line []byte, name string) bool {
	line = bytes.TrimRight(line, "\r\n")
	if len(line) < digits+2 || line[digits] != ' ' {
		return false
	}
	mark := line[digits+1]
	return (mark == ' ' || mark == '*') && string(line[digits+2:]) == name
}

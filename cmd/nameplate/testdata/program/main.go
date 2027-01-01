// Command program is each of the three programs of the sample release that CI packs. It reads the data
// file it is given, and finds every part of the release from where it lies itself. With "notify" and the
// typed name of a part after the file, it asks macOS for notifications as that part: see notify.go.
package main

import (
	"fmt"
	"os"

	"github.com/birdtable/go-nameplate"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		return err
	}
	plate, err := nameplate.Parse(data)
	if err != nil {
		return err
	}
	if len(os.Args) == 4 && os.Args[2] == "notify" {
		return notifyAs(plate, os.Args[3])
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	for _, part := range plate.Parts {
		beside, err := part.Beside(self)
		if err != nil {
			return err
		}
		typed, err := part.Typed(self)
		if err != nil {
			return err
		}
		fmt.Printf("%s: %s, typed %s\n", part.Title, beside, typed)
	}
	return nil
}

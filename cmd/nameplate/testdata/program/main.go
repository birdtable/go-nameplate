// Command program is each of the three programs of the sample release that CI packs. It reads the data
// file it is given, and finds every part of the release from where it lies itself.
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

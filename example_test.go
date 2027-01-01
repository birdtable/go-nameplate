package nameplate_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/birdtable/go-nameplate"
)

// A program reads the description it was built with and looks for its engine. Run alone, with no
// engine beside it, it says so.
func Example() {
	plate, err := nameplate.Parse([]byte(`{
		"parts": [
			{"name": "demo", "title": "Demo", "identifier": "com.example.demo"},
			{"name": "demo-engine", "title": "Demo Engine", "identifier": "com.example.demo.engine"}
		],
		"drawing": "demo.svg",
		"linux": {"comment": "Shows a demo", "categories": ["Utility"]}
	}`))
	if err != nil {
		fmt.Println(err)
		return
	}
	self, err := os.Executable()
	if err != nil {
		fmt.Println(err)
		return
	}
	engine := plate.Parts[1]
	path, err := engine.Beside(self)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		fmt.Println(engine.Title, "is not installed")
	case err != nil:
		fmt.Println(err)
	default:
		fmt.Println(engine.Title, "is at", path)
	}
	// Output: Demo Engine is not installed
}

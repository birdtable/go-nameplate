package notify_test

import (
	"context"
	"errors"
	"fmt"

	nameplate "github.com/birdtable/go-nameplate"
	"github.com/birdtable/go-nameplate/notify"
)

// This sends one notification. In your program the part comes from your nameplate.json, through Parse.
func Example() {
	part := nameplate.Part{Name: "demo", Title: "Demo", Identifier: "com.example.demo"}
	err := notify.Send(context.Background(), part, "Copy finished", "All 12 files are there.")
	switch {
	case errors.Is(err, notify.ErrNoService):
		fmt.Println("Nothing here shows notifications.")
	case err != nil:
		fmt.Println(err)
	}
}

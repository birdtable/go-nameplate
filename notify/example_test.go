package notify_test

import (
	"context"
	"errors"
	"fmt"

	nameplate "github.com/birdtable/go-nameplate"
	"github.com/birdtable/go-nameplate/notify"
)

// This makes the program known and sends one notification. In your program the part comes from your
// nameplate.json, through Parse.
func Example() {
	part := nameplate.Part{Name: "demo", Title: "Demo", Identifier: "com.example.demo"}
	ctx := context.Background()
	err := notify.Register(ctx, part)
	if err == nil {
		err = notify.Send(ctx, part, "Copy finished", "All 12 files are there.")
	}
	switch {
	case errors.Is(err, notify.ErrNoService):
		fmt.Println("Nothing here shows notifications.")
	case errors.Is(err, notify.ErrOff):
		fmt.Println("Somebody has turned them off.")
	case err != nil:
		fmt.Println(err)
	}
}

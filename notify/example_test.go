package notify_test

import (
	"context"
	"errors"
	"fmt"
	"time"

	nameplate "github.com/birdtable/go-nameplate"
	"github.com/birdtable/go-nameplate/notify"
)

// This makes the program known and sends one notification. In your program the part comes from your
// nameplate.json, through Parse.
func Example() {
	part := nameplate.Part{Name: "demo", Title: "Demo", Identifier: "com.example.demo"}
	// On macOS a person answers Register, or nobody does.
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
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

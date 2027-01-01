package notify_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	nameplate "github.com/birdtable/go-nameplate"
	"github.com/birdtable/go-nameplate/notify"
)

func demo() nameplate.Part {
	return nameplate.Part{Name: "demo", Title: "Demo", Identifier: "com.example.demo"}
}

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

// What it costs when this fails: a part made by hand names a path, or another program's entry, to the system.
func TestEveryCallRefusesAnIdentifierThatParseRefuses(t *testing.T) {
	t.Parallel()
	stopped, stop := context.WithCancel(t.Context())
	stop() // so that Send with a good identifier sends to nobody
	for _, c := range []struct {
		identifier string
		good       bool
	}{
		{"com.example.demo", true},
		{"com.example-2.demo", true},
		{"a.b", true},
		{"", false},
		{"demo", false},
		{".", false},
		{"..", false},
		{"com..demo", false},
		{".com.example", false},
		{"com.example.", false},
		{`com.example\demo`, false},
		{`com.example.demo\..\other`, false},
		{"com.example/demo", false},
		{"com.example.demo\n", false},
		{"com.example.demo\x00", false},
		{"com.example.de mo", false},
		{"com.example.dém", false},
	} {
		p := demo()
		p.Identifier = c.identifier
		written, err := json.Marshal(c.identifier)
		if err != nil {
			t.Fatal(err)
		}
		_, err = nameplate.Parse(fmt.Appendf(nil,
			`{"drawing": "demo.svg", "parts": [{"name": "demo", "title": "Demo", "identifier": %s}]}`, written))
		if (err == nil) != c.good {
			t.Errorf("%q: Parse = %v, want it taken: %t", c.identifier, err, c.good)
		}
		for call, err := range map[string]error{
			"Register": notify.Register(t.Context(), p),
			"Send":     notify.Send(stopped, p, "title", "text"),
			"Forget":   notify.Forget(p),
		} {
			if refused := err != nil && strings.Contains(err.Error(), "is not of the form"); refused == c.good {
				t.Errorf("%q: %s = %v, want it taken: %t", c.identifier, call, err, c.good)
			}
		}
	}
}

func TestRegisterAndSendGiveTheErrorOfAnEndedContext(t *testing.T) {
	t.Parallel()
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if err := notify.Register(ctx, demo()); !errors.Is(err, context.Canceled) {
		t.Errorf("Register = %v, want the context's error", err)
	}
	if err := notify.Send(ctx, demo(), "title", "text"); !errors.Is(err, context.Canceled) {
		t.Errorf("Send = %v, want the context's error", err)
	}
}

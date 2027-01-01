package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/birdtable/go-nameplate"
	"github.com/birdtable/go-nameplate/notify"
)

// notifyAs holds what macOS answers the part called name to what the package notify says of it. Nobody is
// there to answer the question, so the best end is a question that stays open.
func notifyAs(plate nameplate.Nameplate, name string) error {
	i := slices.IndexFunc(plate.Parts, func(p nameplate.Part) bool { return p.Named(name) })
	if i < 0 {
		return fmt.Errorf("no part is called %s", name)
	}
	part := plate.Parts[i]
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if !strings.Contains(filepath.ToSlash(self), ".app/Contents/MacOS/") {
		return errors.Join(
			want("Register outside the app", register(part), notify.ErrNoApp),
			want("Send outside the app", send(part), notify.ErrNoApp))
	}
	for _, other := range plate.Parts {
		if other.Name != part.Name {
			err = errors.Join(err, want("Send as "+other.Title, send(other), notify.ErrNoApp))
		}
	}
	if err := errors.Join(err, want("Send before the question", send(part), notify.ErrNotAsked)); err != nil {
		return err
	}
	// Right after the program came to this Mac the question can be refused though nobody was asked.
	end := time.Now().Add(3 * time.Minute)
	again := time.NewTicker(10 * time.Second)
	defer again.Stop()
	for err = register(part); errors.Is(err, notify.ErrNotAsked) && time.Now().Before(end); err = register(part) {
		<-again.C
	}
	if !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, notify.ErrOff) {
		return fmt.Errorf("the question was not taken: %w", err)
	}
	return want("Send while the question is open", send(part), notify.ErrOff)
}

func register(part nameplate.Part) error {
	ctx, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	start := time.Now()
	err := notify.Register(ctx, part)
	fmt.Printf("Register %s after %s: %v\n", part.Title, time.Since(start).Round(time.Millisecond), err)
	return err
}

func send(part nameplate.Part) error {
	ctx, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	return notify.Send(ctx, part, "A title", "A text with 100%")
}

func want(what string, got, want error) error {
	fmt.Printf("%s: %v\n", what, got)
	if !errors.Is(got, want) {
		return fmt.Errorf("%s: %v, want %v", what, got, want)
	}
	return nil
}

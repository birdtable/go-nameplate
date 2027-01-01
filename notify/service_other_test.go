//go:build !linux && !windows

package notify_test

import (
	"errors"
	"testing"

	"github.com/birdtable/go-nameplate/notify"
)

// What it costs when this fails: a program believes that somebody was told.
func TestSendSaysThatThisSystemHasNoServiceYet(t *testing.T) {
	t.Parallel()
	if err := notify.Send(t.Context(), demo(), "title", "text"); !errors.Is(err, notify.ErrNoService) {
		t.Errorf("Send = %v, want ErrNoService", err)
	}
}

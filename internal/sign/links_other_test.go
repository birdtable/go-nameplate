//go:build !windows

package sign_test

import (
	"testing"

	"github.com/birdtable/go-nameplate/internal/sign"
)

// What it costs when this fails: a file from elsewhere on the machine that packs goes into the release.
func TestALinkThatTheSignerLeftIsRefused(t *testing.T) {
	t.Parallel()
	if got, err := sign.App(t.Context(), self(t), t.TempDir(), "Link.app", filesOf("Link.app")); err == nil {
		t.Errorf("no error, and %d files", len(got))
	}
}

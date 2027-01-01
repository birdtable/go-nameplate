//go:build !darwin && !linux && !windows

package notify

import "context"

// send sends nothing: this version knows no service on this system.
func send(context.Context, message) error {
	return ErrNoService
}

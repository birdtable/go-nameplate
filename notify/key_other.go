//go:build !windows

package notify

import nameplate "github.com/birdtable/go-nameplate"

// register does nothing: this system asks for no registration, or this version does not send on it.
func register(nameplate.Part, string) error { return nil }

// forget does nothing, as register did nothing.
func forget(string) error { return nil }

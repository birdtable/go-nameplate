//go:build !windows

package notify

// register does nothing: this system asks for no registration, or this version does not send on it.
func register(string, string) error { return nil }

// forget does nothing, as register did nothing.
func forget(string) error { return nil }

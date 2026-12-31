//go:build !windows && !darwin

package nameplate

// What the system's names of files and processes let pass.
const (
	// foldsCase says that case does not count in them.
	foldsCase = false
	// dropsExe says that a final ".exe" does not count in them.
	dropsExe = false
)

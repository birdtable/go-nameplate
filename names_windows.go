//go:build windows

package nameplate

// What the system's names of files and processes let pass.
const (
	// foldsCase says that case does not count in them.
	foldsCase = true
	// dropsExe says that a final ".exe" does not count in them.
	dropsExe = true
)

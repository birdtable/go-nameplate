package winexe

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// What it costs when this fails: a packed program does not start, or Windows shows something else about it
// than was written. The architecture is the runner's own, so each hosted Windows starts its own kind.
func TestWindowsStartsThePackedProgramAndReadsItsDetails(t *testing.T) {
	t.Parallel()
	for _, ldflags := range []string{"", stripped} {
		release := onePart()
		archive := packed(t, zipOf(t, file{name: "demo.exe", data: build(t, runtime.GOARCH, ldflags)}), release)
		exe := filepath.Join(t.TempDir(), "demo.exe")
		if err := os.WriteFile(exe, unzip(t, archive)["demo.exe"], 0o700); err != nil {
			t.Fatal(err)
		}
		said, err := exec.CommandContext(t.Context(), exe).CombinedOutput()
		if err != nil || string(said) != "demo ran\n" {
			t.Errorf("%q: the packed program said %q, %v", ldflags, said, err)
		}
		cmd := exec.CommandContext(t.Context(), "powershell", "-NoProfile", "-NonInteractive", "-Command",
			"[Console]::OutputEncoding = [Text.Encoding]::UTF8; (Get-Item -LiteralPath $env:PACKED).VersionInfo | ConvertTo-Json")
		cmd.Env = append(os.Environ(), "PACKED="+exe)
		read, err := cmd.Output()
		if err != nil {
			t.Fatalf("%q: VersionInfo: %v", ldflags, err)
		}
		var got map[string]any
		if err := json.Unmarshal(read, &got); err != nil {
			t.Fatalf("%q: VersionInfo: %v\n%s", ldflags, err, read)
		}
		for key, want := range map[string]string{
			"FileDescription": "Demo", "ProductName": "Demo", "FileVersion": "1.2.3-rc.1",
			"ProductVersion": "1.2.3-rc.1", "InternalName": "demo", "OriginalFilename": "demo.exe",
			"CompanyName": "Example Company", "LegalCopyright": "© Example Company",
		} {
			if got[key] != want {
				t.Errorf("%q: Windows reads %s as %v, want %q", ldflags, key, got[key], want)
			}
		}
	}
}

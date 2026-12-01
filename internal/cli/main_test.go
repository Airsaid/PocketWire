package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// fakeADB lists the given `adb devices -l` entries and records every call.
func fakeADB(t *testing.T, devices string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake adb is a shell script")
	}
	dir := t.TempDir()
	calls := filepath.Join(dir, "calls.log")
	script := `#!/bin/sh
printf '%s\n' "$*" >> "$FAKE_ADB_CALLS"
case "$1" in
	devices) printf 'List of devices attached\n%s\n' "$FAKE_ADB_DEVICES" ;;
	connect) echo "failed to connect to $2: Connection refused" >&2; exit 1 ;;
esac
`
	t.Setenv("FAKE_ADB_CALLS", calls)
	t.Setenv("FAKE_ADB_DEVICES", devices)
	adbPath := filepath.Join(dir, "adb")
	if err := os.WriteFile(adbPath, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("POCKETWIRE_ADB", adbPath)
	t.Setenv("POCKETWIRE_CONFIG", filepath.Join(dir, "config.json"))
	t.Setenv("POCKETWIRE_DEVICE", "")
	t.Setenv("ANDROID_SERIAL", "")
	return calls
}

func runCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func decodeJSON(t *testing.T, s string) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, s)
	}
	return out
}

func TestVersionJSON(t *testing.T) {
	code, stdout, _ := runCLI(t, "version", "--json")
	out := decodeJSON(t, stdout)
	if code != 0 || out["ok"] != true || out["version"] == "" {
		t.Fatalf("code %d, output %v", code, out)
	}
}

func TestUnknownCommand(t *testing.T) {
	for _, name := range []string{"fly", "mirror", "screenshot", "ui", "look", "tap", "wait", "type", "keyboard", "key", "swipe", "scroll", "shell", "adb", "open"} {
		t.Run(name, func(t *testing.T) {
			code, _, stderr := runCLI(t, name)
			if code != exitUsage || !strings.Contains(stderr, `unknown command "`+name+`"`) || !strings.Contains(stderr, "pocketwire help") {
				t.Fatalf("code %d, stderr %q", code, stderr)
			}
		})
	}
}

func TestLogsSelectsDevice(t *testing.T) {
	for _, tc := range []struct {
		name, devices, selected string
		args                    []string
	}{
		{"single online device", "USB123 device", "USB123", nil},
		{"explicit device", "USB123 device\nemulator-5554 device", "emulator-5554", []string{"-d", "emulator-5554"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := fakeADB(t, tc.devices)
			code, _, stderr := runCLI(t, append(tc.args, "logs")...)
			if code != 0 {
				t.Fatalf("code %d, stderr %q", code, stderr)
			}
			log, err := os.ReadFile(calls)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(log), "-s "+tc.selected+" logcat ") {
				t.Fatalf("expected logcat on %s; adb calls:\n%s", tc.selected, log)
			}
		})
	}
}

func TestLogsDeviceErrors(t *testing.T) {
	for _, tc := range []struct {
		name, devices string
		args          []string
		code          int
		error, hint   string
	}{
		{"no device", "", nil, exitDevice, "no phone", "USB debugging"},
		{"multiple devices", "USB123 device\nemulator-5554 device", nil, exitUsage, "several devices", "-d"},
		{"offline", "USB123 offline", []string{"-d", "USB123"}, exitDevice, "offline", "USB"},
		{"failed connection", "", []string{"-d", "192.0.2.1:5555"}, exitDevice, "Connection refused", "192.0.2.1:5555"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fakeADB(t, tc.devices)
			code, stdout, _ := runCLI(t, append(tc.args, "--json", "logs")...)
			out := decodeJSON(t, stdout)
			message, _ := out["error"].(string)
			hint, _ := out["hint"].(string)
			if code != tc.code || out["ok"] != false || !strings.Contains(message, tc.error) || !strings.Contains(hint, tc.hint) {
				t.Fatalf("code %d, output %v", code, out)
			}
		})
	}
}

func TestDoctorWithConnectedUSB(t *testing.T) {
	fakeADB(t, "USB123 device")
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "tailscale"), []byte("#!/bin/sh\necho '{\"BackendState\":\"Stopped\"}'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	code, stdout, stderr := runCLI(t, "doctor")
	if code != 0 || !strings.Contains(stdout, "USB123") || strings.Contains(stdout, "scrcpy") {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestRunResultSuggestsPackageLogs(t *testing.T) {
	result := runResult{Package: "com.example.app", Activity: "com.example.app/.Main", Device: "USB123 over USB"}
	text := result.Text()
	if !strings.Contains(text, "pocketwire logs com.example.app") || strings.Contains(text, "pocketwire ui") {
		t.Fatalf("run success text: %q", text)
	}
}

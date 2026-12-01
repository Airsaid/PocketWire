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

const fakeScreen = `<?xml version='1.0' encoding='UTF-8' standalone='yes' ?><hierarchy rotation="0">
<node index="0" text="" resource-id="" class="android.widget.FrameLayout" package="com.example" content-desc="" checkable="false" checked="false" clickable="false" enabled="true" focusable="false" focused="false" scrollable="false" long-clickable="false" password="false" selected="false" bounds="[0,0][1080,2400]">
<node index="0" text="Continue" resource-id="com.example:id/next" class="android.widget.Button" package="com.example" content-desc="" checkable="false" checked="false" clickable="true" enabled="true" focusable="true" focused="false" scrollable="false" long-clickable="false" password="false" selected="false" bounds="[100,1000][500,1200]" />
</node>
</hierarchy>`

// fakeADB installs a shell script as adb that lists the given `adb devices -l`
// lines, answers UI dumps with fakeScreen, and records every call. It returns
// the path of the call log.
func fakeADB(t *testing.T, devices string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake adb is a shell script")
	}
	dir := t.TempDir()
	calls := filepath.Join(dir, "calls.log")
	screen := filepath.Join(dir, "screen.xml")
	if err := os.WriteFile(screen, []byte(fakeScreen), 0o644); err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
echo "$*" >> '` + calls + `'
if [ "$1" = devices ]; then
	printf 'List of devices attached\n` + devices + `\n'
	exit 0
fi
if [ "$3" = shell ]; then
	case "$4" in
	*uiautomator*) echo '` + uiMarker + `'; cat '` + screen + `' ;;
	esac
fi
`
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
	code, _, stderr := runCLI(t, "fly")
	if code != exitUsage || !strings.Contains(stderr, "pocketwire help") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
}

func TestNoPhone(t *testing.T) {
	fakeADB(t, "")
	code, stdout, _ := runCLI(t, "--json", "ui")
	out := decodeJSON(t, stdout)
	if code != exitDevice || out["ok"] != false || out["hint"] == nil {
		t.Fatalf("code %d, output %v", code, out)
	}
}

func TestUIAndTapOnEmulator(t *testing.T) {
	calls := fakeADB(t, "emulator-5554          device product:sdk model:sdk device:emu")

	code, stdout, stderr := runCLI(t, "-d", "emulator-5554", "ui")
	if code != 0 || !strings.Contains(stdout, `Button "Continue" id=next @300,1100`) {
		t.Fatalf("ui: code %d, stdout %q, stderr %q", code, stdout, stderr)
	}

	code, stdout, stderr = runCLI(t, "-d", "emulator-5554", "--json", "tap", "Continue")
	out := decodeJSON(t, stdout)
	if code != 0 || out["x"] != 300.0 || out["y"] != 1100.0 {
		t.Fatalf("tap: code %d, output %v, stderr %q", code, out, stderr)
	}
	log, err := os.ReadFile(calls)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(log), "-s emulator-5554 shell input tap 300 1100") {
		t.Fatalf("no tap sent; adb calls:\n%s", log)
	}
}

func TestTapNotFound(t *testing.T) {
	fakeADB(t, "emulator-5554          device product:sdk model:sdk device:emu")
	code, _, stderr := runCLI(t, "-d", "emulator-5554", "tap", "Missing")
	if code != exitNotFound || !strings.Contains(stderr, "pocketwire ui") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
}

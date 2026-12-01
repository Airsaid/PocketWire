package cli

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ADBKeyBoard (https://github.com/senzhk/ADBKeyBoard, GPL-2.0) is an input method
// that types text sent by broadcast, which `input text` cannot do for non-ASCII
// text. The release is pinned and checked against its SHA-256.
const (
	adbKeyboard       = "com.android.adbkeyboard/.AdbIME"
	adbKeyboardURL    = "https://github.com/senzhk/ADBKeyBoard/releases/download/v2.5-dev/keyboardservice-debug.apk"
	adbKeyboardSHA256 = "41a8a0996d7397a2390d1ca16a75cb66c4a7bdaa89cf4e63600a4d3fb346fbbb"
	imeMarker         = "__POCKETWIRE_IME__"
)

func cmdKeyboard(ctx context.Context, a *App, args []string) (any, error) {
	if _, err := a.parse(newFlags("keyboard"), "pocketwire keyboard", args); err != nil {
		return nil, err
	}
	t, err := a.device(ctx)
	if err != nil {
		return nil, err
	}
	installed, _, err := a.imeState(ctx, t)
	if err != nil {
		return nil, err
	}
	if !installed {
		apk, err := downloadADBKeyboard(ctx)
		if err != nil {
			return nil, err
		}
		if t, err = a.install(ctx, t, apk, adbKeyboard); err != nil {
			return nil, err
		}
		for i := 0; i < 20 && !installed; i++ {
			if err := sleep(ctx, 250*time.Millisecond); err != nil {
				return nil, err
			}
			if installed, _, err = a.imeState(ctx, t); err != nil {
				return nil, err
			}
		}
	}
	out, err := a.adb.Combined(ctx, "-s", t.Serial, "shell", "ime enable "+adbKeyboard)
	if err != nil || !strings.Contains(out, "enabled") {
		return nil, errorf(exitError, "enable ADBKeyBoard in the phone's keyboard settings", "could not enable ADBKeyBoard: %s", firstLine(strings.TrimSpace(out)))
	}
	return messageResult{Message: "ADBKeyBoard is ready on " + t.describe() +
		". `pocketwire type` now types any text; it switches to ADBKeyBoard only while typing, then back to your keyboard."}, nil
}

// imeState reports whether ADBKeyBoard is installed and which input method is current.
func (a *App) imeState(ctx context.Context, t *target) (bool, string, error) {
	out, err := a.adb.Shell(ctx, t.Serial, "ime list -s -a; echo "+imeMarker+"; settings get secure default_input_method")
	if err != nil {
		return false, "", err
	}
	list, current, _ := strings.Cut(out, imeMarker)
	installed := false
	for _, line := range strings.Split(list, "\n") {
		if strings.TrimSpace(line) == adbKeyboard {
			installed = true
		}
	}
	return installed, strings.TrimSpace(current), nil
}

// typeUnicode types through ADBKeyBoard, switching to it only while typing and
// back to the user's keyboard afterwards.
func (a *App) typeUnicode(ctx context.Context, t *target, text string) error {
	installed, current, err := a.imeState(ctx, t)
	if err != nil {
		return err
	}
	if !installed {
		return errorf(exitUsage, "run `pocketwire keyboard` once to install the ADBKeyBoard input method",
			"typing non-ASCII text (or %%s) needs ADBKeyBoard, which is not installed")
	}
	if current != adbKeyboard {
		if _, err := a.adb.Shell(ctx, t.Serial, "ime enable "+adbKeyboard+" >/dev/null; ime set "+adbKeyboard); err != nil {
			return err
		}
		defer func() {
			restore := context.WithoutCancel(ctx)
			_ = sleep(restore, 300*time.Millisecond)
			if current != "" && current != "null" {
				_, _ = a.adb.Shell(restore, t.Serial, "ime set "+shellQuote(current))
			}
		}()
		if err := a.waitKeyboardReady(ctx, t); err != nil {
			return err
		}
	}
	msg := base64.StdEncoding.EncodeToString([]byte(text))
	out, err := a.adb.Shell(ctx, t.Serial, "am broadcast -a ADB_INPUT_B64 --es msg "+msg)
	if err != nil || !strings.Contains(out, "Broadcast completed") {
		return fmt.Errorf("ADBKeyBoard did not take the text: %s", strings.TrimSpace(out))
	}
	return nil
}

// waitKeyboardReady waits until ADBKeyBoard has started and registered its
// receiver, then gives the app a moment to connect its text field to it.
func (a *App) waitKeyboardReady(ctx context.Context, t *target) error {
	check := "dumpsys activity broadcasts 2>/dev/null | grep -q 'ReceiverList{[^}]* com.android.adbkeyboard/' && echo ready"
	for start := time.Now(); time.Since(start) < 4*time.Second; {
		if out, _ := a.adb.Shell(ctx, t.Serial, check); strings.Contains(out, "ready") {
			return sleep(ctx, 400*time.Millisecond)
		}
		if err := sleep(ctx, 150*time.Millisecond); err != nil {
			return err
		}
	}
	return errorf(exitError, "make sure a text field is focused, then try again", "ADBKeyBoard did not start")
}

func downloadADBKeyboard(ctx context.Context) (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = os.TempDir()
	}
	path := filepath.Join(dir, "pocketwire", "adbkeyboard-"+adbKeyboardSHA256[:12]+".apk")
	if data, err := os.ReadFile(path); err == nil && sha256Hex(data) == adbKeyboardSHA256 {
		return path, nil
	}
	fail := func(err error) (string, error) {
		return "", errorf(exitError, "check the network, or download "+adbKeyboardURL+" yourself and run `pocketwire install <apk>` then `pocketwire keyboard`",
			"could not download ADBKeyBoard: %v", err)
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, adbKeyboardURL, nil)
	if err != nil {
		return fail(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fail(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fail(fmt.Errorf("HTTP %s", resp.Status))
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return fail(err)
	}
	if got := sha256Hex(data); got != adbKeyboardSHA256 {
		return fail(fmt.Errorf("checksum mismatch: got %s", got))
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", err
	}
	return path, nil
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

package adb

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

var ErrNotFound = errors.New("adb not found")

func Locate() (string, error) {
	if p := os.Getenv("POCKETWIRE_ADB"); p != "" {
		return p, nil
	}
	if p, err := exec.LookPath("adb"); err == nil {
		return p, nil
	}
	var roots []string
	for _, env := range []string{"ANDROID_HOME", "ANDROID_SDK_ROOT"} {
		if v := os.Getenv(env); v != "" {
			roots = append(roots, v)
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		roots = append(roots,
			filepath.Join(home, "Library", "Android", "sdk"),
			filepath.Join(home, "Android", "Sdk"),
			filepath.Join(home, "AppData", "Local", "Android", "Sdk"),
		)
	}
	name := "adb"
	if runtime.GOOS == "windows" {
		name = "adb.exe"
	}
	for _, root := range roots {
		p := filepath.Join(root, "platform-tools", name)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, nil
		}
	}
	return "", ErrNotFound
}

type Client struct {
	Path string
}

type Error struct {
	Args   []string
	Output string
	Err    error
}

func (e *Error) Error() string {
	if msg := strings.TrimSpace(e.Output); msg != "" {
		return msg
	}
	return fmt.Sprintf("adb %s: %v", strings.Join(e.Args, " "), e.Err)
}

func (e *Error) Unwrap() error { return e.Err }

func (c Client) Command(ctx context.Context, args ...string) *exec.Cmd {
	return exec.CommandContext(ctx, c.Path, args...)
}

func (c Client) Output(ctx context.Context, args ...string) ([]byte, error) {
	cmd := c.Command(ctx, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := stderr.String()
		if strings.TrimSpace(msg) == "" {
			msg = string(out)
		}
		return out, &Error{Args: args, Output: msg, Err: err}
	}
	return out, nil
}

func (c Client) Run(ctx context.Context, args ...string) (string, error) {
	out, err := c.Output(ctx, args...)
	return string(out), err
}

func (c Client) Combined(ctx context.Context, args ...string) (string, error) {
	out, err := c.Command(ctx, args...).CombinedOutput()
	if err != nil {
		return string(out), &Error{Args: args, Output: string(out), Err: err}
	}
	return string(out), nil
}

func (c Client) Shell(ctx context.Context, serial, script string) (string, error) {
	return c.Run(ctx, "-s", serial, "shell", script)
}

type Entry struct {
	Serial string
	State  string
	Attrs  map[string]string
}

func (c Client) Devices(ctx context.Context) ([]Entry, error) {
	out, err := c.Run(ctx, "devices", "-l")
	if err != nil {
		return nil, err
	}
	return ParseDevices(out), nil
}

func ParseDevices(out string) []Entry {
	var list []Entry
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "List of devices") || strings.HasPrefix(line, "*") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		entry := Entry{Serial: fields[0], State: fields[1], Attrs: map[string]string{}}
		for _, field := range fields[2:] {
			if key, value, ok := strings.Cut(field, ":"); ok {
				entry.Attrs[key] = value
			}
		}
		list = append(list, entry)
	}
	return list
}

func Find(entries []Entry, serial string) *Entry {
	for i := range entries {
		if entries[i].Serial == serial {
			return &entries[i]
		}
	}
	return nil
}

func IsNetwork(serial string) bool {
	return strings.Contains(serial, ":") || strings.Contains(serial, "._adb-tls-connect.")
}

func IsEmulator(serial string) bool {
	return strings.HasPrefix(serial, "emulator-")
}

func (c Client) Connect(ctx context.Context, endpoint string) error {
	out, err := c.Run(ctx, "connect", endpoint)
	if err != nil {
		return err
	}
	text := strings.TrimSpace(out)
	if strings.HasPrefix(text, "connected to") || strings.HasPrefix(text, "already connected") {
		return nil
	}
	return errors.New(text)
}

func (c Client) Disconnect(ctx context.Context, endpoint string) {
	_, _ = c.Run(ctx, "disconnect", endpoint)
}

package cli

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
)

// Phones such as Xiaomi (HyperOS) ask on screen to confirm each install over
// adb and cancel it after a few seconds; these are the system apps that ask
// and the buttons that go ahead.
var (
	installerApps = []string{"com.miui.securitycenter", "com.android.packageinstaller", "com.google.android.packageinstaller"}
	confirmLabels = []string{"继续安装", "安装", "Continue installation", "Continue installing", "Install"}
)

// whileConfirming runs install and meanwhile taps the phone's own install
// confirmation whenever it shows.
func (a *App) whileConfirming(ctx context.Context, t *target, install func()) {
	wctx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		a.confirmPrompts(wctx, t)
	}()
	install()
	cancel()
	wg.Wait()
}

func (a *App) confirmPrompts(ctx context.Context, t *target) {
	for sleep(ctx, 700*time.Millisecond) == nil {
		out, err := a.shortShell(ctx, t, "dumpsys window | grep -m1 mCurrentFocus")
		if err != nil {
			continue
		}
		focus := parseFocus(out)
		pkg, _, _ := strings.Cut(focus, "/")
		if focus != "" && !slices.Contains(installerApps, pkg) {
			continue
		}
		button := a.readInstallButton(ctx, t)
		if button == nil {
			continue
		}
		out, err = a.adb.Combined(ctx, "-s", t.Serial, "shell", fmt.Sprintf("input tap %d %d", button.x, button.y))
		if err == nil && !strings.Contains(out, "Exception") {
			fmt.Fprintf(a.stderr, "confirmed the install prompt on the phone (%q)\n", button.label)
		}
	}
}

func parseFocus(s string) string {
	_, rest, ok := strings.Cut(s, "mCurrentFocus=Window{")
	if !ok {
		return ""
	}
	inner, _, _ := strings.Cut(rest, "}")
	fields := strings.Fields(inner)
	if len(fields) == 0 {
		return ""
	}
	return fields[len(fields)-1]
}

func (a *App) readInstallButton(ctx context.Context, t *target) *installButton {
	const dump = "f=/data/local/tmp/pocketwire-install-$$.xml; uiautomator dump $f >/dev/null 2>&1; cat $f 2>/dev/null; rm -f $f"
	for attempt := 0; attempt < 3; attempt++ {
		out, err := a.adb.Shell(ctx, t.Serial, dump)
		if err != nil {
			return nil
		}
		button, err := parseInstallPrompt(out)
		if err == nil {
			return button
		}
		if sleep(ctx, 600*time.Millisecond) != nil {
			return nil
		}
	}
	return nil
}

type installButton struct {
	label string
	x, y  int
}

type installNode struct {
	Text      string        `xml:"text,attr"`
	Package   string        `xml:"package,attr"`
	Clickable bool          `xml:"clickable,attr"`
	Enabled   bool          `xml:"enabled,attr"`
	Bounds    string        `xml:"bounds,attr"`
	Children  []installNode `xml:"node"`
}

func parseInstallPrompt(dump string) (*installButton, error) {
	var hierarchy struct {
		XMLName xml.Name      `xml:"hierarchy"`
		Nodes   []installNode `xml:"node"`
	}
	if err := xml.Unmarshal([]byte(dump), &hierarchy); err != nil {
		return nil, err
	}
	if len(hierarchy.Nodes) == 0 {
		return nil, errors.New("empty install prompt hierarchy")
	}
	for _, label := range confirmLabels {
		if button := findInstallButton(hierarchy.Nodes, label); button != nil {
			return button, nil
		}
	}
	return nil, nil
}

func findInstallButton(nodes []installNode, label string) *installButton {
	for _, n := range nodes {
		if n.Clickable && n.Enabled && n.Text == label && slices.Contains(installerApps, n.Package) {
			var left, top, right, bottom int
			if _, err := fmt.Sscanf(n.Bounds, "[%d,%d][%d,%d]", &left, &top, &right, &bottom); err == nil && left < right && top < bottom {
				return &installButton{label: label, x: (left + right) / 2, y: (top + bottom) / 2}
			}
		}
		if button := findInstallButton(n.Children, label); button != nil {
			return button
		}
	}
	return nil
}

package cli

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Airsaid/PocketWire/internal/adb"
	"github.com/Airsaid/PocketWire/internal/delta"
	"github.com/Airsaid/PocketWire/internal/uitree"
)

const (
	remoteDir    = "/data/local/tmp/"
	chunkSize    = 1 << 20
	chunkTimeout = 2 * time.Minute
	maxDrops     = 6
	maxPieces    = 500
)

// Phones such as Xiaomi (HyperOS) ask on screen to confirm each install over
// adb and cancel it after a few seconds; these are the system apps that ask
// and the buttons that go ahead.
var (
	installerApps = []string{"com.miui.securitycenter", "com.android.packageinstaller", "com.google.android.packageinstaller"}
	confirmLabels = []string{"继续安装", "安装", "Continue installation", "Continue installing", "Install"}
)

// install puts the APK on the phone. Over USB it installs directly. Over the
// network it sends the APK in pieces that survive a dropped connection, and if
// the phone has the version pocketwire installed last, only the bytes that
// changed since then. It returns the connection in use at the end, which
// changes if it had to reconnect.
func (a *App) install(ctx context.Context, t *target, apk, pkg string) (*target, error) {
	data, err := os.ReadFile(apk)
	if err != nil {
		return nil, errorf(exitUsage, "pass the path of an .apk file", "%s: %v", apk, err)
	}
	name := filepath.Base(apk)
	if t.Transport == "tcp" {
		t, err = a.installOverNetwork(ctx, t, name, data, pkg)
	} else {
		fmt.Fprintf(a.stderr, "installing %s…\n", name)
		err = a.adbInstall(ctx, t, apk)
	}
	if err != nil {
		return nil, err
	}
	rememberAPK(pkg, data)
	return t, nil
}

// adbInstall runs `adb install`, confirming the phone's prompt while it runs.
func (a *App) adbInstall(ctx context.Context, t *target, apk string) error {
	var out string
	var err error
	a.whileConfirming(ctx, t, func() {
		out, err = a.adb.Combined(ctx, "-s", t.Serial, "install", "-r", "-t", apk)
	})
	return a.installResult(ctx, t, out, err)
}

func (a *App) installResult(ctx context.Context, t *target, out string, err error) error {
	if err == nil && strings.Contains(out, "Success") {
		return nil
	}
	msg := strings.TrimSpace(out)
	if msg == "" && err != nil {
		msg = err.Error()
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if !a.alive(ctx, t.Serial) {
		return errLostConnection()
	}
	hint := hintFor(msg)
	if strings.Contains(msg, "INSTALL_FAILED_USER_RESTRICTED") && a.locked(ctx, t) {
		hint = "unlock the phone and keep its screen on: it asks to confirm every install, and pocketwire confirms it by itself"
	}
	return errorf(exitError, hint, "install failed: %s", installFailure(msg))
}

func errLostConnection() error {
	return errorf(exitDevice, "run the command again; it reconnects by itself and resumes the transfer",
		"install failed: the connection to the phone dropped")
}

func (a *App) locked(ctx context.Context, t *target) bool {
	out, err := a.shortShell(ctx, t, "dumpsys window | grep -m1 isKeyguardShowing")
	return err == nil && strings.Contains(out, "isKeyguardShowing=true")
}

// installOverNetwork sends the APK, or just what changed, to files on the
// phone named after their content, then installs it from there. The files
// stay after a failure, so the next run continues where this one stopped.
func (a *App) installOverNetwork(ctx context.Context, t *target, name string, data []byte, pkg string) (*target, error) {
	sum := sha256Hex(data)
	apkPath := remoteDir + "pocketwire-" + sum[:16] + ".apk"
	payload, partPath := data, apkPath
	base, ops := a.planDelta(ctx, t, pkg, data)
	if ops != nil {
		payload = changedBytes(data, ops)
		partPath = remoteDir + "pocketwire-" + sha256Hex(payload)[:16] + ".part"
		fmt.Fprintf(a.stderr, "sending only what changed since the installed version: %s of %s\n", megabytes(int64(len(payload))), megabytes(int64(len(data))))
	} else {
		fmt.Fprintf(a.stderr, "sending %s (%s)…\n", name, megabytes(int64(len(data))))
	}
	_, _ = a.shortShell(ctx, t, "for f in "+remoteDir+"pocketwire-*; do case \"$f\" in "+apkPath+"|"+partPath+") ;; *) rm -f \"$f\";; esac; done")

	t, err := a.sendResumable(ctx, t, bytes.NewReader(payload), int64(len(payload)), partPath, name)
	if err != nil {
		return nil, err
	}
	if ops != nil {
		if err := a.runScript(ctx, t, assembleScript(base, partPath, apkPath, ops)); err != nil {
			return nil, err
		}
	}
	out, err := a.shortShell(ctx, t, "sha256sum "+apkPath)
	if err != nil {
		return nil, errLostConnection()
	}
	if !strings.HasPrefix(strings.TrimSpace(out), sum) {
		_, _ = a.shortShell(ctx, t, "rm -f "+apkPath+" "+partPath)
		return nil, errorf(exitError, "run the command again to send it afresh", "install failed: %s arrived damaged", name)
	}
	fmt.Fprintf(a.stderr, "installing %s…\n", name)
	var res string
	a.whileConfirming(ctx, t, func() {
		res, err = a.adb.Combined(ctx, "-s", t.Serial, "shell", "pm install -r -t "+apkPath)
	})
	if err := a.installResult(ctx, t, res, err); err != nil {
		return nil, err
	}
	_, _ = a.shortShell(ctx, t, "rm -f "+apkPath+" "+partPath)
	return t, nil
}

// planDelta works out how to build the new APK on the phone from the
// installed one, when this computer still has a copy of what is installed.
// It returns nil ops when the whole APK has to be sent.
func (a *App) planDelta(ctx context.Context, t *target, pkg string, data []byte) (string, []delta.Op) {
	if pkg == "" {
		return "", nil
	}
	prev, err := os.ReadFile(apkCachePath(pkg))
	if err != nil {
		return "", nil
	}
	out, err := a.shortShell(ctx, t, "pm path "+shellQuote(pkg))
	paths := strings.Fields(out)
	if err != nil || len(paths) != 1 || !strings.HasPrefix(paths[0], "package:") {
		return "", nil
	}
	base := strings.TrimPrefix(paths[0], "package:")
	out, err = a.shortShell(ctx, t, "sha256sum "+shellQuote(base))
	if err != nil || !strings.HasPrefix(strings.TrimSpace(out), sha256Hex(prev)) {
		return "", nil
	}
	ops := delta.Diff(prev, data)
	if len(ops) > maxPieces || delta.Changed(ops) > int64(len(data))*3/4 {
		return "", nil
	}
	return base, ops
}

func changedBytes(data []byte, ops []delta.Op) []byte {
	var out []byte
	for _, op := range ops {
		if !op.Old {
			out = append(out, data[op.Off:op.Off+op.Len]...)
		}
	}
	return out
}

// assembleScript is the shell script that writes the new APK on the phone
// from pieces of the installed one and of the sent changes.
func assembleScript(base, part, out string, ops []delta.Op) string {
	var b strings.Builder
	b.WriteString("{\n")
	var at int64
	for _, op := range ops {
		src, off := part, at
		if op.Old {
			src, off = base, op.Off
		} else {
			at += op.Len
		}
		fmt.Fprintf(&b, "tail -c +%d %s | head -c %d\n", off+1, shellQuote(src), op.Len)
	}
	fmt.Fprintf(&b, "} > %s\n", shellQuote(out))
	return b.String()
}

func (a *App) runScript(ctx context.Context, t *target, script string) error {
	cctx, cancel := context.WithTimeout(ctx, chunkTimeout)
	defer cancel()
	if out, err := a.adb.Shell(cctx, t.Serial, script); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !a.alive(ctx, t.Serial) {
			return errLostConnection()
		}
		return errorf(exitError, "", "install failed: could not put the APK together on the phone: %s", strings.TrimSpace(out))
	}
	return nil
}

func apkCachePath(pkg string) string {
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "pocketwire", "apks", pkg+".apk")
}

// rememberAPK keeps a copy of what was installed, for the next delta.
func rememberAPK(pkg string, data []byte) {
	if pkg == "" {
		return
	}
	path := apkCachePath(pkg)
	if os.MkdirAll(filepath.Dir(path), 0o755) != nil {
		return
	}
	if os.WriteFile(path+".tmp", data, 0o644) == nil {
		_ = os.Rename(path+".tmp", path)
	}
}

// sendResumable appends the data to the file on the phone piece by piece.
// After a dropped connection it reconnects and continues from the bytes the
// phone already has, also on the next run.
func (a *App) sendResumable(ctx context.Context, t *target, src io.ReaderAt, total int64, remote, name string) (*target, error) {
	drops := 0
	var last int64 = -1
	for {
		have, err := a.remoteSize(ctx, t, remote)
		if err == nil && have > total {
			_, err = a.shortShell(ctx, t, "rm -f "+remote)
			have = 0
		}
		if err == nil && have == total {
			return t, nil
		}
		if err == nil {
			if have > last {
				drops = 0
				fmt.Fprintf(a.stderr, "  %s of %s\n", megabytes(have), megabytes(total))
			}
			last = have
			if err = a.appendChunk(ctx, t, remote, src, have, min(chunkSize, total-have)); err == nil {
				continue
			}
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if drops++; drops > maxDrops {
			return nil, errorf(exitDevice, "run the command again when the connection is steadier; it continues where it stopped",
				"install failed: the connection to the phone keeps dropping while sending %s", name)
		}
		fmt.Fprintf(a.stderr, "  connection dropped; reconnecting…\n")
		if err := sleep(ctx, 3*time.Second); err != nil {
			return nil, err
		}
		if nt, err := a.reconnect(ctx, t); err == nil {
			t = nt
		}
		_, _ = a.shortShell(ctx, t, "pkill -f 'tee -a [/]"+strings.TrimPrefix(remote, "/")+"'")
	}
}

func (a *App) remoteSize(ctx context.Context, t *target, path string) (int64, error) {
	out, err := a.shortShell(ctx, t, "stat -c %s "+path+" 2>/dev/null || echo 0")
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(strings.TrimSpace(out), 10, 64)
}

// appendChunk appends part of the data to the file on the phone. If the
// connection drops midway, the bytes that arrived stay and the size on the
// phone says where to go on, once the writer left behind has been stopped.
func (a *App) appendChunk(ctx context.Context, t *target, remote string, src io.ReaderAt, off, n int64) error {
	cctx, cancel := context.WithTimeout(ctx, chunkTimeout)
	defer cancel()
	cmd := a.adb.Command(cctx, "-s", t.Serial, "shell", "-T", "tee -a "+remote+" >/dev/null")
	cmd.Stdin = io.NewSectionReader(src, off, n)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("send: %v %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// reconnect gets a working connection to the same phone again.
func (a *App) reconnect(ctx context.Context, t *target) (*target, error) {
	if t.Device != "" || !adb.IsNetwork(t.Serial) {
		return a.device(ctx)
	}
	a.adb.Disconnect(ctx, t.Serial)
	cctx, cancel := context.WithTimeout(ctx, connectTimeout)
	err := a.adb.Connect(cctx, t.Serial)
	cancel()
	if err != nil {
		return nil, err
	}
	if state := a.waitState(ctx, t.Serial, connectTimeout); state != "device" {
		return nil, fmt.Errorf("%s is %s", t.Serial, state)
	}
	return t, nil
}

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
		if focus := parseFocus(out); focus != "" && !fromInstaller(focus) {
			continue
		}
		snap, err := a.dumpUI(ctx, t)
		if err != nil {
			continue
		}
		if n := confirmButton(snap.Nodes); n != nil && a.input(ctx, t, fmt.Sprintf("tap %d %d", n.X, n.Y)) == nil {
			fmt.Fprintf(a.stderr, "confirmed the install prompt on the phone (%q)\n", n.Text)
		}
	}
}

func fromInstaller(component string) bool {
	pkg, _, _ := strings.Cut(component, "/")
	return slices.Contains(installerApps, pkg)
}

// confirmButton finds the button that goes ahead with the install in a
// prompt from a system installer, matching its label exactly.
func confirmButton(nodes []uitree.Node) *uitree.Node {
	for _, label := range confirmLabels {
		for i, n := range nodes {
			if n.Clickable && n.Enabled && n.Text == label && slices.Contains(installerApps, n.Package) {
				return &nodes[i]
			}
		}
	}
	return nil
}

// shortShell runs a quick command on the phone, giving up if the connection
// stalls instead of waiting forever.
func (a *App) shortShell(ctx context.Context, t *target, cmd string) (string, error) {
	sctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	return a.adb.Shell(sctx, t.Serial, cmd)
}

func megabytes(n int64) string {
	return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
}

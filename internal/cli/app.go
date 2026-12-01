package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"github.com/Airsaid/PocketWire/internal/adb"
	"github.com/Airsaid/PocketWire/internal/config"
	"github.com/Airsaid/PocketWire/internal/tailscale"
)

var version = "dev"

const (
	exitError    = 1
	exitUsage    = 2
	exitDevice   = 3
	exitNotFound = 4
)

type App struct {
	stdout    io.Writer
	stderr    io.Writer
	jsonOut   bool
	deviceArg string

	adb      adb.Client
	cfg      *config.Config
	ts       *tailscale.Status
	tsLoaded bool
}

type handler func(context.Context, *App, []string) (any, error)

var commands = map[string]handler{
	"setup":   cmdSetup,
	"up":      cmdUp,
	"down":    cmdDown,
	"status":  cmdStatus,
	"devices": cmdDevices,
	"default": cmdDefault,
	"remove":  cmdRemove,
	"doctor":  cmdDoctor,
	"run":     cmdRun,
	"install": cmdInstall,
	"launch":  cmdLaunch,
	"stop":    cmdStop,
	"logs":    cmdLogs,
	"guide":   cmdGuide,
	"init":    cmdInit,
	"version": cmdVersion,
	"help":    cmdHelp,
}

var aliases = map[string]string{"-h": "help", "--help": "help", "--version": "version", "-v": "version"}

func Main(args []string) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return run(ctx, args, os.Stdout, os.Stderr)
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	a := &App{stdout: stdout, stderr: stderr}
	rest, err := a.takeGlobals(args, true)
	if err != nil {
		return a.finish(nil, err)
	}
	if len(rest) == 0 {
		fmt.Fprint(a.stdout, helpText)
		return exitUsage
	}
	name := rest[0]
	if alias, ok := aliases[name]; ok {
		name = alias
	}
	cmd, ok := commands[name]
	if !ok {
		return a.finish(nil, errorf(exitUsage, "run `pocketwire help` to list commands", "unknown command %q", rest[0]))
	}
	cmdArgs, err := a.takeGlobals(rest[1:], false)
	if err != nil {
		return a.finish(nil, err)
	}
	res, err := cmd(ctx, a, cmdArgs)
	if ctx.Err() != nil {
		return 130
	}
	return a.finish(res, err)
}

// takeGlobals removes --json and -d/--device. Leading mode stops at the first
// other argument so the caller can look up the command first.
func (a *App) takeGlobals(args []string, leading bool) ([]string, error) {
	var out []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			return append(out, args[i:]...), nil
		}
		name, value, hasValue := strings.Cut(arg, "=")
		switch {
		case name == "--json" || name == "-json":
			a.jsonOut = !hasValue || value == "true" || value == "1"
			continue
		case (name == "-d" || name == "--device") && hasValue:
			a.deviceArg = value
			continue
		case name == "-d" || name == "--device":
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "-") {
				return nil, errorf(exitUsage, "pass the phone's name or serial: -d <name>", "%s needs a value", arg)
			}
			a.deviceArg = args[i+1]
			i++
			continue
		}
		if leading {
			return append(out, args[i:]...), nil
		}
		out = append(out, arg)
	}
	return out, nil
}

type Error struct {
	Code int
	Msg  string
	Hint string
}

func (e *Error) Error() string { return e.Msg }

func errorf(code int, hint, format string, args ...any) error {
	return &Error{Code: code, Msg: fmt.Sprintf(format, args...), Hint: hint}
}

type exitStatus int

func (e exitStatus) Error() string { return fmt.Sprintf("exit status %d", int(e)) }

type texter interface{ Text() string }

type exitCoder interface{ ExitCode() int }

func (a *App) finish(res any, err error) int {
	if err != nil {
		var status exitStatus
		if errors.As(err, &status) {
			return int(status)
		}
		if errors.Is(err, context.Canceled) {
			return 130
		}
		ce := asError(err)
		if a.jsonOut {
			out := map[string]any{"ok": false, "error": ce.Msg, "code": ce.Code}
			if ce.Hint != "" {
				out["hint"] = ce.Hint
			}
			a.writeJSON(out)
		} else {
			fmt.Fprintf(a.stderr, "error: %s\n", ce.Msg)
			if ce.Hint != "" {
				fmt.Fprintf(a.stderr, "hint: %s\n", ce.Hint)
			}
		}
		return ce.Code
	}
	if res == nil {
		return 0
	}
	if a.jsonOut {
		a.writeJSON(withOK(res))
	} else if t, ok := res.(texter); ok {
		if s := strings.TrimRight(t.Text(), "\n"); s != "" {
			fmt.Fprintln(a.stdout, s)
		}
	} else {
		a.writeJSON(res)
	}
	if c, ok := res.(exitCoder); ok {
		return c.ExitCode()
	}
	return 0
}

func asError(err error) *Error {
	var ce *Error
	if errors.As(err, &ce) {
		return ce
	}
	msg := err.Error()
	return &Error{Code: exitError, Msg: msg, Hint: hintFor(msg)}
}

func hintFor(msg string) string {
	switch {
	case strings.Contains(msg, "INSTALL_FAILED_USER_RESTRICTED"):
		return "on Xiaomi/HyperOS, turn on Developer options › Install via USB, and allow the prompt on the phone"
	case strings.Contains(msg, "INJECT_EVENTS"):
		return "on Xiaomi/HyperOS, turn on Developer options › USB debugging (Security settings)"
	case strings.Contains(msg, "INSTALL_FAILED_UPDATE_INCOMPATIBLE"):
		return "sign the APK with the same key as the installed app, or uninstall the existing app on the phone first"
	case strings.Contains(msg, "INSTALL_FAILED_VERSION_DOWNGRADE"):
		return "build an APK with a version code at least as high as the installed version"
	case strings.Contains(msg, "device offline"), strings.Contains(msg, "device '") && strings.Contains(msg, "not found"):
		return "run `pocketwire up` to reconnect, or `pocketwire doctor` to see what is wrong"
	}
	return ""
}

func withOK(res any) any {
	data, err := json.Marshal(res)
	if err != nil {
		return res
	}
	var obj map[string]any
	if json.Unmarshal(data, &obj) != nil {
		return map[string]any{"ok": true, "result": res}
	}
	obj["ok"] = true
	return obj
}

func (a *App) writeJSON(v any) {
	enc := json.NewEncoder(a.stdout)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func newFlags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

// parse accepts flags before and after positional arguments; everything after
// `--` is positional.
func (a *App) parse(fs *flag.FlagSet, usage string, args []string) ([]string, error) {
	head, tail := args, []string(nil)
	for i, s := range args {
		if s == "--" {
			head, tail = args[:i], args[i+1:]
			break
		}
	}
	var pos []string
	for {
		if err := fs.Parse(head); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				fmt.Fprintf(a.stdout, "usage: %s\n", usage)
				fs.SetOutput(a.stdout)
				fs.PrintDefaults()
				return nil, exitStatus(0)
			}
			return nil, errorf(exitUsage, "usage: "+usage, "%v", err)
		}
		head = fs.Args()
		if len(head) == 0 {
			break
		}
		pos = append(pos, head[0])
		head = head[1:]
	}
	return append(pos, tail...), nil
}

type stringList []string

func (s *stringList) String() string     { return strings.Join(*s, ",") }
func (s *stringList) Set(v string) error { *s = append(*s, v); return nil }

func (a *App) needADB() error {
	if a.adb.Path != "" {
		return nil
	}
	p, err := adb.Locate()
	if err != nil {
		return errorf(exitError, "install Android SDK Platform-Tools ("+installHint(toolADB)+") or set ANDROID_HOME", "adb not found")
	}
	a.adb = adb.Client{Path: p}
	return nil
}

func (a *App) config() (*config.Config, error) {
	if a.cfg != nil {
		return a.cfg, nil
	}
	cfg, err := config.Load()
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	a.cfg = cfg
	return cfg, nil
}

// tailscale returns this computer's Tailscale status, or nil when Tailscale is not installed.
func (a *App) tailscale(ctx context.Context) *tailscale.Status {
	if a.tsLoaded {
		return a.ts
	}
	a.tsLoaded = true
	path := tailscale.Locate()
	if path == "" {
		return nil
	}
	tctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	st, err := tailscale.Get(tctx, path)
	if err != nil {
		st = &tailscale.Status{BackendState: "Unavailable"}
	}
	a.ts = st
	return st
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func cmdVersion(context.Context, *App, []string) (any, error) {
	return textResult{Version: buildVersion()}, nil
}

func buildVersion() string {
	if version != "dev" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return strings.TrimPrefix(info.Main.Version, "v")
	}
	return version
}

type textResult struct {
	Version string `json:"version"`
}

func (r textResult) Text() string { return "pocketwire " + r.Version }

func cmdHelp(_ context.Context, a *App, _ []string) (any, error) {
	fmt.Fprint(a.stdout, helpText)
	return nil, nil
}

const helpText = `pocketwire — build, install and run an Android app on a local or remote device.

Plug in a phone, allow USB debugging, then run this in your Android project:
  pocketwire run             build, install and launch the app
  pocketwire logs <package>  read its logs

To unplug the phone, run pocketwire setup once over USB. On the same LAN,
PocketWire connects directly. For use away from home, first connect the phone
and computer to the same Tailscale network. Then use pocketwire run as usual,
or pocketwire up for Android Studio. After a phone reboot, plug it in by USB
and run pocketwire up once to restore network debugging.

Apps
  run [--module M] [--variant debug] [--no-build]
  install <apk> | launch <pkg> [--restart] | stop <pkg>
  logs [pkg] [--lines 200] [--level E] [--crash] [--follow] [--clear]

Connection
  setup [--name N]           set up the phone on USB for network debugging
  up [--watch]               connect now; --watch keeps reconnecting
  down [--close]             disconnect; --close also stops network debugging
  status                     where the phone is and how it is reached
  devices | default <name> | remove <name>
  doctor                     check the environment and device connection

Agent guide
  guide                      print the guide for AI agents
  init [--dir D]             install that guide as an agent skill

Global: --json (machine output), -d <name|serial> (pick a phone; also POCKETWIRE_DEVICE
or ANDROID_SERIAL).
Exit codes: 0 ok, 1 error, 2 usage, 3 phone unreachable, 4 APK or launchable app not found.
`

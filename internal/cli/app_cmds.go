package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

type runResult struct {
	Device       string `json:"device"`
	Transport    string `json:"transport"`
	Package      string `json:"package"`
	APK          string `json:"apk"`
	Activity     string `json:"activity"`
	LaunchTimeMs int    `json:"launchTimeMs,omitempty"`
}

func (r runResult) Text() string {
	s := fmt.Sprintf("Launched %s on %s", r.Activity, r.Device)
	if r.LaunchTimeMs > 0 {
		s += fmt.Sprintf(" in %d ms", r.LaunchTimeMs)
	}
	return s + "\nNext: `pocketwire ui` to see the screen, `pocketwire logs " + r.Package + "` for its log."
}

func cmdRun(ctx context.Context, a *App, args []string) (any, error) {
	fs := newFlags("run")
	project := fs.String("project", ".", "Android project directory (searched upwards for gradlew)")
	module := fs.String("module", "", "application module, such as app or :apps:phone (default: found from the build files)")
	variant := fs.String("variant", "debug", "build variant, such as debug or freeDebug")
	noBuild := fs.Bool("no-build", false, "install the APK from the last build without building")
	verbose := fs.Bool("verbose", false, "show all Gradle output")
	if _, err := a.parse(fs, "pocketwire run [--project .] [--module M] [--variant debug] [--no-build] [--verbose]", args); err != nil {
		return nil, err
	}
	root, gradlew, err := findGradle(*project)
	if err != nil {
		return nil, err
	}
	if *module == "" {
		if *module, err = findAppModule(root); err != nil {
			return nil, err
		}
	}
	t, err := a.device(ctx)
	if err != nil {
		return nil, err
	}
	moduleDir := filepath.Join(root, filepath.FromSlash(strings.ReplaceAll(strings.Trim(*module, ":"), ":", "/")))
	if !*noBuild {
		task := ":" + strings.Trim(*module, ":") + ":assemble" + upperFirst(*variant)
		gradleArgs := []string{task, "--console=plain"}
		if !*verbose {
			gradleArgs = append(gradleArgs, "-q")
		}
		fmt.Fprintf(a.stderr, "building %s…\n", task)
		cmd := exec.CommandContext(ctx, gradlew, gradleArgs...)
		cmd.Dir = root
		cmd.Stdout, cmd.Stderr = a.stderr, a.stderr
		cmd.Env = append(os.Environ(), "ANDROID_SERIAL="+t.Serial)
		if err := cmd.Run(); err != nil {
			return nil, errorf(exitError, "fix the build error shown above, or run again with --verbose", "gradle %s failed: %v", task, err)
		}
	}
	apk, appID, err := a.findAPK(ctx, t, moduleDir, *variant)
	if err != nil {
		return nil, err
	}
	if t, err = a.install(ctx, t, apk, appID); err != nil {
		return nil, err
	}
	activity, ms, err := a.launch(ctx, t, appID, "", true)
	if err != nil {
		return nil, err
	}
	return runResult{Device: t.describe(), Transport: t.Transport, Package: appID, APK: apk, Activity: activity, LaunchTimeMs: ms}, nil
}

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func findGradle(project string) (root, gradlew string, err error) {
	dir, err := filepath.Abs(project)
	if err != nil {
		return "", "", err
	}
	name := "gradlew"
	if runtime.GOOS == "windows" {
		name = "gradlew.bat"
	}
	for {
		p := filepath.Join(dir, name)
		if _, err := os.Stat(p); err == nil {
			return dir, p, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", "", errorf(exitUsage, "run inside an Android project, or pass --project <dir>", "no gradlew found from %s upwards", project)
		}
		dir = parent
	}
}

var appPlugin = regexp.MustCompile(`(?i)android[._-]?application`)

// findAppModule finds the one module whose build file applies the Android
// application plugin, directly or through a version-catalog or convention alias.
func findAppModule(root string) (string, error) {
	var modules []string
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		if d.IsDir() {
			name := d.Name()
			if path != root && (strings.HasPrefix(name, ".") || name == "build" || name == "node_modules" || name == "buildSrc" ||
				name == "build-logic" || name == "gradle" || strings.Count(rel, string(filepath.Separator)) >= 3) {
				return filepath.SkipDir
			}
			return nil
		}
		if path == filepath.Join(root, d.Name()) || (d.Name() != "build.gradle" && d.Name() != "build.gradle.kts") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		for _, line := range strings.Split(string(data), "\n") {
			if appPlugin.MatchString(line) && !strings.Contains(line, "apply false") && !strings.HasPrefix(strings.TrimSpace(line), "//") {
				modules = append(modules, ":"+strings.ReplaceAll(filepath.ToSlash(filepath.Dir(rel)), "/", ":"))
				break
			}
		}
		return nil
	})
	switch len(modules) {
	case 1:
		return modules[0], nil
	case 0:
		return "", errorf(exitUsage, "pass --module <module>", "no Android application module found under %s", root)
	}
	for _, m := range modules {
		if m == ":app" {
			return m, nil
		}
	}
	return "", errorf(exitUsage, "pass --module, one of: "+strings.Join(modules, ", "), "%d application modules found", len(modules))
}

type outputMetadata struct {
	ApplicationID string `json:"applicationId"`
	VariantName   string `json:"variantName"`
	Elements      []struct {
		OutputFile string `json:"outputFile"`
		Filters    []struct {
			FilterType string `json:"filterType"`
			Value      string `json:"value"`
		} `json:"filters"`
	} `json:"elements"`
}

// findAPK reads the output-metadata.json Gradle writes next to each APK, which
// names the application ID and the APK for every ABI split.
func (a *App) findAPK(ctx context.Context, t *target, moduleDir, variant string) (string, string, error) {
	base := filepath.Join(moduleDir, "build", "outputs", "apk")
	var found []string
	_ = filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && d.Name() == "output-metadata.json" {
			found = append(found, path)
		}
		return nil
	})
	for _, path := range found {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var md outputMetadata
		if json.Unmarshal(data, &md) != nil || !strings.EqualFold(md.VariantName, variant) || len(md.Elements) == 0 {
			continue
		}
		pick, err := a.pickSplit(ctx, t, md)
		if err != nil {
			return "", "", err
		}
		return filepath.Join(filepath.Dir(path), pick), md.ApplicationID, nil
	}
	return "", "", errorf(exitNotFound, "build it first (drop --no-build), or check --module and --variant", "no APK for variant %q under %s", variant, base)
}

// pickSplit chooses the universal APK, or else the ABI split the phone prefers most.
func (a *App) pickSplit(ctx context.Context, t *target, md outputMetadata) (string, error) {
	byABI := map[string]string{}
	for _, el := range md.Elements {
		abi := ""
		for _, f := range el.Filters {
			if f.FilterType == "ABI" {
				abi = f.Value
			}
		}
		if abi == "" {
			return el.OutputFile, nil
		}
		byABI[abi] = el.OutputFile
	}
	out, _ := a.adb.Shell(ctx, t.Serial, "getprop ro.product.cpu.abilist")
	abis := strings.Split(strings.TrimSpace(out), ",")
	for _, abi := range abis {
		if apk, ok := byABI[strings.TrimSpace(abi)]; ok {
			return apk, nil
		}
	}
	var built []string
	for abi := range byABI {
		built = append(built, abi)
	}
	return "", errorf(exitError, "build a split for the phone's ABI, or a universal APK",
		"no APK fits the phone (%s); built for %s", strings.TrimSpace(out), strings.Join(built, ", "))
}

// installFailure picks the line of adb's install output that says why it failed.
func installFailure(out string) string {
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "Failure [") || strings.Contains(line, "INSTALL_") {
			return strings.TrimSpace(line)
		}
	}
	return lastLine(out)
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

var totalTime = regexp.MustCompile(`TotalTime:\s*(\d+)`)

func (a *App) launch(ctx context.Context, t *target, pkg, activity string, restart bool) (string, int, error) {
	component := activity
	if component == "" {
		out, _ := a.adb.Shell(ctx, t.Serial, "cmd package resolve-activity --brief -c android.intent.category.LAUNCHER "+shellQuote(pkg))
		if line := lastLine(out); strings.Contains(line, "/") {
			component = line
		}
	} else if !strings.Contains(component, "/") {
		component = pkg + "/" + component
	}
	if component == "" {
		return "", 0, errorf(exitNotFound, "check the package name with `pocketwire shell pm list packages <part-of-name>`", "%s is not installed or has no launcher activity", pkg)
	}
	if restart {
		_, _ = a.adb.Shell(ctx, t.Serial, "am force-stop "+shellQuote(pkg))
	}
	out, err := a.adb.Combined(ctx, "-s", t.Serial, "shell", "am start -W -n "+shellQuote(component))
	if err != nil || strings.Contains(out, "Error") {
		return "", 0, errorf(exitError, hintFor(out), "launch %s failed: %s", component, strings.TrimSpace(out))
	}
	ms := 0
	if m := totalTime.FindStringSubmatch(out); m != nil {
		ms, _ = strconv.Atoi(m[1])
	}
	return component, ms, nil
}

func cmdInstall(ctx context.Context, a *App, args []string) (any, error) {
	pos, err := a.parse(newFlags("install"), "pocketwire install <apk>", args)
	if err != nil {
		return nil, err
	}
	if len(pos) != 1 {
		return nil, errorf(exitUsage, "usage: pocketwire install <apk>", "name one .apk file")
	}
	t, err := a.device(ctx)
	if err != nil {
		return nil, err
	}
	if t, err = a.install(ctx, t, pos[0], ""); err != nil {
		return nil, err
	}
	return messageResult{Message: "installed " + filepath.Base(pos[0]) + " on " + t.describe()}, nil
}

func cmdLaunch(ctx context.Context, a *App, args []string) (any, error) {
	fs := newFlags("launch")
	activity := fs.String("activity", "", "activity to start instead of the launcher one")
	restart := fs.Bool("restart", false, "stop the app first")
	pos, err := a.parse(fs, "pocketwire launch <package> [--activity A] [--restart]", args)
	if err != nil {
		return nil, err
	}
	if len(pos) != 1 {
		return nil, errorf(exitUsage, "usage: pocketwire launch <package>", "name one package")
	}
	t, err := a.device(ctx)
	if err != nil {
		return nil, err
	}
	component, ms, err := a.launch(ctx, t, pos[0], *activity, *restart)
	if err != nil {
		return nil, err
	}
	return runResult{Device: t.describe(), Transport: t.Transport, Package: pos[0], Activity: component, LaunchTimeMs: ms}, nil
}

func cmdStop(ctx context.Context, a *App, args []string) (any, error) {
	pos, err := a.parse(newFlags("stop"), "pocketwire stop <package>", args)
	if err != nil {
		return nil, err
	}
	if len(pos) != 1 {
		return nil, errorf(exitUsage, "usage: pocketwire stop <package>", "name one package")
	}
	t, err := a.device(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := a.adb.Shell(ctx, t.Serial, "am force-stop "+shellQuote(pos[0])); err != nil {
		return nil, err
	}
	return messageResult{Message: "stopped " + pos[0]}, nil
}

func cmdOpen(ctx context.Context, a *App, args []string) (any, error) {
	pos, err := a.parse(newFlags("open"), "pocketwire open <url>", args)
	if err != nil {
		return nil, err
	}
	if len(pos) != 1 {
		return nil, errorf(exitUsage, "usage: pocketwire open <url>", "name one URL or deep link")
	}
	t, err := a.device(ctx)
	if err != nil {
		return nil, err
	}
	out, err := a.adb.Combined(ctx, "-s", t.Serial, "shell", "am start -W -a android.intent.action.VIEW -d "+shellQuote(pos[0]))
	if err != nil || strings.Contains(out, "Error") {
		return nil, errorf(exitError, "check that an installed app handles this link", "open %s failed: %s", pos[0], strings.TrimSpace(out))
	}
	return messageResult{Message: "opened " + pos[0]}, nil
}

type logsResult struct {
	Package string   `json:"package,omitempty"`
	PID     string   `json:"pid,omitempty"`
	Buffer  string   `json:"buffer"`
	Note    string   `json:"note,omitempty"`
	Lines   []string `json:"lines"`
}

func (r logsResult) Text() string {
	var b strings.Builder
	if r.Note != "" {
		b.WriteString("# " + r.Note + "\n")
	}
	b.WriteString(strings.Join(r.Lines, "\n"))
	return b.String()
}

func cmdLogs(ctx context.Context, a *App, args []string) (any, error) {
	fs := newFlags("logs")
	lines := fs.Int("lines", 200, "how many recent lines")
	level := fs.String("level", "", "lowest level to show: V, D, I, W, E or F")
	follow := fs.Bool("follow", false, "keep streaming until interrupted")
	crash := fs.Bool("crash", false, "show the crash buffer (stack traces of crashes)")
	clear := fs.Bool("clear", false, "clear the log")
	pos, err := a.parse(fs, "pocketwire logs [package] [--lines 200] [--level E] [--crash] [--follow] [--clear]", args)
	if err != nil {
		return nil, err
	}
	t, err := a.device(ctx)
	if err != nil {
		return nil, err
	}
	if *clear {
		if _, err := a.adb.Shell(ctx, t.Serial, "logcat -c"); err != nil {
			return nil, err
		}
		return messageResult{Message: "log cleared"}, nil
	}
	res := logsResult{Buffer: "main", Lines: []string{}}
	if len(pos) > 0 {
		res.Package = pos[0]
	}
	if res.Package != "" && !*crash {
		out, _ := a.adb.Shell(ctx, t.Serial, "pidof "+shellQuote(res.Package))
		if fields := strings.Fields(out); len(fields) > 0 {
			res.PID = fields[0]
		} else if !*follow {
			*crash = true
			res.Note = res.Package + " is not running; showing the crash log instead"
		} else {
			res.Note = res.Package + " is not running; following the whole log"
		}
	}
	logArgs := []string{"-s", t.Serial, "logcat", "-v", "threadtime"}
	if *crash {
		res.Buffer = "crash"
		logArgs = append(logArgs, "-b", "crash")
	}
	if res.PID != "" {
		logArgs = append(logArgs, "--pid="+res.PID)
	}
	if !*follow {
		logArgs = append(logArgs, "-d", "-t", strconv.Itoa(*lines))
	}
	if *level != "" {
		logArgs = append(logArgs, "*:"+strings.ToUpper((*level)[:1]))
	}
	if *follow {
		if res.Note != "" {
			fmt.Fprintln(a.stderr, "# "+res.Note)
		}
		cmd := a.adb.Command(ctx, logArgs...)
		cmd.Stdout, cmd.Stderr = a.stdout, a.stderr
		_ = cmd.Run()
		return nil, nil
	}
	out, err := a.adb.Run(ctx, logArgs...)
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		if line != "" && !strings.HasPrefix(line, "--------- beginning of") {
			res.Lines = append(res.Lines, line)
		}
	}
	if res.Package != "" && res.Buffer == "crash" {
		res.Lines = crashLinesFor(res.Lines, res.Package)
		if len(res.Lines) == 0 {
			res.Note = strings.TrimPrefix(res.Note+"; ", "; ") + "no crash of " + res.Package + " in the crash log"
		}
	}
	if len(res.Lines) == 0 && res.Note == "" {
		res.Note = "no log lines"
	}
	return res, nil
}

// crashLinesFor keeps the crash-log lines of the processes that name the package,
// such as "Process: com.example, PID: 1234" and the stack trace that follows.
func crashLinesFor(lines []string, pkg string) []string {
	pidOf := func(line string) string {
		if fields := strings.Fields(line); len(fields) > 2 {
			return fields[2]
		}
		return ""
	}
	names := regexp.MustCompile(`(^|[^\w.])` + regexp.QuoteMeta(pkg) + `([^\w.]|$)`)
	pids := map[string]bool{}
	for _, line := range lines {
		if names.MatchString(line) {
			pids[pidOf(line)] = true
		}
	}
	var out []string
	for _, line := range lines {
		if pids[pidOf(line)] {
			out = append(out, line)
		}
	}
	return out
}

type shotResult struct {
	Path   string `json:"path"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

func (r shotResult) Text() string { return fmt.Sprintf("%s (%dx%d)", r.Path, r.Width, r.Height) }

func cmdScreenshot(ctx context.Context, a *App, args []string) (any, error) {
	fs := newFlags("screenshot")
	out := fs.String("out", "", "where to save the PNG (default: a new file in the temp directory)")
	if _, err := a.parse(fs, "pocketwire screenshot [--out file.png]", args); err != nil {
		return nil, err
	}
	t, err := a.device(ctx)
	if err != nil {
		return nil, err
	}
	data, err := a.adb.Output(ctx, "-s", t.Serial, "exec-out", "screencap", "-p")
	if err != nil {
		return nil, err
	}
	img, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, errorf(exitError, "unlock the phone and try again", "the phone did not return a PNG screenshot")
	}
	path := *out
	if path == "" {
		path = filepath.Join(os.TempDir(), "pocketwire", "screen-"+time.Now().Format("20060102-150405.000")+".png")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return nil, err
	}
	abs, _ := filepath.Abs(path)
	return shotResult{Path: abs, Width: img.Width, Height: img.Height}, nil
}

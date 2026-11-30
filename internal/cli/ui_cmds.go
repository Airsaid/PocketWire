package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Airsaid/PocketWire/internal/uitree"
)

const uiMarker = "__POCKETWIRE_UI__"

type snapshot struct {
	Focus  string        `json:"focus,omitempty"`
	Screen [2]int        `json:"screen"`
	Nodes  []uitree.Node `json:"elements"`
}

func (a *App) dumpUI(ctx context.Context, t *target) (*snapshot, error) {
	script := "dumpsys window 2>/dev/null | grep -m1 mCurrentFocus; " + screenProbe + "; echo " + uiMarker +
		"; f=/data/local/tmp/pocketwire-ui-$$.xml; uiautomator dump $f >/dev/null 2>&1; cat $f 2>/dev/null; rm -f $f"
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		out, err := a.adb.Shell(ctx, t.Serial, script)
		if err != nil {
			return nil, err
		}
		head, body, _ := strings.Cut(out, uiMarker)
		nodes, err := uitree.Parse([]byte(body))
		if err == nil {
			snap := &snapshot{Focus: parseFocus(head), Nodes: nodes}
			if w, h, ok := parseLogicalFrame(head); ok {
				snap.Screen = [2]int{w, h}
			} else {
				snap.Screen = [2]int{nodes[0].Bounds[2], nodes[0].Bounds[3]}
			}
			return snap, nil
		}
		lastErr = err
		if err := sleep(ctx, 600*time.Millisecond); err != nil {
			return nil, err
		}
	}
	return nil, errorf(exitError, "the screen may be animating, locked or protected; try again, or use `pocketwire screenshot`",
		"could not read the screen's elements: %v", lastErr)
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

type uiResult struct {
	snapshot
}

func (r uiResult) Text() string {
	var b strings.Builder
	if r.Focus != "" {
		fmt.Fprintf(&b, "focus: %s\n", r.Focus)
	}
	fmt.Fprintf(&b, "screen: %dx%d (tap coordinates follow @x,y)\n", r.Screen[0], r.Screen[1])
	for _, n := range r.Nodes {
		b.WriteString(uitree.Format(n) + "\n")
	}
	return b.String()
}

func cmdUI(ctx context.Context, a *App, args []string) (any, error) {
	fs := newFlags("ui")
	all := fs.Bool("all", false, "list every element, including empty layout containers")
	if _, err := a.parse(fs, "pocketwire ui [--all]", args); err != nil {
		return nil, err
	}
	t, err := a.device(ctx)
	if err != nil {
		return nil, err
	}
	snap, err := a.dumpUI(ctx, t)
	if err != nil {
		return nil, err
	}
	if !*all {
		snap.Nodes = uitree.Interesting(snap.Nodes)
	}
	return uiResult{*snap}, nil
}

// input runs `input …` and turns the exceptions it prints into errors.
func (a *App) input(ctx context.Context, t *target, args string) error {
	out, err := a.adb.Combined(ctx, "-s", t.Serial, "shell", "input "+args)
	if err != nil || strings.Contains(out, "Exception") {
		msg := strings.TrimSpace(out)
		if msg == "" && err != nil {
			msg = err.Error()
		}
		return errorf(exitError, hintFor(msg), "input %s failed: %s", args, firstLine(msg))
	}
	return nil
}

func selectorFlags(name string) (*flagSelector, *flag.FlagSet) {
	fs := newFlags(name)
	sel := &flagSelector{}
	fs.StringVar(&sel.text, "text", "", "match the element's text")
	fs.StringVar(&sel.desc, "desc", "", "match the element's content description")
	fs.StringVar(&sel.id, "id", "", "match the element's resource id, with or without the package")
	return sel, fs
}

type flagSelector struct{ text, desc, id string }

func (f *flagSelector) selector(pos []string) uitree.Selector {
	return uitree.Selector{Any: strings.Join(pos, " "), Text: f.text, Desc: f.desc, ID: f.id}
}

type tapResult struct {
	X       int          `json:"x"`
	Y       int          `json:"y"`
	Long    bool         `json:"long,omitempty"`
	Element *uitree.Node `json:"element,omitempty"`
}

func (r tapResult) Text() string {
	verb := "tapped"
	if r.Long {
		verb = "long-pressed"
	}
	if r.Element != nil {
		return fmt.Sprintf("%s %s", verb, uitree.Format(*r.Element))
	}
	return fmt.Sprintf("%s %d,%d", verb, r.X, r.Y)
}

func cmdTap(ctx context.Context, a *App, args []string) (any, error) {
	sel, fs := selectorFlags("tap")
	nth := fs.Int("nth", 0, "which match to tap when several match (1-based)")
	long := fs.Bool("long", false, "long-press")
	usage := "pocketwire tap <text> | tap <x> <y> | tap --id <id> | --desc <d> | --text <t> [--nth N] [--long]"
	pos, err := a.parse(fs, usage, args)
	if err != nil {
		return nil, err
	}
	t, err := a.device(ctx)
	if err != nil {
		return nil, err
	}
	res := tapResult{Long: *long}
	if x, y, ok := coords(pos); ok {
		if sel.text != "" || sel.desc != "" || sel.id != "" {
			return nil, errorf(exitUsage, "usage: "+usage, "give either coordinates or --text/--desc/--id, not both")
		}
		res.X, res.Y = x, y
	} else {
		s := sel.selector(pos)
		if s.Empty() {
			return nil, errorf(exitUsage, "usage: "+usage, "say what to tap")
		}
		n, err := a.findOne(ctx, t, s, *nth)
		if err != nil {
			return nil, err
		}
		res.X, res.Y, res.Element = n.X, n.Y, n
	}
	cmd := fmt.Sprintf("tap %d %d", res.X, res.Y)
	if *long {
		cmd = fmt.Sprintf("swipe %d %d %d %d 800", res.X, res.Y, res.X, res.Y)
	}
	if err := a.input(ctx, t, cmd); err != nil {
		return nil, err
	}
	return res, nil
}

func coords(pos []string) (int, int, bool) {
	if len(pos) != 2 {
		return 0, 0, false
	}
	x, errX := strconv.Atoi(pos[0])
	y, errY := strconv.Atoi(pos[1])
	return x, y, errX == nil && errY == nil
}

func (a *App) findOne(ctx context.Context, t *target, s uitree.Selector, nth int) (*uitree.Node, error) {
	snap, err := a.dumpUI(ctx, t)
	if err != nil {
		return nil, err
	}
	matches := uitree.Match(snap.Nodes, s)
	switch {
	case len(matches) == 0:
		return nil, errorf(exitNotFound, "run `pocketwire ui` to see what is on screen; scroll if it may be below", "no element matches %s", s)
	case nth > 0 && nth <= len(matches):
		return &matches[nth-1], nil
	case nth > len(matches):
		return nil, errorf(exitNotFound, fmt.Sprintf("pass --nth 1 to %d", len(matches)), "only %d element(s) match %s", len(matches), s)
	case len(matches) > 1:
		var lines []string
		for i, m := range matches {
			if i == 10 {
				lines = append(lines, "  …")
				break
			}
			lines = append(lines, fmt.Sprintf("  %d. %s", i+1, uitree.Format(m)))
		}
		return nil, errorf(exitNotFound, "pass --nth N, a more exact text, or the coordinates",
			"%d elements match %s:\n%s", len(matches), s, strings.Join(lines, "\n"))
	}
	return &matches[0], nil
}

type waitResult struct {
	Gone      bool         `json:"gone,omitempty"`
	ElapsedMs int64        `json:"elapsedMs"`
	Element   *uitree.Node `json:"element,omitempty"`
}

func (r waitResult) Text() string {
	if r.Element != nil {
		return fmt.Sprintf("found after %d ms: %s", r.ElapsedMs, uitree.Format(*r.Element))
	}
	return fmt.Sprintf("gone after %d ms", r.ElapsedMs)
}

func cmdWait(ctx context.Context, a *App, args []string) (any, error) {
	sel, fs := selectorFlags("wait")
	gone := fs.Bool("gone", false, "wait until nothing matches")
	timeout := fs.Duration("timeout", 10*time.Second, "how long to wait")
	usage := "pocketwire wait <text> | --id <id> | --desc <d> [--gone] [--timeout 10s]"
	pos, err := a.parse(fs, usage, args)
	if err != nil {
		return nil, err
	}
	s := sel.selector(pos)
	if s.Empty() {
		return nil, errorf(exitUsage, "usage: "+usage, "say what to wait for")
	}
	t, err := a.device(ctx)
	if err != nil {
		return nil, err
	}
	start := time.Now()
	deadline, cancel := context.WithDeadline(ctx, start.Add(*timeout+3*time.Second))
	defer cancel()
	for {
		snap, err := a.dumpUI(deadline, t)
		switch {
		case ctx.Err() != nil:
			return nil, ctx.Err()
		case err == nil:
			matches := uitree.Match(snap.Nodes, s)
			if !*gone && len(matches) > 0 {
				return waitResult{ElapsedMs: time.Since(start).Milliseconds(), Element: &matches[0]}, nil
			}
			if *gone && len(matches) == 0 {
				return waitResult{Gone: true, ElapsedMs: time.Since(start).Milliseconds()}, nil
			}
		case deadline.Err() == nil && !isCLIError(err):
			return nil, errorf(exitDevice, "run `pocketwire status` to check the connection", "lost the phone while waiting: %v", err)
		}
		if deadline.Err() != nil || time.Since(start) > *timeout {
			what := "for " + s.String()
			if *gone {
				what = "until " + s.String() + " is gone"
			}
			return nil, errorf(exitNotFound, "run `pocketwire ui` to see what is on screen", "timed out after %s waiting %s", *timeout, what)
		}
		if err := sleep(ctx, 400*time.Millisecond); err != nil {
			return nil, err
		}
	}
}

func isCLIError(err error) bool {
	var ce *Error
	return errors.As(err, &ce)
}

func cmdSwipe(ctx context.Context, a *App, args []string) (any, error) {
	fs := newFlags("swipe")
	ms := fs.Int("ms", 300, "duration in milliseconds")
	pos, err := a.parse(fs, "pocketwire swipe <x1> <y1> <x2> <y2> [--ms 300]", args)
	if err != nil {
		return nil, err
	}
	var v [4]int
	if len(pos) != 4 {
		return nil, errorf(exitUsage, "usage: pocketwire swipe <x1> <y1> <x2> <y2>", "give four coordinates")
	}
	for i, p := range pos {
		if v[i], err = strconv.Atoi(p); err != nil {
			return nil, errorf(exitUsage, "coordinates are whole numbers", "bad coordinate %q", p)
		}
	}
	t, err := a.device(ctx)
	if err != nil {
		return nil, err
	}
	if err := a.input(ctx, t, fmt.Sprintf("swipe %d %d %d %d %d", v[0], v[1], v[2], v[3], *ms)); err != nil {
		return nil, err
	}
	return messageResult{Message: fmt.Sprintf("swiped %d,%d → %d,%d", v[0], v[1], v[2], v[3])}, nil
}

var logicalFrame = regexp.MustCompile(`logicalFrame=\[0, 0, (\d+), (\d+)\]`)
var physicalSize = regexp.MustCompile(`(?:Override|Physical) size: (\d+)x(\d+)`)

const screenProbe = "dumpsys input 2>/dev/null | grep -m1 'logicalFrame=\\[0, 0, [1-9]'"

func parseLogicalFrame(s string) (int, int, bool) {
	m := logicalFrame.FindStringSubmatch(s)
	if m == nil {
		return 0, 0, false
	}
	w, _ := strconv.Atoi(m[1])
	h, _ := strconv.Atoi(m[2])
	return w, h, true
}

// screenSize returns the size in the current orientation.
func (a *App) screenSize(ctx context.Context, t *target) (int, int, error) {
	out, _ := a.adb.Shell(ctx, t.Serial, screenProbe)
	if w, h, ok := parseLogicalFrame(out); ok {
		return w, h, nil
	}
	out, err := a.adb.Shell(ctx, t.Serial, "wm size; dumpsys input 2>/dev/null | grep -m1 SurfaceOrientation")
	if err != nil {
		return 0, 0, err
	}
	matches := physicalSize.FindAllStringSubmatch(out, -1)
	if len(matches) == 0 {
		return 0, 0, fmt.Errorf("cannot read the screen size from %q", strings.TrimSpace(out))
	}
	m := matches[len(matches)-1]
	w, _ := strconv.Atoi(m[1])
	h, _ := strconv.Atoi(m[2])
	if o := surfaceOrientation.FindStringSubmatch(out); o != nil && (o[1] == "1" || o[1] == "3") {
		w, h = h, w
	}
	return w, h, nil
}

var surfaceOrientation = regexp.MustCompile(`SurfaceOrientation:\s*(\d)`)

func cmdScroll(ctx context.Context, a *App, args []string) (any, error) {
	usage := "pocketwire scroll <down|up|left|right>   (the direction of the content you want to see)"
	pos, err := a.parse(newFlags("scroll"), usage, args)
	if err != nil {
		return nil, err
	}
	if len(pos) != 1 {
		return nil, errorf(exitUsage, "usage: "+usage, "say which way to scroll")
	}
	t, err := a.device(ctx)
	if err != nil {
		return nil, err
	}
	w, h, err := a.screenSize(ctx, t)
	if err != nil {
		return nil, err
	}
	x1, y1, x2, y2 := w/2, h/2, w/2, h/2
	switch pos[0] {
	case "down":
		y1, y2 = h*7/10, h*3/10
	case "up":
		y1, y2 = h*3/10, h*7/10
	case "right":
		x1, x2 = w*8/10, w*2/10
	case "left":
		x1, x2 = w*2/10, w*8/10
	default:
		return nil, errorf(exitUsage, "usage: "+usage, "unknown direction %q", pos[0])
	}
	if err := a.input(ctx, t, fmt.Sprintf("swipe %d %d %d %d 350", x1, y1, x2, y2)); err != nil {
		return nil, err
	}
	return messageResult{Message: "scrolled " + pos[0]}, nil
}

func cmdType(ctx context.Context, a *App, args []string) (any, error) {
	fs := newFlags("type")
	enter := fs.Bool("enter", false, "press Enter afterwards")
	pos, err := a.parse(fs, "pocketwire type <text> [--enter]   (use -- before text that starts with -)", args)
	if err != nil {
		return nil, err
	}
	text := strings.Join(pos, " ")
	if text == "" && !*enter {
		return nil, errorf(exitUsage, "usage: pocketwire type <text>", "say what to type")
	}
	t, err := a.device(ctx)
	if err != nil {
		return nil, err
	}
	via := "input"
	if text != "" {
		if isPlainASCII(text) && !strings.Contains(text, "%s") {
			err = a.input(ctx, t, "text "+shellQuote(strings.ReplaceAll(text, " ", "%s")))
		} else {
			via = "ADBKeyBoard"
			err = a.typeUnicode(ctx, t, text)
		}
		if err != nil {
			return nil, err
		}
	}
	if *enter {
		if err := a.input(ctx, t, "keyevent 66"); err != nil {
			return nil, err
		}
	}
	msg := fmt.Sprintf("typed %q", text)
	if via != "input" {
		msg += " via " + via
	}
	if *enter {
		msg += " and pressed Enter"
	}
	return messageResult{Message: msg}, nil
}

func isPlainASCII(s string) bool {
	for _, r := range s {
		if r < 0x20 || r > 0x7e {
			return false
		}
	}
	return true
}

var keyCodeName = regexp.MustCompile(`^KEYCODE_[A-Z0-9_]+$`)

var keyCodes = map[string]int{
	"home": 3, "back": 4, "call": 5, "up": 19, "down": 20, "left": 21, "right": 22,
	"volume_up": 24, "volume_down": 25, "power": 26, "camera": 27, "tab": 61, "space": 62,
	"enter": 66, "delete": 67, "backspace": 67, "menu": 82, "search": 84, "play_pause": 85,
	"page_up": 92, "page_down": 93, "escape": 111, "forward_delete": 112, "mute": 164,
	"recent": 187, "app_switch": 187, "sleep": 223, "wakeup": 224, "wake": 224,
}

func cmdKey(ctx context.Context, a *App, args []string) (any, error) {
	usage := "pocketwire key <home|back|enter|delete|recent|power|wakeup|volume_up|…|KEYCODE_X|number>"
	pos, err := a.parse(newFlags("key"), usage, args)
	if err != nil {
		return nil, err
	}
	if len(pos) == 0 {
		return nil, errorf(exitUsage, "usage: "+usage, "name a key")
	}
	var codes []string
	for _, p := range pos {
		name := strings.ToLower(strings.TrimPrefix(strings.ToUpper(p), "KEYCODE_"))
		switch code, ok := keyCodes[name]; {
		case ok:
			codes = append(codes, strconv.Itoa(code))
		case keyCodeName.MatchString(strings.ToUpper(p)):
			codes = append(codes, strings.ToUpper(p))
		default:
			if _, err := strconv.Atoi(p); err != nil {
				return nil, errorf(exitUsage, "usage: "+usage, "unknown key %q", p)
			}
			codes = append(codes, p)
		}
	}
	t, err := a.device(ctx)
	if err != nil {
		return nil, err
	}
	if err := a.input(ctx, t, "keyevent "+strings.Join(codes, " ")); err != nil {
		return nil, err
	}
	return messageResult{Message: "pressed " + strings.Join(pos, " ")}, nil
}

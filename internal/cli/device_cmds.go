package cli

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Airsaid/PocketWire/internal/adb"
	"github.com/Airsaid/PocketWire/internal/config"
)

var getenv = os.Getenv

type setupResult struct {
	Device    string           `json:"device"`
	Serial    string           `json:"serial"`
	Product   string           `json:"product"`
	Android   string           `json:"android"`
	Port      int              `json:"port"`
	Addresses []config.Address `json:"addresses"`
	Connected *target          `json:"connected,omitempty"`
	Warnings  []string         `json:"warnings,omitempty"`
	Config    string           `json:"config"`
}

func (r setupResult) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Set up %s (%s, Android %s, serial %s)\n", r.Device, r.Product, r.Android, r.Serial)
	fmt.Fprintf(&b, "Network debugging: on, port %d\n", r.Port)
	fmt.Fprintf(&b, "Addresses: %s\n", formatAddresses(r.Addresses))
	if r.Connected != nil {
		fmt.Fprintf(&b, "Connected: %s\n", r.Connected.describe())
	}
	for _, w := range r.Warnings {
		fmt.Fprintf(&b, "warning: %s\n", w)
	}
	b.WriteString("\nFrom now on: `pocketwire up` connects it for Android Studio, and every other command connects by itself.\n")
	b.WriteString("For AI agents: `pocketwire init` installs the pocketwire skill.")
	return b.String()
}

func formatAddresses(addrs []config.Address) string {
	if len(addrs) == 0 {
		return "none yet"
	}
	var parts []string
	for _, a := range addrs {
		host := a.Host
		if a.Port != 0 {
			host = net.JoinHostPort(a.Host, strconv.Itoa(a.Port))
		}
		parts = append(parts, fmt.Sprintf("%s (%s)", host, a.Kind))
	}
	return strings.Join(parts, ", ")
}

func cmdSetup(ctx context.Context, a *App, args []string) (any, error) {
	fs := newFlags("setup")
	name := fs.String("name", "", "name for this phone (default: from its model)")
	serial := fs.String("serial", "", "adb serial of the phone, when several are connected")
	port := fs.Int("port", 5555, "TCP port for network debugging")
	makeDefault := fs.Bool("default", false, "make it the default phone")
	var manual stringList
	fs.Var(&manual, "address", "extra `host[:port]` that reaches the phone, such as another VPN (repeatable)")
	if _, err := a.parse(fs, "pocketwire setup [--name N] [--serial S] [--port 5555] [--address host[:port]] [--default]", args); err != nil {
		return nil, err
	}
	if err := a.needADB(); err != nil {
		return nil, err
	}
	cfg, err := a.config()
	if err != nil {
		return nil, err
	}
	entries, err := a.adb.Devices(ctx)
	if err != nil {
		return nil, err
	}
	if *serial == "" {
		if *serial = a.explicitDevice(); cfg.Devices[*serial] != nil {
			*serial = cfg.Devices[*serial].Serial
		}
	}
	src, err := setupSource(entries, *serial)
	if err != nil {
		return nil, err
	}
	if adb.IsEmulator(src) {
		return nil, errorf(exitUsage, "use it directly with `pocketwire -d "+src+" <command>`", "%s is an emulator; only phones need setup", src)
	}
	props, err := a.adb.Shell(ctx, src, "getprop ro.serialno; getprop ro.product.model; getprop ro.product.marketname; getprop ro.build.version.release")
	if err != nil {
		return nil, fmt.Errorf("read the phone's properties: %w", err)
	}
	lines := strings.Split(strings.ReplaceAll(props, "\r", ""), "\n")
	for len(lines) < 4 {
		lines = append(lines, "")
	}
	sn, model, product, android := strings.TrimSpace(lines[0]), strings.TrimSpace(lines[1]), strings.TrimSpace(lines[2]), strings.TrimSpace(lines[3])
	if sn == "" {
		return nil, errorf(exitError, "PocketWire recognises a phone by ro.serialno; use this phone with `pocketwire -d "+src+" <command>` instead",
			"%s does not report a serial number (ro.serialno)", src)
	}
	if product == "" {
		product = model
	}

	devName := cfg.NameForSerial(sn)
	if *name != "" {
		if other := cfg.Devices[*name]; other != nil && other.Serial != sn {
			return nil, errorf(exitUsage, "choose another --name, or `pocketwire remove "+*name+"` first", "%q is already another phone", *name)
		}
		if devName != "" && devName != *name {
			delete(cfg.Devices, devName)
			if cfg.Default == devName {
				cfg.Default = *name
			}
		}
		devName = *name
	}
	if devName == "" {
		devName = uniqueName(cfg, slug(product))
	}
	dev := cfg.Devices[devName]
	if dev == nil {
		dev = &config.Device{}
	}
	dev.Serial, dev.Model, dev.Product, dev.Android, dev.Port = sn, model, product, android, *port
	if len(manual) > 0 {
		var kept []config.Address
		for _, ad := range dev.Addresses {
			if ad.Kind != config.KindManual {
				kept = append(kept, ad)
			}
		}
		var added []config.Address
		for _, m := range manual {
			ad, err := parseManual(m)
			if err != nil {
				return nil, err
			}
			added = append(added, ad)
		}
		dev.Addresses = append(added, kept...)
	}
	cfg.Devices[devName] = dev
	if *makeDefault || cfg.Devices[cfg.Default] == nil {
		cfg.Default = devName
	}

	res := setupResult{Device: devName, Serial: sn, Product: product, Android: android, Port: *port, Config: cfg.Path()}
	otherVPN, err := a.refresh(ctx, dev, src)
	if err != nil {
		return nil, err
	}
	if err := a.enableTCP(ctx, src, *port); err != nil {
		return nil, err
	}
	if err := cfg.Save(); err != nil {
		return nil, err
	}
	res.Addresses = dev.Addresses

	t, at, err := a.dialRetry(ctx, devName, dev, a.endpoints(ctx, dev), 8*time.Second)
	if err != nil {
		res.Warnings = append(res.Warnings, asError(err).Msg+": "+asError(err).Hint)
	}
	res.Connected = t
	if !dev.HasKind(config.KindTailscale) {
		w := "no Tailscale address on the phone, so it is reachable only on the same network. Install Tailscale on the phone, sign in to the same tailnet as this computer, then run `pocketwire up` once while it is on USB or on this Wi-Fi"
		if otherVPN {
			w += ". Another VPN app is on now; Android runs one VPN at a time, so Tailscale has to be the active one"
		}
		res.Warnings = append(res.Warnings, w)
	}
	if t == nil && err == nil {
		w := "the phone does not answer over the network yet"
		if len(at.tried) > 0 {
			w += " (" + strings.Join(at.tried, "; ") + ")"
		}
		res.Warnings = append(res.Warnings, w+"; it still works over USB")
	}
	if a.tailscale(ctx) == nil {
		res.Warnings = append(res.Warnings, "Tailscale is not installed on this computer: `brew install --cask tailscale`, then sign in")
	}
	return res, nil
}

func setupSource(entries []adb.Entry, serial string) (string, error) {
	if serial != "" {
		e := adb.Find(entries, serial)
		if e == nil {
			return "", errorf(exitDevice, "run `adb devices` to see connected serials", "no device %q is connected", serial)
		}
		if e.State != "device" {
			return "", stateError(serial, e.State)
		}
		return serial, nil
	}
	var usb, network, waiting []adb.Entry
	for _, e := range entries {
		switch {
		case e.State != "device":
			waiting = append(waiting, e)
		case adb.IsNetwork(e.Serial):
			network = append(network, e)
		case !strings.HasPrefix(e.Serial, "emulator-"):
			usb = append(usb, e)
		}
	}
	pool := usb
	if len(pool) == 0 {
		pool = network
	}
	switch len(pool) {
	case 1:
		return pool[0].Serial, nil
	case 0:
		if len(waiting) > 0 {
			return "", stateError(waiting[0].Serial, waiting[0].State)
		}
		return "", errorf(exitDevice, "turn on Developer options › USB debugging, plug the phone in, allow this computer on the phone, then run setup again", "no phone is connected")
	}
	var serials []string
	for _, e := range pool {
		serials = append(serials, e.Serial)
	}
	return "", errorf(exitUsage, "pass --serial <serial>", "several phones are connected: %s", strings.Join(serials, ", "))
}

func parseManual(s string) (config.Address, error) {
	host, portText, err := net.SplitHostPort(s)
	if err != nil {
		return config.Address{Host: strings.Trim(s, "[]"), Kind: config.KindManual}, nil
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port <= 0 || port > 65535 {
		return config.Address{}, errorf(exitUsage, "use host or host:port", "bad address %q", s)
	}
	return config.Address{Host: host, Port: port, Kind: config.KindManual}, nil
}

var nonName = regexp.MustCompile(`[^a-z0-9]+`)

func slug(s string) string {
	s = strings.Trim(nonName.ReplaceAllString(strings.ToLower(s), "-"), "-")
	if s == "" {
		return "phone"
	}
	return s
}

func uniqueName(cfg *config.Config, base string) string {
	name := base
	for i := 2; cfg.Devices[name] != nil; i++ {
		name = fmt.Sprintf("%s-%d", base, i)
	}
	return name
}

func (a *App) configured() (string, *config.Device, error) {
	if err := a.needADB(); err != nil {
		return "", nil, err
	}
	name, dev, err := a.pick()
	if err != nil {
		return "", nil, err
	}
	if dev == nil {
		if name != "" {
			return "", nil, errorf(exitUsage, "run `pocketwire devices` to list them", "no phone named %q is set up", name)
		}
		return "", nil, errorf(exitDevice, "plug the phone in by USB and run `pocketwire setup`", "no phone is set up yet")
	}
	return name, dev, nil
}

type upResult struct {
	target
}

func (r upResult) Text() string {
	return fmt.Sprintf("%s is ready: %s\nAndroid Studio lists it as %s; pocketwire commands use it by themselves.",
		r.Device, r.describe(), r.Serial)
}

func cmdUp(ctx context.Context, a *App, args []string) (any, error) {
	fs := newFlags("up")
	watch := fs.Bool("watch", false, "stay running and reconnect whenever the connection drops")
	interval := fs.Duration("interval", 5*time.Second, "how often --watch checks")
	if _, err := a.parse(fs, "pocketwire up [--watch] [--interval 5s]", args); err != nil {
		return nil, err
	}
	if *interval <= 0 {
		return nil, errorf(exitUsage, "pass a positive duration such as --interval 5s", "--interval must be greater than zero")
	}
	name, dev, err := a.configured()
	if err != nil {
		return nil, err
	}
	t, err := a.up(ctx, name, dev)
	if !*watch {
		if err != nil {
			return nil, err
		}
		return upResult{*t}, nil
	}

	last := ""
	report := func(t *target, err error) {
		line := ""
		if err != nil {
			line = "waiting: " + asError(err).Msg
		} else {
			line = "ready: " + t.describe()
		}
		if line != last {
			last = line
			fmt.Fprintf(a.stdout, "%s %s\n", time.Now().Format("15:04:05"), line)
		}
	}
	report(t, err)
	for {
		if sleep(ctx, *interval) != nil {
			return nil, nil
		}
		if t != nil && a.alive(ctx, t.Serial) {
			continue
		}
		if t != nil {
			report(nil, errorf(exitDevice, "", "connection lost; reconnecting"))
		}
		if dev, err = a.reload(name); err != nil {
			return nil, err
		}
		a.tsLoaded = false
		t, err = a.up(ctx, name, dev)
		report(t, err)
	}
}

// reload reads the config again, so a long-running watch does not save over
// changes other commands made meanwhile.
func (a *App) reload(name string) (*config.Device, error) {
	a.cfg = nil
	cfg, err := a.config()
	if err != nil {
		return nil, err
	}
	dev := cfg.Devices[name]
	if dev == nil {
		return nil, errorf(exitDevice, "run `pocketwire setup` to set it up again", "%s is no longer set up", name)
	}
	return dev, nil
}

// alive checks that adb still reaches the phone, not just that adb lists it: a
// network connection can stay listed for a long time after the network changed.
func (a *App) alive(ctx context.Context, serial string) bool {
	sctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	_, err := a.adb.Shell(sctx, serial, "true")
	return err == nil
}

// up makes sure the phone has a network connection, refreshing its addresses
// through any working connection first.
func (a *App) up(ctx context.Context, name string, dev *config.Device) (*target, error) {
	entries, err := a.adb.Devices(ctx)
	if err != nil {
		return nil, err
	}
	refreshed := false
	usb := usbEntry(entries, dev.Serial)
	if usb != nil && usb.State == "device" {
		if _, err := a.refresh(ctx, dev, usb.Serial); err == nil {
			refreshed = true
		}
	}
	t, err := a.connectTCP(ctx, name, dev, entries, true)
	if err != nil {
		if usb != nil && usb.State == "device" {
			if pkg := a.otherVPNApp(ctx, usb.Serial); pkg != "" {
				ce := asError(err)
				ce.Hint = otherVPNHint(pkg)
				return nil, ce
			}
		}
		return nil, err
	}
	if !refreshed {
		_, _ = a.refresh(ctx, dev, t.Serial)
	}
	return t, nil
}

type downResult struct {
	Device       string   `json:"device"`
	Disconnected []string `json:"disconnected"`
	Closed       bool     `json:"closed"`
}

func (r downResult) Text() string {
	s := fmt.Sprintf("%s: disconnected %d network connection(s)", r.Device, len(r.Disconnected))
	if r.Closed {
		s += "; network debugging is off until `pocketwire up` with the phone on USB"
	}
	return s
}

func cmdDown(ctx context.Context, a *App, args []string) (any, error) {
	fs := newFlags("down")
	closeTCP := fs.Bool("close", false, "also turn network debugging off on the phone")
	if _, err := a.parse(fs, "pocketwire down [--close]", args); err != nil {
		return nil, err
	}
	name, dev, err := a.configured()
	if err != nil {
		return nil, err
	}
	res := downResult{Device: name, Disconnected: []string{}}
	entries, err := a.adb.Devices(ctx)
	if err != nil {
		return nil, err
	}
	res.Disconnected = append(res.Disconnected, a.ownConnections(ctx, dev, entries)...)
	if *closeTCP {
		t, err := a.device(ctx)
		if err != nil {
			return nil, err
		}
		if _, err := a.adb.Run(ctx, "-s", t.Serial, "usb"); err != nil {
			return nil, fmt.Errorf("turn off network debugging: %w", err)
		}
		res.Closed = true
		if t.Transport == "tcp" && !slices.Contains(res.Disconnected, t.Serial) {
			res.Disconnected = append(res.Disconnected, t.Serial)
		}
	}
	for _, addr := range res.Disconnected {
		a.adb.Disconnect(ctx, addr)
	}
	return res, nil
}

type addrStatus struct {
	Endpoint  string `json:"endpoint"`
	Kind      string `json:"kind"`
	Reachable bool   `json:"reachable"`
	ADB       string `json:"adb,omitempty"`
}

type statusResult struct {
	Device    string       `json:"device"`
	Serial    string       `json:"serial"`
	Product   string       `json:"product,omitempty"`
	Android   string       `json:"android,omitempty"`
	SetUp     bool         `json:"setUp"`
	USB       string       `json:"usb,omitempty"`
	Addresses []addrStatus `json:"addresses"`
	Tailscale string       `json:"tailscale"`
	Usable    bool         `json:"usable"`
	Via       string       `json:"via,omitempty"`
	Hint      string       `json:"hint,omitempty"`
}

func (r statusResult) ExitCode() int {
	if r.Usable {
		return 0
	}
	return exitDevice
}

func (r statusResult) Text() string {
	var b strings.Builder
	var head []string
	if r.Product != "" {
		head = append(head, r.Product)
	}
	if r.Android != "" {
		head = append(head, "Android "+r.Android)
	}
	head = append(head, "serial "+r.Serial)
	if !r.SetUp {
		head = append(head, "not set up")
	}
	fmt.Fprintf(&b, "%s  %s\n", r.Device, strings.Join(head, " · "))
	if r.USB != "" {
		label := "usb"
		if adb.IsEmulator(r.Serial) {
			label = "emulator"
		}
		fmt.Fprintf(&b, "  %-10s %s\n", label, r.USB)
	}
	for _, s := range r.Addresses {
		state := "unreachable"
		if s.Reachable {
			state = "reachable"
		}
		if s.ADB != "" {
			state += ", adb " + s.ADB
		}
		fmt.Fprintf(&b, "  %-10s %-28s %s\n", s.Kind, s.Endpoint, state)
	}
	fmt.Fprintf(&b, "  Tailscale here: %s\n", r.Tailscale)
	if r.Usable {
		fmt.Fprintf(&b, "Ready via %s.", r.Via)
	} else {
		fmt.Fprintf(&b, "Not connected. %s", r.Hint)
	}
	return b.String()
}

func cmdStatus(ctx context.Context, a *App, args []string) (any, error) {
	if _, err := a.parse(newFlags("status"), "pocketwire status", args); err != nil {
		return nil, err
	}
	if err := a.needADB(); err != nil {
		return nil, err
	}
	name, dev, err := a.pick()
	if err != nil {
		return nil, err
	}
	entries, err := a.adb.Devices(ctx)
	if err != nil {
		return nil, err
	}
	if dev == nil {
		if name == "" {
			t, err := unconfigured("", entries)
			if err != nil {
				return nil, err
			}
			name = t.Serial
		}
		return a.unconfiguredStatus(ctx, name, entries)
	}
	res := statusResult{Device: name, Serial: dev.Serial, Product: dev.Product, Android: dev.Android, SetUp: true, Addresses: []addrStatus{}}
	if e := usbEntry(entries, dev.Serial); e != nil {
		res.USB = e.State
		if e.State == "device" {
			res.Usable, res.Via = true, transportOf(e.Serial)
		}
	}
	eps := a.endpoints(ctx, dev)
	reach := probe(ctx, eps, probeTimeout)
	var answering, others []string
	for i, ep := range eps {
		s := addrStatus{Endpoint: ep.addr, Kind: ep.kind, Reachable: reach[i]}
		if e := adb.Find(entries, ep.addr); e != nil {
			s.ADB = e.State
		}
		if s.ADB == "device" {
			if sn, err := a.identify(ctx, ep.addr); err == nil && sn == dev.Serial {
				if !res.Usable {
					res.Usable, res.Via = true, ep.kind
				}
			} else if err == nil {
				s.ADB = "another device"
				others = append(others, ep.addr)
				res.Addresses = append(res.Addresses, s)
				continue
			}
		}
		if s.Reachable {
			answering = append(answering, ep.addr)
		}
		res.Addresses = append(res.Addresses, s)
	}
	a.tsLoaded = false
	res.Tailscale = a.tailscaleSummary(ctx, dev.TailscaleName)
	switch {
	case res.Usable:
	case len(others) > 0 && len(answering) == 0:
		res.Hint = fmt.Sprintf("another device answers at %s, so the saved address is stale; connect the phone by USB or to this network and run `pocketwire up` to refresh it", strings.Join(others, ", "))
	case len(answering) > 0:
		res.Hint = fmt.Sprintf("something answers at %s; run `pocketwire up` to connect (other commands connect by themselves)", strings.Join(answering, ", "))
	default:
		res.Hint = asError(a.unreachable(ctx, name, dev, eps, attempts{})).Hint
	}
	return res, nil
}

// unconfiguredStatus reports a device adb knows that is not set up, such as an
// emulator or a serial passed in ANDROID_SERIAL.
func (a *App) unconfiguredStatus(ctx context.Context, name string, entries []adb.Entry) (statusResult, error) {
	e := adb.Find(entries, name)
	if e == nil {
		return statusResult{}, errorf(exitDevice, "run `pocketwire devices` to see the phones that are set up or connected", "no phone named %q", name)
	}
	res := statusResult{Device: name, Serial: e.Serial, Product: e.Attrs["model"], Addresses: []addrStatus{}, Tailscale: a.tailscaleSummary(ctx, "")}
	if adb.IsNetwork(e.Serial) {
		res.Addresses = append(res.Addresses, addrStatus{Endpoint: e.Serial, Kind: "adb", Reachable: e.State == "device", ADB: e.State})
	} else {
		res.USB = e.State
	}
	if e.State == "device" {
		res.Usable, res.Via = true, transportOf(e.Serial)
	} else {
		res.Hint = asError(stateError(name, e.State)).Hint
	}
	return res, nil
}

func (a *App) tailscaleSummary(ctx context.Context, phone string) string {
	st := a.tailscale(ctx)
	if st == nil {
		return "not installed"
	}
	s := st.BackendState
	if phone != "" && st.Running() {
		if n := st.PeerByName(phone); n != nil {
			online := "offline"
			if n.Online {
				online = "online"
			}
			if n.Relayed() {
				online += "; " + relayNote(n.Relay)
			}
			s += fmt.Sprintf("; phone %s %s", n.Name(), online)
		}
	}
	return s
}

func relayNote(relay string) string {
	return fmt.Sprintf("no direct connection, traffic goes through Tailscale relay %q: commands work but are slower, and installs or screenshots may drop", relay)
}

const relayFix = "a direct connection needs IPv6 on both networks or a less strict NAT; where relays are blocked or slow (such as mainland China), run your own DERP relay"

type deviceRow struct {
	Name    string `json:"name,omitempty"`
	Serial  string `json:"serial"`
	Product string `json:"product,omitempty"`
	State   string `json:"state"`
	Default bool   `json:"default,omitempty"`
}

type devicesResult struct {
	Devices []deviceRow `json:"devices"`
}

func (r devicesResult) Text() string {
	if len(r.Devices) == 0 {
		return "No phones. Plug one in by USB and run `pocketwire setup`."
	}
	var b strings.Builder
	for _, d := range r.Devices {
		name := d.Name
		if name == "" {
			name = "(not set up)"
		}
		mark := " "
		if d.Default {
			mark = "*"
		}
		fmt.Fprintf(&b, "%s %-18s %-22s %-28s %s\n", mark, name, d.Serial, d.State, d.Product)
	}
	return b.String()
}

func cmdDevices(ctx context.Context, a *App, args []string) (any, error) {
	if _, err := a.parse(newFlags("devices"), "pocketwire devices", args); err != nil {
		return nil, err
	}
	if err := a.needADB(); err != nil {
		return nil, err
	}
	cfg, err := a.config()
	if err != nil {
		return nil, err
	}
	entries, err := a.adb.Devices(ctx)
	if err != nil {
		return nil, err
	}
	res := devicesResult{Devices: []deviceRow{}}
	claimed := map[string]bool{}
	for _, name := range cfg.Names() {
		dev := cfg.Devices[name]
		row := deviceRow{Name: name, Serial: dev.Serial, Product: dev.Product, State: "not connected", Default: name == cfg.Default}
		var states []string
		if e := usbEntry(entries, dev.Serial); e != nil {
			claimed[e.Serial] = true
			states = append(states, "usb "+e.State)
		}
		for _, ep := range a.endpoints(ctx, dev) {
			if e := adb.Find(entries, ep.addr); e != nil {
				claimed[e.Serial] = true
				states = append(states, ep.kind+" "+e.State)
			}
		}
		if len(states) > 0 {
			row.State = strings.Join(states, ", ")
		}
		res.Devices = append(res.Devices, row)
	}
	for _, e := range entries {
		if !claimed[e.Serial] {
			res.Devices = append(res.Devices, deviceRow{Serial: e.Serial, Product: e.Attrs["model"], State: e.State})
		}
	}
	return res, nil
}

type messageResult struct {
	Message string `json:"message"`
}

func (r messageResult) Text() string { return r.Message }

func cmdDefault(_ context.Context, a *App, args []string) (any, error) {
	pos, err := a.parse(newFlags("default"), "pocketwire default <name>", args)
	if err != nil {
		return nil, err
	}
	cfg, err := a.config()
	if err != nil {
		return nil, err
	}
	if len(pos) != 1 {
		return messageResult{Message: "default: " + cfg.Default}, nil
	}
	if cfg.Devices[pos[0]] == nil {
		return nil, errorf(exitUsage, "run `pocketwire devices` to list them", "no phone named %q is set up", pos[0])
	}
	cfg.Default = pos[0]
	if err := cfg.Save(); err != nil {
		return nil, err
	}
	return messageResult{Message: "default: " + pos[0]}, nil
}

func cmdRemove(ctx context.Context, a *App, args []string) (any, error) {
	pos, err := a.parse(newFlags("remove"), "pocketwire remove <name>", args)
	if err != nil {
		return nil, err
	}
	if len(pos) != 1 {
		return nil, errorf(exitUsage, "usage: pocketwire remove <name>", "name the phone to remove")
	}
	cfg, err := a.config()
	if err != nil {
		return nil, err
	}
	dev := cfg.Devices[pos[0]]
	if dev == nil {
		return nil, errorf(exitUsage, "run `pocketwire devices` to list them", "no phone named %q is set up", pos[0])
	}
	if a.needADB() == nil {
		if entries, err := a.adb.Devices(ctx); err == nil {
			for _, addr := range a.ownConnections(ctx, dev, entries) {
				a.adb.Disconnect(ctx, addr)
			}
		}
	}
	delete(cfg.Devices, pos[0])
	if cfg.Default == pos[0] {
		cfg.Default = ""
	}
	if err := cfg.Save(); err != nil {
		return nil, err
	}
	return messageResult{Message: "removed " + pos[0]}, nil
}

type check struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail"`
	Fix    string `json:"fix,omitempty"`
}

type doctorResult struct {
	Checks []check `json:"checks"`
}

func (r doctorResult) ExitCode() int {
	for _, c := range r.Checks {
		if c.Status == "fail" {
			return exitError
		}
	}
	return 0
}

func (r doctorResult) Text() string {
	var b strings.Builder
	for _, c := range r.Checks {
		fmt.Fprintf(&b, "[%s] %s: %s\n", c.Status, c.Name, c.Detail)
		if c.Fix != "" {
			fmt.Fprintf(&b, "       fix: %s\n", c.Fix)
		}
	}
	return b.String()
}

func cmdDoctor(ctx context.Context, a *App, args []string) (any, error) {
	if _, err := a.parse(newFlags("doctor"), "pocketwire doctor", args); err != nil {
		return nil, err
	}
	var res doctorResult
	add := func(name, status, detail, fix string) {
		res.Checks = append(res.Checks, check{Name: name, Status: status, Detail: detail, Fix: fix})
	}
	if err := a.needADB(); err != nil {
		add("adb", "fail", "not found", asError(err).Hint)
		return res, nil
	}
	ver, _ := a.adb.Run(ctx, "version")
	add("adb", "ok", a.adb.Path+" "+firstLine(ver), "")

	st := a.tailscale(ctx)
	switch {
	case st == nil:
		add("tailscale", "warn", "not installed on this computer; the phone is reachable only on the same network", "`brew install --cask tailscale`, open it and sign in")
	case !st.Running():
		add("tailscale", "warn", "installed but "+st.BackendState, "open Tailscale and connect")
	default:
		detail := "running"
		if st.Self != nil {
			detail += " as " + st.Self.Name()
		}
		add("tailscale", "ok", detail, "")
	}

	name, dev, err := a.pick()
	if err != nil {
		add("phone", "fail", asError(err).Msg, asError(err).Hint)
		return res, nil
	}
	if dev == nil {
		add("phone", "fail", "no phone is set up", "plug the phone in by USB and run `pocketwire setup`")
	} else {
		add("phone", "ok", fmt.Sprintf("%s (%s, Android %s)", name, dev.Product, dev.Android), "")
		if dev.HasKind(config.KindTailscale) {
			detail := "the phone has a Tailscale address"
			if st != nil && st.Running() && dev.TailscaleName != "" {
				if n := st.PeerByName(dev.TailscaleName); n != nil && !n.Online {
					fix := "open Tailscale on the phone and connect; keep it as the active VPN"
					if entries, err := a.adb.Devices(ctx); err == nil {
						if usb := usbEntry(entries, dev.Serial); usb != nil && usb.State == "device" {
							if pkg := a.otherVPNApp(ctx, usb.Serial); pkg != "" {
								fix = otherVPNHint(pkg)
							}
						}
					}
					add("phone tailscale", "warn", n.Name()+" is offline in Tailscale", fix)
				} else {
					add("phone tailscale", "ok", detail, "")
				}
			} else {
				add("phone tailscale", "ok", detail, "")
			}
		} else {
			add("phone tailscale", "warn", "no Tailscale address saved; away from this network the phone cannot be reached",
				"install Tailscale on the phone, sign in to the same tailnet, make it the active VPN, then run `pocketwire up` with the phone on USB")
		}
		if t, err := a.device(ctx); err != nil {
			add("connection", "fail", asError(err).Msg, asError(err).Hint)
		} else {
			add("connection", "ok", t.describe(), "")
			if t.Network == config.KindTailscale && dev.TailscaleName != "" {
				a.tsLoaded = false
				if st := a.tailscale(ctx); st != nil {
					if n := st.PeerByName(dev.TailscaleName); n != nil && n.Relayed() {
						add("phone path", "warn", relayNote(n.Relay), relayFix)
					}
				}
			}
		}
	}
	if p, err := exec.LookPath("scrcpy"); err == nil {
		add("scrcpy", "ok", p, "")
	} else {
		add("scrcpy", "warn", "not installed; only `pocketwire mirror` needs it", "`brew install scrcpy`")
	}
	if dirs := installedSkills(); len(dirs) > 0 {
		add("agent skill", "ok", strings.Join(dirs, ", "), "")
	} else {
		add("agent skill", "warn", "not installed for any AI agent", "`pocketwire init`")
	}
	return res, nil
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return line
}

func installedSkills() []string {
	var found []string
	for _, dir := range skillDirs() {
		if _, err := os.Stat(filepath.Join(dir, "pocketwire", "SKILL.md")); err == nil {
			found = append(found, dir)
		}
	}
	return found
}

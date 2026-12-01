package cli

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Airsaid/PocketWire/internal/adb"
	"github.com/Airsaid/PocketWire/internal/config"
)

type target struct {
	Device    string `json:"device,omitempty"`
	Serial    string `json:"serial"`
	Transport string `json:"transport"`
	Network   string `json:"network,omitempty"`
}

func (t *target) describe() string {
	name := t.Device
	if name == "" {
		name = t.Serial
	}
	switch t.Transport {
	case "usb":
		return name + " over USB"
	case "emulator":
		return name + " (emulator)"
	}
	return fmt.Sprintf("%s over %s at %s", name, t.Network, t.Serial)
}

type endpoint struct {
	addr string
	kind string
}

// pick returns the phone the command is for: -d, POCKETWIRE_DEVICE, ANDROID_SERIAL,
// then the default. Each may be a name or the serial of a phone that is set up; a
// value that is neither is returned with a nil device and is treated as an adb serial.
func (a *App) pick() (string, *config.Device, error) {
	cfg, err := a.config()
	if err != nil {
		return "", nil, err
	}
	if name := a.explicitDevice(); name != "" {
		if d := cfg.Devices[name]; d != nil {
			return name, d, nil
		}
		if n := cfg.NameForSerial(name); n != "" {
			return n, cfg.Devices[n], nil
		}
		return name, nil, nil
	}
	if d := cfg.Devices[cfg.Default]; d != nil {
		return cfg.Default, d, nil
	}
	names := cfg.Names()
	switch len(names) {
	case 0:
		return "", nil, nil
	case 1:
		return names[0], cfg.Devices[names[0]], nil
	}
	return "", nil, errorf(exitUsage, "pass -d <name>, or choose one with `pocketwire default <name>`",
		"several phones are set up: %s", strings.Join(names, ", "))
}

// explicitDevice is the phone named by -d, POCKETWIRE_DEVICE or ANDROID_SERIAL.
func (a *App) explicitDevice() string {
	if a.deviceArg != "" {
		return a.deviceArg
	}
	for _, env := range []string{"POCKETWIRE_DEVICE", "ANDROID_SERIAL"} {
		if name := strings.TrimSpace(getenv(env)); name != "" {
			return name
		}
	}
	return ""
}

// device connects to the chosen phone by whatever works, USB first.
func (a *App) device(ctx context.Context) (*target, error) {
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
		if adb.IsNetwork(name) {
			if e := adb.Find(entries, name); e == nil || e.State != "device" {
				t, err := a.reconnect(ctx, &target{Serial: name, Transport: "tcp", Network: "adb"})
				if err != nil {
					return nil, errorf(exitDevice, "check that the phone is reachable at "+name+" and has network debugging on", "cannot connect to %s: %v", name, err)
				}
				return t, nil
			}
		}
		return unconfigured(name, entries)
	}
	if e := usbEntry(entries, dev.Serial); e != nil && e.State == "device" {
		return &target{Device: name, Serial: e.Serial, Transport: transportOf(e.Serial)}, nil
	}
	return a.connectTCP(ctx, name, dev, entries, false)
}

func unconfigured(name string, entries []adb.Entry) (*target, error) {
	if name != "" {
		e := adb.Find(entries, name)
		if e == nil {
			return nil, errorf(exitDevice, "run `pocketwire devices` to see the phones that are set up or connected", "no phone named %q", name)
		}
		if e.State != "device" {
			return nil, stateError(name, e.State)
		}
		return &target{Serial: e.Serial, Transport: transportOf(e.Serial), Network: "adb"}, nil
	}
	var online []adb.Entry
	for _, e := range entries {
		if e.State == "device" {
			online = append(online, e)
		}
	}
	switch len(online) {
	case 0:
		return nil, errorf(exitDevice, "connect the phone by USB, enable USB debugging and allow this computer on the phone", "no phone is set up or connected")
	case 1:
		return &target{Serial: online[0].Serial, Transport: transportOf(online[0].Serial), Network: "adb"}, nil
	}
	var serials []string
	for _, e := range online {
		serials = append(serials, e.Serial)
	}
	return nil, errorf(exitUsage, "pass -d <serial>, or run `pocketwire setup` for the phone you use",
		"several devices are connected: %s", strings.Join(serials, ", "))
}

func stateError(name, state string) error {
	switch state {
	case "unauthorized":
		return errorf(exitDevice, "unlock the phone and allow USB debugging for this computer (tick Always allow)", "%s is not authorized yet", name)
	case "offline":
		return errorf(exitDevice, "run `pocketwire up` again; if it stays offline, replug USB or toggle USB debugging", "%s is offline", name)
	}
	return errorf(exitDevice, "run `pocketwire doctor`", "%s is %s", name, state)
}

func transportOf(serial string) string {
	switch {
	case adb.IsNetwork(serial):
		return "tcp"
	case adb.IsEmulator(serial):
		return "emulator"
	}
	return "usb"
}

// usbEntry finds the directly attached phone (USB or emulator) with this serial.
func usbEntry(entries []adb.Entry, serial string) *adb.Entry {
	if e := adb.Find(entries, serial); e != nil && !adb.IsNetwork(e.Serial) {
		return e
	}
	return nil
}

// endpoints lists where the phone may answer, in the order to try: addresses
// added by hand, Tailscale (also looked up by name), then the local network.
func (a *App) endpoints(ctx context.Context, dev *config.Device) []endpoint {
	var eps []endpoint
	seen := map[string]bool{}
	add := func(addr, kind string) {
		if !seen[addr] {
			seen[addr] = true
			eps = append(eps, endpoint{addr: addr, kind: kind})
		}
	}
	for _, ad := range dev.Addresses {
		if ad.Kind == config.KindManual {
			add(dev.Endpoint(ad), ad.Kind)
		}
	}
	if dev.TailscaleName != "" {
		if st := a.tailscale(ctx); st != nil {
			if n := st.PeerByName(dev.TailscaleName); n != nil {
				for _, ip := range n.TailscaleIPs {
					add(dev.Endpoint(config.Address{Host: ip}), config.KindTailscale)
				}
			}
		}
	}
	for _, ad := range dev.Addresses {
		if ad.Kind != config.KindManual {
			add(dev.Endpoint(ad), ad.Kind)
		}
	}
	return eps
}

// attempts records why endpoints did not give a connection to the phone.
type attempts struct {
	tried        []string
	unauthorized bool
}

func (at *attempts) add(addr, why string) {
	at.tried = append(at.tried, addr+": "+why)
	if why == "unauthorized" {
		at.unauthorized = true
	}
}

func (at *attempts) merge(other attempts) {
	at.tried = append(at.tried, other.tried...)
	at.unauthorized = at.unauthorized || other.unauthorized
}

// Over Tailscale the phone is often reached through a DERP relay, where a TCP
// handshake takes up to a few seconds and a shell command several more, so
// network checks get time limits that fit a relayed connection.
const (
	probeTimeout   = 5 * time.Second
	connectTimeout = 15 * time.Second
	commandTimeout = 10 * time.Second
)

// identify reads the serial number of the phone behind an adb serial. It gives up
// after commandTimeout, so a half-open network connection cannot hang it.
func (a *App) identify(ctx context.Context, serial string) (string, error) {
	sctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	out, err := a.adb.Shell(sctx, serial, "getprop ro.serialno")
	return strings.TrimSpace(out), err
}

// ownConnections lists the adb network connections to the phone's saved
// addresses that are not another phone's, so they can be dropped safely.
func (a *App) ownConnections(ctx context.Context, dev *config.Device, entries []adb.Entry) []string {
	var own []string
	for _, ep := range a.endpoints(ctx, dev) {
		e := adb.Find(entries, ep.addr)
		if e == nil {
			continue
		}
		if e.State == "device" {
			if sn, err := a.identify(ctx, ep.addr); err == nil && sn != dev.Serial {
				continue
			}
		}
		own = append(own, ep.addr)
	}
	return own
}

// connectTCP returns a network connection to the phone, reusing one adb already
// has when the phone behind it is this one. With viaUSB, a phone on USB gets
// network debugging turned on first.
func (a *App) connectTCP(ctx context.Context, name string, dev *config.Device, entries []adb.Entry, viaUSB bool) (*target, error) {
	eps := a.endpoints(ctx, dev)
	var stale attempts
	var fresh []endpoint
	for _, ep := range eps {
		e := adb.Find(entries, ep.addr)
		if e == nil {
			fresh = append(fresh, ep)
			continue
		}
		switch e.State {
		case "device":
			sn, err := a.identify(ctx, ep.addr)
			if err == nil && sn == dev.Serial {
				return &target{Device: name, Serial: ep.addr, Transport: "tcp", Network: ep.kind}, nil
			}
			if err == nil {
				stale.add(ep.addr, "another device answers there")
				continue
			}
			a.adb.Disconnect(ctx, ep.addr)
		case "unauthorized":
			stale.add(ep.addr, e.State)
			continue
		default:
			a.adb.Disconnect(ctx, ep.addr)
		}
		fresh = append(fresh, ep)
	}
	t, at := a.dialAny(ctx, name, dev, fresh)
	if t != nil {
		return t, nil
	}
	if usb := usbEntry(entries, dev.Serial); viaUSB && usb != nil && usb.State == "device" && !adb.IsEmulator(usb.Serial) {
		if err := a.enableTCP(ctx, usb.Serial, dev.Port); err != nil {
			return nil, err
		}
		var err error
		t, at, err = a.dialRetry(ctx, name, dev, fresh, 10*time.Second)
		if t != nil || err != nil {
			return t, err
		}
	}
	stale.merge(at)
	return nil, a.unreachable(ctx, name, dev, eps, stale)
}

// dialRetry keeps dialing until the phone answers or wait passes. The error is
// only set when ctx ends.
func (a *App) dialRetry(ctx context.Context, name string, dev *config.Device, eps []endpoint, wait time.Duration) (*target, attempts, error) {
	if len(eps) == 0 {
		return nil, attempts{}, nil
	}
	deadline := time.Now().Add(wait)
	for {
		t, at := a.dialAny(ctx, name, dev, eps)
		if t != nil || time.Now().After(deadline) {
			return t, at, nil
		}
		if err := sleep(ctx, 700*time.Millisecond); err != nil {
			return nil, at, err
		}
	}
}

func (a *App) dialAny(ctx context.Context, name string, dev *config.Device, eps []endpoint) (*target, attempts) {
	reach := probe(ctx, eps, probeTimeout)
	var at attempts
	for i, ep := range eps {
		if !reach[i] {
			continue
		}
		cctx, cancel := context.WithTimeout(ctx, connectTimeout)
		err := a.adb.Connect(cctx, ep.addr)
		cancel()
		if err != nil {
			a.adb.Disconnect(ctx, ep.addr)
			at.add(ep.addr, err.Error())
			continue
		}
		state := a.waitState(ctx, ep.addr, connectTimeout)
		if state != "device" {
			if state != "unauthorized" {
				a.adb.Disconnect(ctx, ep.addr)
			}
			at.add(ep.addr, state)
			continue
		}
		sn, err := a.identify(ctx, ep.addr)
		if err != nil || sn != dev.Serial {
			a.adb.Disconnect(ctx, ep.addr)
			why := "another device answers there"
			if err != nil {
				why = "no answer from adb"
			}
			at.add(ep.addr, why)
			continue
		}
		return &target{Device: name, Serial: ep.addr, Transport: "tcp", Network: ep.kind}, at
	}
	return nil, at
}

func probe(ctx context.Context, eps []endpoint, timeout time.Duration) []bool {
	res := make([]bool, len(eps))
	var wg sync.WaitGroup
	for i, ep := range eps {
		wg.Add(1)
		go func() {
			defer wg.Done()
			d := net.Dialer{Timeout: timeout}
			if c, err := d.DialContext(ctx, "tcp", ep.addr); err == nil {
				_ = c.Close()
				res[i] = true
			}
		}()
	}
	wg.Wait()
	return res
}

func (a *App) waitState(ctx context.Context, serial string, wait time.Duration) string {
	deadline := time.Now().Add(wait)
	state := "unreachable"
	for {
		if entries, err := a.adb.Devices(ctx); err == nil {
			if e := adb.Find(entries, serial); e != nil {
				state = e.State
			}
		}
		if state == "device" || time.Now().After(deadline) || sleep(ctx, 300*time.Millisecond) != nil {
			return state
		}
	}
}

// enableTCP turns on network debugging (`adb tcpip`). adbd restarts, so wait for
// the phone to come back on the connection used.
func (a *App) enableTCP(ctx context.Context, serial string, port int) error {
	if _, err := a.adb.Run(ctx, "-s", serial, "tcpip", strconv.Itoa(port)); err != nil {
		return fmt.Errorf("turn on network debugging: %w", err)
	}
	if err := sleep(ctx, time.Second); err != nil {
		return err
	}
	if adb.IsNetwork(serial) {
		return nil
	}
	wctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	_, _ = a.adb.Run(wctx, "-s", serial, "wait-for-device")
	return nil
}

func (a *App) unreachable(ctx context.Context, name string, dev *config.Device, eps []endpoint, at attempts) error {
	if len(eps) == 0 {
		return errorf(exitDevice, "install Tailscale on the phone and sign in to the same tailnet as this computer, then plug the phone in by USB once and run `pocketwire up`",
			"%s has no network address yet", name)
	}
	if at.unauthorized {
		return errorf(exitDevice, "unlock the phone and allow debugging from this computer (tick Always allow); if another device now has that address, ignore it",
			"%s is not authorized over the network (%s)", name, strings.Join(at.tried, "; "))
	}
	var addrs []string
	for _, ep := range eps {
		addrs = append(addrs, ep.addr)
	}
	hint := "Make sure the phone is unlocked and online, on the same network as this computer or on the same tailnet with Tailscale on. If the phone restarted, network debugging is off: plug it in by USB once and run `pocketwire up`."
	st := a.tailscale(ctx)
	switch {
	case st == nil:
		hint = "Tailscale is not installed on this computer (" + installHint(toolTailscale) + "). " + hint
	case !st.Running():
		hint = "Tailscale is not running on this computer. " + hint
	case dev.TailscaleName != "":
		if n := st.PeerByName(dev.TailscaleName); n != nil && !n.Online {
			hint = fmt.Sprintf("Tailscale reports %s offline: open Tailscale on the phone and connect. ", n.Name()) + hint
		}
	}
	msg := fmt.Sprintf("cannot reach %s at %s", name, strings.Join(addrs, ", "))
	if len(at.tried) > 0 {
		msg += " (" + strings.Join(at.tried, "; ") + ")"
	}
	return errorf(exitDevice, hint, "%s", msg)
}

// refresh reads the phone's current addresses through a working connection and
// saves them, so a Tailscale installed later is picked up by itself.
func (a *App) refresh(ctx context.Context, dev *config.Device, serial string) (otherVPN bool, err error) {
	sctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	out, err := a.adb.Shell(sctx, serial, "ip -o addr show 2>/dev/null")
	if err != nil {
		return false, err
	}
	found := adb.ParseAddresses(out)
	var addrs []config.Address
	for _, f := range found {
		addrs = append(addrs, config.Address{Host: f.IP, Kind: f.Kind})
	}
	changed := dev.MergeDetected(addrs)
	if st := a.tailscale(ctx); st != nil {
		for _, f := range found {
			if f.Kind != adb.KindTailscale {
				continue
			}
			if n := st.PeerByIP(f.IP); n != nil && n.Name() != dev.TailscaleName {
				dev.TailscaleName = n.Name()
				changed = true
			}
			break
		}
	}
	if changed {
		err = a.cfg.Save()
	}
	return adb.OtherVPN(out), err
}

// otherVPNApp names the app whose VPN is active on the phone when it is not
// Tailscale. Android runs one VPN at a time, so that app keeps Tailscale off.
func (a *App) otherVPNApp(ctx context.Context, serial string) string {
	sctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	out, err := a.adb.Shell(sctx, serial, "dumpsys connectivity | grep -oE 'VPN CONNECTED extra: VPN:[A-Za-z0-9_.]+'")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(out, "\n") {
		_, pkg, ok := strings.Cut(strings.TrimSpace(line), "VPN:")
		if ok && pkg != "" && pkg != tailscaleApp {
			return pkg
		}
	}
	return ""
}

const tailscaleApp = "com.tailscale.ipn"

func otherVPNHint(pkg string) string {
	return fmt.Sprintf("the phone's active VPN is %s, which keeps Tailscale off (Android runs one VPN at a time): open Tailscale on the phone and connect, then run `pocketwire up` again", pkg)
}

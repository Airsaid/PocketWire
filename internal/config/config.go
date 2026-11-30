package config

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
)

const (
	KindTailscale = "tailscale"
	KindLAN       = "lan"
	KindManual    = "manual"
)

type Address struct {
	Host string `json:"host"`
	Port int    `json:"port,omitempty"`
	Kind string `json:"kind"`
}

type Device struct {
	Serial        string    `json:"serial"`
	Model         string    `json:"model,omitempty"`
	Product       string    `json:"product,omitempty"`
	Android       string    `json:"android,omitempty"`
	Port          int       `json:"port"`
	TailscaleName string    `json:"tailscaleName,omitempty"`
	Addresses     []Address `json:"addresses"`
}

func (d *Device) Endpoint(a Address) string {
	port := a.Port
	if port == 0 {
		port = d.Port
	}
	return net.JoinHostPort(a.Host, strconv.Itoa(port))
}

func (d *Device) HasKind(kind string) bool {
	for _, a := range d.Addresses {
		if a.Kind == kind {
			return true
		}
	}
	return false
}

// MergeDetected stores the addresses just read from the phone. Addresses added by
// hand stay, Tailscale addresses stay because a node keeps them, and local network
// addresses are replaced because they belong to whatever Wi-Fi the phone is on.
func (d *Device) MergeDetected(found []Address) bool {
	var merged []Address
	seen := map[string]bool{}
	add := func(a Address) {
		if !seen[a.Host] {
			seen[a.Host] = true
			merged = append(merged, a)
		}
	}
	for _, a := range d.Addresses {
		if a.Kind == KindManual {
			add(a)
		}
	}
	for _, a := range found {
		if a.Kind == KindTailscale {
			add(a)
		}
	}
	for _, a := range d.Addresses {
		if a.Kind == KindTailscale {
			add(a)
		}
	}
	for _, a := range found {
		if a.Kind == KindLAN {
			add(a)
		}
	}
	if reflect.DeepEqual(merged, d.Addresses) {
		return false
	}
	d.Addresses = merged
	return true
}

type Config struct {
	Default string             `json:"default,omitempty"`
	Devices map[string]*Device `json:"devices"`
	path    string
}

func Path() (string, error) {
	if p := os.Getenv("POCKETWIRE_CONFIG"); p != "" {
		return p, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "pocketwire", "config.json"), nil
}

func Load() (*Config, error) {
	path, err := Path()
	if err != nil {
		return nil, err
	}
	cfg := &Config{Devices: map[string]*Device{}, path: path}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, err
	}
	if cfg.Devices == nil {
		cfg.Devices = map[string]*Device{}
	}
	return cfg, nil
}

func (c *Config) Path() string { return c.path }

func (c *Config) Save() error {
	dir := filepath.Dir(c.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, filepath.Base(c.path)+".*.tmp")
	if err != nil {
		return err
	}
	_, err = f.Write(append(data, '\n'))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), c.path)
	}
	if err != nil {
		_ = os.Remove(f.Name())
	}
	return err
}

func (c *Config) Names() []string {
	names := make([]string, 0, len(c.Devices))
	for name := range c.Devices {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (c *Config) NameForSerial(serial string) string {
	for _, name := range c.Names() {
		if c.Devices[name].Serial == serial {
			return name
		}
	}
	return ""
}

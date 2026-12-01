package tailscale

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"slices"
	"strings"
)

func Locate() string {
	if p, err := exec.LookPath("tailscale"); err == nil {
		return p
	}
	for _, p := range []string{
		"/Applications/Tailscale.app/Contents/MacOS/Tailscale",
		`C:\Program Files\Tailscale\tailscale.exe`,
	} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

type Node struct {
	HostName     string   `json:"HostName"`
	DNSName      string   `json:"DNSName"`
	OS           string   `json:"OS"`
	TailscaleIPs []string `json:"TailscaleIPs"`
	Online       bool     `json:"Online"`
	Active       bool     `json:"Active"`
	Relay        string   `json:"Relay"`
	CurAddr      string   `json:"CurAddr"`
}

// Relayed reports whether traffic to the node goes through a DERP relay because
// no direct connection could be made. It is only known while traffic flows.
func (n *Node) Relayed() bool {
	return n.Active && n.CurAddr == "" && n.Relay != ""
}

// Name is the node's MagicDNS name, which is unique in the tailnet.
func (n *Node) Name() string {
	if label, _, _ := strings.Cut(n.DNSName, "."); label != "" {
		return label
	}
	return n.HostName
}

type Status struct {
	BackendState string           `json:"BackendState"`
	Self         *Node            `json:"Self"`
	Peer         map[string]*Node `json:"Peer"`
}

func Get(ctx context.Context, path string) (*Status, error) {
	out, err := exec.CommandContext(ctx, path, "status", "--json").Output()
	if err != nil && len(out) == 0 {
		return nil, err
	}
	var st Status
	if err := json.Unmarshal(out, &st); err != nil {
		return nil, err
	}
	return &st, nil
}

func (s *Status) Running() bool { return s.BackendState == "Running" }

func (s *Status) PeerByIP(ip string) *Node {
	for _, n := range s.Peer {
		for _, addr := range n.TailscaleIPs {
			if addr == ip {
				return n
			}
		}
	}
	return nil
}

// PeerByName finds a peer by its MagicDNS name, then by its host name, which
// several nodes may share.
func (s *Status) PeerByName(name string) *Node {
	keys := make([]string, 0, len(s.Peer))
	for k := range s.Peer {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, nodeName := range []func(*Node) string{(*Node).Name, func(n *Node) string { return n.HostName }} {
		for _, k := range keys {
			if n := s.Peer[k]; n != nil && strings.EqualFold(nodeName(n), name) {
				return n
			}
		}
	}
	return nil
}

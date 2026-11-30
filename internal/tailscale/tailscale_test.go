package tailscale

import "testing"

func TestPeerByNamePrefersDNSName(t *testing.T) {
	st := &Status{Peer: map[string]*Node{
		"a": {HostName: "pixel", DNSName: "pixel-old.tail.ts.net."},
		"b": {HostName: "phone", DNSName: "pixel.tail.ts.net."},
		"c": {HostName: "pixel", DNSName: "pixel-2.tail.ts.net."},
	}}
	for range 20 {
		if n := st.PeerByName("Pixel"); n != st.Peer["b"] {
			t.Fatalf("got %+v", n)
		}
		if n := st.PeerByName("pixel-old"); n != st.Peer["a"] {
			t.Fatalf("got %+v", n)
		}
	}
	delete(st.Peer, "b")
	for range 20 {
		if n := st.PeerByName("pixel"); n != st.Peer["a"] {
			t.Fatalf("host name match is not deterministic: %+v", n)
		}
	}
	if st.PeerByName("missing") != nil {
		t.Fatal("found a missing peer")
	}
}

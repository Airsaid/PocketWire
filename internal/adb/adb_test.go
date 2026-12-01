package adb

import (
	"reflect"
	"testing"
)

func TestParseDevices(t *testing.T) {
	out := `* daemon started successfully
List of devices attached
a1b2c3d4               device usb:51445760X product:dada model:24129PN74C device:dada transport_id:13
100.101.7.8:5555       offline
emulator-5554          unauthorized
`
	got := ParseDevices(out)
	if len(got) != 3 {
		t.Fatalf("got %d entries", len(got))
	}
	if got[0].Serial != "a1b2c3d4" || got[0].State != "device" || got[0].Attrs["model"] != "24129PN74C" {
		t.Fatalf("unexpected first entry: %+v", got[0])
	}
	if got[1].State != "offline" || !IsNetwork(got[1].Serial) || IsNetwork(got[2].Serial) {
		t.Fatalf("unexpected entries: %+v", got)
	}
}

func TestParseAddresses(t *testing.T) {
	out := `1: lo    inet 127.0.0.1/8 scope host lo\       valid_lft forever preferred_lft forever
19: rmnet_data2    inet 100.72.184.9/30 scope global rmnet_data2\       valid_lft forever
30: wlan0    inet 192.168.1.23/24 brd 192.168.1.255 scope global wlan0\       valid_lft forever
30: wlan0    inet6 fe80::1/64 scope link \       valid_lft forever
32: tun0    inet6 fd7a:115c:a1e0::7401:2b3c/128 scope global \       valid_lft forever
32: tun0    inet 100.101.7.8/32 scope global tun0\       valid_lft forever
`
	got := ParseAddresses(out)
	want := []Address{
		{IP: "100.101.7.8", Interface: "tun0", Kind: KindTailscale},
		{IP: "fd7a:115c:a1e0::7401:2b3c", Interface: "tun0", Kind: KindTailscale},
		{IP: "192.168.1.23", Interface: "wlan0", Kind: KindLAN},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
	if OtherVPN(out) {
		t.Fatal("Tailscale should not count as another VPN")
	}
	if !OtherVPN("32: tun0    inet 172.19.0.1/30 scope global tun0\\") {
		t.Fatal("a proxy VPN on tun0 should be reported")
	}
}

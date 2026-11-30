package config

import (
	"reflect"
	"testing"
)

func TestMergeDetected(t *testing.T) {
	d := &Device{Port: 5555, Addresses: []Address{
		{Host: "10.0.0.5", Port: 15555, Kind: KindManual},
		{Host: "100.101.7.8", Kind: KindTailscale},
		{Host: "192.168.1.23", Kind: KindLAN},
	}}
	changed := d.MergeDetected([]Address{{Host: "172.20.10.4", Kind: KindLAN}})
	want := []Address{
		{Host: "10.0.0.5", Port: 15555, Kind: KindManual},
		{Host: "100.101.7.8", Kind: KindTailscale},
		{Host: "172.20.10.4", Kind: KindLAN},
	}
	if !changed || !reflect.DeepEqual(d.Addresses, want) {
		t.Fatalf("got %+v (changed=%v)", d.Addresses, changed)
	}
	if d.MergeDetected([]Address{{Host: "172.20.10.4", Kind: KindLAN}}) {
		t.Fatal("merging the same addresses again should not report a change")
	}
	if got := d.Endpoint(d.Addresses[0]); got != "10.0.0.5:15555" {
		t.Fatalf("endpoint %q", got)
	}
	if got := d.Endpoint(Address{Host: "fd7a:115c:a1e0::1"}); got != "[fd7a:115c:a1e0::1]:5555" {
		t.Fatalf("endpoint %q", got)
	}
}

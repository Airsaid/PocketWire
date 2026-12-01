package cli

import (
	"testing"

	"github.com/Airsaid/PocketWire/internal/config"
)

func TestPickOrder(t *testing.T) {
	cfg := &config.Config{Default: "pixel", Devices: map[string]*config.Device{
		"pixel":  {Serial: "P1"},
		"galaxy": {Serial: "G1"},
	}}
	env := map[string]string{}
	old := getenv
	getenv = func(k string) string { return env[k] }
	t.Cleanup(func() { getenv = old })

	cases := []struct {
		arg, pwDevice, androidSerial string
		wantName                     string
		wantSetUp                    bool
	}{
		{wantName: "pixel", wantSetUp: true},
		{androidSerial: "emulator-5554", wantName: "emulator-5554"},
		{androidSerial: "G1", wantName: "galaxy", wantSetUp: true},
		{pwDevice: "galaxy", androidSerial: "emulator-5554", wantName: "galaxy", wantSetUp: true},
		{arg: "pixel", pwDevice: "galaxy", androidSerial: "G1", wantName: "pixel", wantSetUp: true},
	}
	for _, c := range cases {
		env["POCKETWIRE_DEVICE"], env["ANDROID_SERIAL"] = c.pwDevice, c.androidSerial
		a := &App{cfg: cfg, deviceArg: c.arg}
		name, dev, err := a.pick()
		if err != nil || name != c.wantName || (dev != nil) != c.wantSetUp {
			t.Errorf("%+v: got %q %v %v", c, name, dev, err)
		}
	}
}

func TestEmulatorTransport(t *testing.T) {
	for serial, want := range map[string]string{
		"emulator-5554":   "emulator",
		"R5CT1234":        "usb",
		"100.64.1.2:5555": "tcp",
	} {
		if got := transportOf(serial); got != want {
			t.Errorf("transportOf(%q) = %q, want %q", serial, got, want)
		}
	}
	tg := target{Serial: "emulator-5554", Transport: "emulator", Network: "adb"}
	if got := tg.describe(); got != "emulator-5554 (emulator)" {
		t.Fatalf("describe() = %q", got)
	}
}

package cli

import (
	"os"
	"testing"

	"github.com/Airsaid/PocketWire/internal/uitree"
)

func TestConfirmButtonOnHyperOSPrompt(t *testing.T) {
	data, err := os.ReadFile("testdata/hyperos-install-prompt.xml")
	if err != nil {
		t.Fatal(err)
	}
	nodes, err := uitree.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	n := confirmButton(nodes)
	if n == nil || n.Text != "继续安装" || n.ID != "android:id/button2" {
		t.Fatalf("confirmButton = %+v, want 继续安装", n)
	}
}

func TestConfirmButtonIgnoresOtherApps(t *testing.T) {
	nodes := []uitree.Node{{Text: "安装", Package: "com.example.store", Clickable: true, Enabled: true}}
	if n := confirmButton(nodes); n != nil {
		t.Fatalf("confirmButton = %+v, want none", n)
	}
}

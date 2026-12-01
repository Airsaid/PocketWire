package cli

import (
	"os"
	"testing"
)

func TestConfirmButtonOnHyperOSPrompt(t *testing.T) {
	data, err := os.ReadFile("testdata/hyperos-install-prompt.xml")
	if err != nil {
		t.Fatal(err)
	}
	button, err := parseInstallPrompt(string(data))
	if err != nil {
		t.Fatal(err)
	}
	if button == nil || *button != (installButton{label: "继续安装", x: 346, y: 2431}) {
		t.Fatalf("got %+v, want 继续安装 at 346,2431", button)
	}
}

func TestConfirmButtonIgnoresOtherApps(t *testing.T) {
	const dump = `<hierarchy><node text="安装" package="com.example.store" clickable="true" enabled="true" bounds="[1,1][10,10]"/></hierarchy>`
	button, err := parseInstallPrompt(dump)
	if err != nil {
		t.Fatal(err)
	}
	if button != nil {
		t.Fatalf("got %+v, want no install confirmation", button)
	}
}

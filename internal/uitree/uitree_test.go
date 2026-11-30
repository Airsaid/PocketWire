package uitree

import (
	"strings"
	"testing"
)

const sample = `UI hierchary dumped to: /dev/tty
<?xml version='1.0' encoding='UTF-8' standalone='yes' ?><hierarchy rotation="0">
<node index="0" text="" resource-id="" class="android.widget.FrameLayout" package="com.example" content-desc="" checkable="false" checked="false" clickable="false" enabled="true" focusable="false" focused="false" scrollable="false" long-clickable="false" password="false" selected="false" bounds="[0,0][1080,2400]">
  <node index="0" text="" resource-id="com.example:id/row" class="android.widget.LinearLayout" package="com.example" content-desc="" checkable="false" checked="false" clickable="true" enabled="true" focusable="true" focused="false" scrollable="false" long-clickable="false" password="false" selected="false" bounds="[0,200][1080,400]">
    <node index="0" text="Sign in" resource-id="com.example:id/title" class="android.widget.TextView" package="com.example" content-desc="" checkable="false" checked="false" clickable="false" enabled="true" focusable="false" focused="false" scrollable="false" long-clickable="false" password="false" selected="false" bounds="[40,250][400,350]" />
  </node>
  <node index="1" text="Sign in with Google" resource-id="" class="android.widget.Button" package="com.example" content-desc="" checkable="false" checked="false" clickable="true" enabled="false" focusable="true" focused="false" scrollable="false" long-clickable="false" password="false" selected="false" bounds="[0,500][1080,600]" />
  <node index="2" text="" resource-id="com.example:id/email" class="android.widget.EditText" package="com.example" content-desc="Email" checkable="false" checked="false" clickable="true" enabled="true" focusable="true" focused="true" scrollable="false" long-clickable="true" password="false" selected="false" bounds="[0,700][1080,800]" />
  <node index="3" text="" resource-id="" class="android.view.View" package="com.example" content-desc="" checkable="false" checked="false" clickable="false" enabled="true" focusable="false" focused="false" scrollable="false" long-clickable="false" password="false" selected="false" bounds="[0,0][0,0]" />
</node>
</hierarchy>`

func TestParseAndFormat(t *testing.T) {
	nodes, err := Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 6 {
		t.Fatalf("got %d nodes", len(nodes))
	}
	shown := Interesting(nodes)
	if len(shown) != 4 {
		t.Fatalf("got %d interesting nodes", len(shown))
	}
	if got := Format(shown[1]); got != `TextView "Sign in" id=title @220,300` {
		t.Fatalf("format: %s", got)
	}
	if got := Format(shown[2]); got != `Button "Sign in with Google" @540,550 clickable disabled` {
		t.Fatalf("format: %s", got)
	}
	if got := Format(shown[3]); got != `EditText desc="Email" id=email @540,750 clickable editable focused` {
		t.Fatalf("format: %s", got)
	}
}

func TestMatch(t *testing.T) {
	nodes, _ := Parse([]byte(sample))
	if m := Match(nodes, Selector{Any: "sign in"}); len(m) != 1 || m[0].Text != "Sign in" {
		t.Fatalf("exact match should win: %+v", m)
	}
	if m := Match(nodes, Selector{Any: "Google"}); len(m) != 1 || m[0].Y != 550 {
		t.Fatalf("partial match: %+v", m)
	}
	if m := Match(nodes, Selector{Any: "email"}); len(m) != 1 || !m[0].Editable {
		t.Fatalf("description match: %+v", m)
	}
	if m := Match(nodes, Selector{ID: "row"}); len(m) != 1 || !m[0].Clickable {
		t.Fatalf("id match: %+v", m)
	}
	if m := Match(nodes, Selector{Any: "sign"}); len(m) != 2 {
		t.Fatalf("partial matches: %+v", m)
	}
	if m := Match(nodes, Selector{Any: "missing"}); len(m) != 0 {
		t.Fatalf("unexpected match: %+v", m)
	}
}

func TestMatchTextCopiedFromUI(t *testing.T) {
	long := strings.Repeat("word ", 30)
	nodes := []Node{
		{Text: "Line one\nline  two", Bounds: [4]int{0, 0, 10, 10}},
		{Text: long, Bounds: [4]int{0, 20, 10, 30}},
	}
	if m := Match(nodes, Selector{Any: oneLine(nodes[0].Text)}); len(m) != 1 || m[0].Text != nodes[0].Text {
		t.Fatalf("multi-line text: %+v", m)
	}
	if m := Match(nodes, Selector{Any: oneLine(long)}); len(m) != 1 || m[0].Text != long {
		t.Fatalf("truncated text: %+v", m)
	}
}

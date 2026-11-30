package uitree

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
)

type Node struct {
	Text       string `json:"text,omitempty"`
	Desc       string `json:"desc,omitempty"`
	ID         string `json:"id,omitempty"`
	Class      string `json:"class"`
	Package    string `json:"package,omitempty"`
	Clickable  bool   `json:"clickable,omitempty"`
	LongClick  bool   `json:"longClickable,omitempty"`
	Scrollable bool   `json:"scrollable,omitempty"`
	Editable   bool   `json:"editable,omitempty"`
	Checkable  bool   `json:"checkable,omitempty"`
	Checked    bool   `json:"checked,omitempty"`
	Selected   bool   `json:"selected,omitempty"`
	Focused    bool   `json:"focused,omitempty"`
	Password   bool   `json:"password,omitempty"`
	Enabled    bool   `json:"enabled"`
	Bounds     [4]int `json:"bounds"`
	X          int    `json:"x"`
	Y          int    `json:"y"`
}

func (n Node) Area() int {
	return max(0, n.Bounds[2]-n.Bounds[0]) * max(0, n.Bounds[3]-n.Bounds[1])
}

func (n Node) contains(o Node) bool {
	return n.Bounds[0] <= o.Bounds[0] && n.Bounds[1] <= o.Bounds[1] &&
		n.Bounds[2] >= o.Bounds[2] && n.Bounds[3] >= o.Bounds[3]
}

// Parse reads the XML written by `uiautomator dump`, ignoring anything around it.
func Parse(data []byte) ([]Node, error) {
	start := bytes.Index(data, []byte("<hierarchy"))
	end := bytes.LastIndex(data, []byte("</hierarchy>"))
	if start < 0 || end < start {
		return nil, errors.New("no UI hierarchy in the output")
	}
	dec := xml.NewDecoder(bytes.NewReader(data[start : end+len("</hierarchy>")]))
	var nodes []Node
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "node" {
			continue
		}
		nodes = append(nodes, parseNode(se.Attr))
	}
	if len(nodes) == 0 {
		return nil, errors.New("the UI hierarchy is empty")
	}
	return nodes, nil
}

func parseNode(attrs []xml.Attr) Node {
	var n Node
	for _, a := range attrs {
		v := a.Value
		switch a.Name.Local {
		case "text":
			n.Text = v
		case "content-desc":
			n.Desc = v
		case "resource-id":
			n.ID = v
		case "class":
			n.Class = v
		case "package":
			n.Package = v
		case "clickable":
			n.Clickable = v == "true"
		case "long-clickable":
			n.LongClick = v == "true"
		case "scrollable":
			n.Scrollable = v == "true"
		case "checkable":
			n.Checkable = v == "true"
		case "checked":
			n.Checked = v == "true"
		case "selected":
			n.Selected = v == "true"
		case "focused":
			n.Focused = v == "true"
		case "password":
			n.Password = v == "true"
		case "enabled":
			n.Enabled = v == "true"
		case "bounds":
			_, _ = fmt.Sscanf(v, "[%d,%d][%d,%d]", &n.Bounds[0], &n.Bounds[1], &n.Bounds[2], &n.Bounds[3])
		}
	}
	n.Editable = strings.Contains(n.Class, "EditText") || strings.Contains(n.Class, "AutoCompleteTextView")
	n.X = (n.Bounds[0] + n.Bounds[2]) / 2
	n.Y = (n.Bounds[1] + n.Bounds[3]) / 2
	return n
}

// Interesting keeps the elements worth showing to a person or an agent: anything
// with text or a description, and anything that can be operated.
func Interesting(nodes []Node) []Node {
	var out []Node
	for _, n := range nodes {
		if n.Area() == 0 {
			continue
		}
		if strings.TrimSpace(n.Text) != "" || strings.TrimSpace(n.Desc) != "" ||
			n.Clickable || n.Scrollable || n.Editable || n.Checkable {
			out = append(out, n)
		}
	}
	return out
}

func ShortClass(class string) string {
	if i := strings.LastIndex(class, "."); i >= 0 {
		return class[i+1:]
	}
	return class
}

func ShortID(id string) string {
	if _, after, ok := strings.Cut(id, ":id/"); ok {
		return after
	}
	return id
}

func Format(n Node) string {
	var b strings.Builder
	b.WriteString(ShortClass(n.Class))
	if n.Text != "" {
		fmt.Fprintf(&b, " %q", oneLine(n.Text))
	}
	if n.Desc != "" && n.Desc != n.Text {
		fmt.Fprintf(&b, " desc=%q", oneLine(n.Desc))
	}
	if n.ID != "" {
		fmt.Fprintf(&b, " id=%s", ShortID(n.ID))
	}
	fmt.Fprintf(&b, " @%d,%d", n.X, n.Y)
	var flags []string
	add := func(ok bool, flag string) {
		if ok {
			flags = append(flags, flag)
		}
	}
	add(n.Clickable, "clickable")
	add(n.Scrollable, "scrollable")
	add(n.Editable, "editable")
	add(n.Checkable && n.Checked, "checked")
	add(n.Checkable && !n.Checked, "unchecked")
	add(n.Selected, "selected")
	add(n.Focused, "focused")
	add(n.Password, "password")
	add(!n.Enabled, "disabled")
	if len(flags) > 0 {
		b.WriteString(" " + strings.Join(flags, " "))
	}
	return b.String()
}

func oneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 80 {
		return string(r[:80]) + "…"
	}
	return s
}

type Selector struct {
	Any  string
	Text string
	Desc string
	ID   string
}

func (s Selector) Empty() bool { return s.Any == "" && s.Text == "" && s.Desc == "" && s.ID == "" }

func (s Selector) String() string {
	var parts []string
	if s.Any != "" {
		parts = append(parts, fmt.Sprintf("%q", s.Any))
	}
	if s.Text != "" {
		parts = append(parts, fmt.Sprintf("text=%q", s.Text))
	}
	if s.Desc != "" {
		parts = append(parts, fmt.Sprintf("desc=%q", s.Desc))
	}
	if s.ID != "" {
		parts = append(parts, "id="+s.ID)
	}
	return strings.Join(parts, " ")
}

// Match finds the visible elements a selector names. Exact matches win over partial
// ones, and when one match encloses another, only the innermost is kept.
func Match(nodes []Node, s Selector) []Node {
	match := func(exact bool) []Node {
		var out []Node
		for _, n := range nodes {
			if n.Area() > 0 && s.matches(n, exact) {
				out = append(out, n)
			}
		}
		return out
	}
	found := match(true)
	if len(found) == 0 && (s.Any != "" || s.Text != "" || s.Desc != "") {
		found = match(false)
	}
	return innermost(found)
}

func (s Selector) matches(n Node, exact bool) bool {
	if s.ID != "" && n.ID != s.ID && ShortID(n.ID) != s.ID {
		return false
	}
	if s.Text != "" && !same(n.Text, s.Text, exact) {
		return false
	}
	if s.Desc != "" && !same(n.Desc, s.Desc, exact) {
		return false
	}
	if s.Any != "" && !same(n.Text, s.Any, exact) && !same(n.Desc, s.Any, exact) {
		return false
	}
	return true
}

func same(value, want string, exact bool) bool {
	value = normalize(value)
	want = normalize(strings.TrimSuffix(strings.TrimSpace(want), "…"))
	if value == "" || want == "" {
		return false
	}
	if exact {
		return strings.EqualFold(value, want)
	}
	return strings.Contains(strings.ToLower(value), strings.ToLower(want))
}

// normalize collapses whitespace, so text copied from the one-line `ui` output
// still matches elements whose text has line breaks or repeated spaces.
func normalize(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func innermost(nodes []Node) []Node {
	var out []Node
	for i, n := range nodes {
		enclosing := false
		for j, o := range nodes {
			if i != j && n.contains(o) && (n.Area() > o.Area() || (n.Area() == o.Area() && i < j)) {
				enclosing = true
				break
			}
		}
		if !enclosing {
			out = append(out, n)
		}
	}
	return out
}

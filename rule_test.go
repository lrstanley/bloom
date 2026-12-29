// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package bloom

import (
	"fmt"
	"image"
	"strings"
	"testing"
	"unsafe"

	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/bloom/on"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

func ExampleRule() {
	b := lipgloss.NormalBorder()
	jobs := Rule(b).
		Place(Start, Text(" jobs ")).
		Place(End, Text(" 3/12 "))
	network := Rule(b).Inset(0).Place(Start, Text("Network "))

	fmt.Println(ansi.Strip(Render(24, 2, Column(jobs, network))))
	// Output:
	// ─ jobs ────────── 3/12 ─
	// Network ────────────────
}

func ExampleRuleNode_Ends() {
	b := lipgloss.RoundedBorder()
	side := lipgloss.NewStyle().Border(b, false, true)

	fmt.Println(ansi.Strip(Render(16, 5, Column(
		Rule(b).Ends(b.TopLeft, b.TopRight),
		Box(side, Text("sign in")),
		Rule(b).Ends(b.MiddleLeft, b.MiddleRight).Place(Center, Text(" or ")),
		Box(side, Text("sign up")),
		Rule(b).Ends(b.BottomLeft, b.BottomRight),
	))))
	// Output:
	// ╭──────────────╮
	// │sign in       │
	// ├───── or ─────┤
	// │sign up       │
	// ╰──────────────╯
}

func TestRule(t *testing.T) {
	t.Parallel()

	normal := Rule(lipgloss.NormalBorder())
	for _, tt := range []struct {
		name string
		w, h int
		node Child
		want string
	}{
		{"in a column", 5, 3, Column(Text("a"), normal, Text("b")), "a\n─────\nb"},
		{"in a row", 9, 2, Row(Text("a"), normal.Vertical(), Text("b\nc")), "a│b\n │c"},
		{"filling a row", 7, 1, Row(Text("a"), Fill(normal), Text("b")), "a─────b"},
		{"given more room", 3, 2, normal, "───"},
		{"given more room, down", 3, 2, normal.Vertical(), "│\n│"},
		{"several characters", 5, 1, Rule(lipgloss.Border{Top: "─╌"}), "─╌─╌─"},
		{"several characters, down", 1, 3, Rule(lipgloss.Border{Left: "│┆"}).Vertical(), "│\n┆\n│"},
		{"wide", 5, 1, Rule(lipgloss.Border{Top: "世"}).Ends("", "|"), "世世|"},
		{"wide, not fitting", 4, 1, Rule(lipgloss.Border{Top: "世"}).Ends("", "|"), "世 |"},
		{"no glyph", 5, 1, Rule(lipgloss.Border{}).Ends("<", ">"), "<   >"},
		{"ends", 5, 1, normal.Ends("├", "┤"), "├───┤"},
		{"one end", 5, 1, normal.Ends("", "┤"), "────┤"},
		{"ends, down", 1, 3, normal.Vertical().Ends("┬", "┴"), "┬\n│\n┴"},
		{"only ends", 2, 1, normal.Ends("├", "┤"), "├┤"},
		{"no room for both ends", 1, 1, normal.Ends("├", "┤"), "├"},
		{"no room", 0, 1, normal, ""},
	} {
		if got := trimmed(Render(tt.w, tt.h, tt.node)); got != tt.want {
			t.Errorf("%s:\n%s\nwant:\n%s", tt.name, got, tt.want)
		}
	}
}

// trimmed returns the text of a frame, without the blanks after its lines or
// the blank lines at its end.
func trimmed(frame string) string {
	lines := strings.Split(ansi.Strip(frame), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

func TestRulePlace(t *testing.T) {
	t.Parallel()

	rule := Rule(lipgloss.NormalBorder()).Ends("├", "┤").
		Place(Center, Text("mid").ID("mid")).
		Place(Start, Text("ab").ID("a")).
		Place(Start, nil).
		Place(End, Text("yz").ID("z")).
		Place(End, Text("!"))
	for w, want := range map[int]string{
		20: "├─ab─────mid──!─yz─┤",
		14: "├─ab─mi─!─yz─┤",
		8:  "├─ab─y─┤",
		6:  "├─ab─┤",
		5:  "├─a─┤",
		4:  "├──┤",
		2:  "├┤",
	} {
		if got := trimmed(Render(w, 1, rule)); got != want {
			t.Errorf("in %d cells, got %s, want %s", w, got, want)
		}
	}

	edges := Rule(lipgloss.NormalBorder()).Place(Start, Text("ab")).Place(End, Text("yz"))
	for _, tt := range []struct {
		node Child
		w, h int
		want string
	}{
		{edges.Inset(0), 9, 1, "ab─────yz"},
		{edges.Inset(-1), 9, 1, "ab─────yz"},
		{edges.Inset(2), 9, 1, "──ab─yz──"},
		{edges.Inset(5), 9, 1, "─────────"},
		{edges.Inset(0).Ends("├", "┤"), 9, 1, "├ab───yz┤"},
		{edges.Inset(0), 4, 1, "ab─y"}, // the first keeps its room
		{edges.Inset(0).Place(Center, Text("m")), 9, 1, "ab──m──yz"},
		{edges.Inset(0).Vertical(), 1, 6, "a\nb\n│\n│\ny\nz"},
	} {
		if got := trimmed(Render(tt.w, tt.h, tt.node)); got != tt.want {
			t.Errorf("inset:\n%s\nwant:\n%s", got, tt.want)
		}
	}

	at := Rule(lipgloss.NormalBorder()).
		PlaceAt(4, Text("┬")).
		PlaceAt(-3, Text("┬")).
		PlaceAt(0, Text("ab ").ID("title")).
		PlaceAt(-1, Text("long")).
		PlaceAt(11, Text("x").ID("outside")).
		PlaceAt(-12, Text("x").ID("before"))
	if got, want := trimmed(Render(11, 1, at)), "ab ─┬───┬─l"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	f := Solve(11, 1, at)
	expectRect(t, f, "title", image.Rect(0, 0, 3, 1))
	for _, id := range []ID{"outside", "before"} {
		if _, ok := f.Rect(id); ok {
			t.Errorf("%s is shown", id)
		}
	}

	// Down a vertical rule, whenever it was made vertical.
	down := Rule(lipgloss.NormalBorder()).Place(Center, Text("or").Truncate()).PlaceAt(0, Text("┬")).Vertical()
	if got, want := trimmed(Render(3, 6, down)), "┬\n│\no\nr\n│\n│"; got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}

	// A rule kept by the program isn't changed by what is placed on a copy.
	base := Rule(lipgloss.NormalBorder()).Place(Start, Text("a"))
	one, two := base.Place(Start, Text("b")), base.Place(Start, Text("c"))
	if got := trimmed(Render(7, 2, Column(one, two))); got != "─a─b───\n─a─c───" {
		t.Errorf("got:\n%s", got)
	}
}

func TestRuleStyle(t *testing.T) {
	t.Parallel()

	red, blue := lipgloss.NewStyle().Foreground(lipgloss.Color("#ff0000")), lipgloss.NewStyle().Foreground(lipgloss.Color("#0000ff"))
	rule := Rule(lipgloss.NormalBorder()).Style(red.Faint(true)).HoverStyle(blue).Place(Start, Text("t")).ID("rule")
	r := New()
	cell := func(x, y int) *uv.Cell {
		return canvas.Parse(r.Render(5, 2, Column(Fixed(2, rule))), ansi.GraphemeWidth).CellAt(x, y)
	}
	if c := cell(0, 0); c.Style.Fg != lipgloss.Color("#ff0000") || c.Style.Attrs == 0 {
		t.Errorf("the line is drawn with %+v", c.Style)
	}
	if c := cell(1, 0); c.Content != "t" || c.Style.Fg != nil {
		t.Errorf("what is on the line is %+v", c)
	}
	// Only the line itself is under the pointer, and not the room below it.
	expectRect(t, r.Frame(), "rule", image.Rect(0, 0, 5, 1))
	r.Update(move(3, 1))
	if c := cell(3, 0); c.Style.Fg != lipgloss.Color("#ff0000") {
		t.Error("the line is hovered from below it")
	}
	r.Update(move(3, 0))
	if c := cell(3, 0); c.Style.Fg != lipgloss.Color("#0000ff") {
		t.Errorf("the hovered line is drawn with %+v", c.Style)
	}
}

func TestRuleMouse(t *testing.T) {
	t.Parallel()

	var l log
	rule := Rule(lipgloss.NormalBorder()).On(on.Click(l.add("line"))).
		Place(End, Text("x").On(on.Click(l.add("close"))))
	r := New()
	r.Render(6, 2, Column(Fixed(2, rule)))
	r.ClickAt(4, 0)
	r.ClickAt(1, 0)
	r.ClickAt(1, 1) // below the line
	expect(t, &l, "close", "line")
}

// The text on a rule is selected with what is around it, but not the line.
func TestRuleSelect(t *testing.T) {
	t.Parallel()

	tree := func() Child {
		return Column(
			Rule(lipgloss.NormalBorder()).PlaceAt(0, Text("Network ")), Text("port 80"),
			Rule(lipgloss.NormalBorder()), Text("port 443"),
		).Selectable()
	}
	r := New()
	msg, _ := selectDrag(r, 12, 4, tree, 0, [2]int{0, 0}, [2]int{5, 1}, [2]int{11, 3})
	if want := "Network\nport 80\nport 443"; msg.Text != want {
		t.Errorf("selected %q, want %q", msg.Text, want)
	}
}

func TestRuleUnchangedFrame(t *testing.T) {
	t.Parallel()

	r := New()
	draw := func(w int, end string) string {
		return r.Render(w, 1, Rule(lipgloss.NormalBorder()).Ends("", end).Place(Start, Text("a")))
	}
	first := draw(6, "")
	if again := draw(6, ""); unsafe.StringData(first) != unsafe.StringData(again) {
		t.Error("an unchanged rule was drawn again")
	}
	if got := trimmed(draw(6, "┤")); got != "─a───┤" {
		t.Errorf("with an end, got %q", got)
	}
	if got := trimmed(draw(4, "┤")); got != "─a─┤" {
		t.Errorf("shorter, got %q", got)
	}
}

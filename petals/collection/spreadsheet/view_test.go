// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package spreadsheet

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// at fails the test unless the selection, and with it the cursor, is where it should be. The cursor is in
// the first cell of a name such as "B3:A1".
func (p *page) at(t *testing.T, want string) {
	t.Helper()
	got := p.v.Cursor().String()
	if r := p.v.Selection(); r.From != r.To {
		got += ":" + p.v.anchor.String()
	}
	if got != want {
		t.Fatalf("the cursor is at %s, want %s", got, want)
	}
}

// texts returns what's written in some cells.
func (p *page) texts(names ...string) string {
	var out []string
	for _, n := range names {
		out = append(out, p.v.Sheet().Text(At(n)))
	}
	return strings.Join(out, "|")
}

func TestMove(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		from string
		keys []string
		want string
	}{
		"right":                     {"B2", []string{"right", "l"}, "D2"},
		"left":                      {"C2", []string{"left", "h"}, "A2"},
		"left at the edge":          {"A2", []string{"left"}, "A2"},
		"right at the edge":         {"Z2", []string{"right"}, "Z2"},
		"down":                      {"B2", []string{"down", "j"}, "B4"},
		"up":                        {"B4", []string{"up", "k"}, "B2"},
		"up at the edge":            {"B1", []string{"up"}, "B1"},
		"down at the edge":          {"B100", []string{"down"}, "B100"},
		"jump to the end":           {"B2", []string{"ctrl+down"}, "B6"},
		"jump over nothing":         {"B6", []string{"ctrl+down"}, "B8"},
		"jump past the last":        {"B8", []string{"ctrl+down"}, "B100"},
		"jump back":                 {"B100", []string{"ctrl+up"}, "B8"},
		"jump right":                {"B2", []string{"ctrl+right"}, "G2"},
		"jump left":                 {"G2", []string{"ctrl+left"}, "A2"},
		"start of the row":          {"D5", []string{"home"}, "A5"},
		"end of the row":            {"D5", []string{"end"}, "G5"},
		"first cell":                {"D5", []string{"g"}, "A1"},
		"last cell":                 {"D5", []string{"G"}, "G8"},
		"page down":                 {"B2", []string{"pgdown"}, "B22"},
		"page down and up":          {"B2", []string{"pgdown", "pgup"}, "B2"},
		"select":                    {"B2", []string{"shift+right", "shift+down"}, "C3:B2"},
		"select, going back":        {"B2", []string{"shift+right", "shift+left", "shift+left"}, "A2:B2"},
		"select, then move":         {"B2", []string{"shift+right", "down"}, "C3"},
		"select with all keys":      {"B2", []string{"v", "down", "end"}, "G3:B2"},
		"select with all, and stop": {"B2", []string{"v", "down", "v", "down"}, "B4"},
		"select with all, and esc":  {"B2", []string{"v", "down", "esc", "down"}, "B4"},
		"select columns":            {"B2", []string{"shift+right", "C"}, "C1:B100"},
		"select rows":               {"B2", []string{"shift+down", "V"}, "A3:Z2"},
		"select all":                {"B2", []string{"ctrl+a"}, "A1:G8"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := plainPage(sales())
			p.v.ReadOnly(true).Go(At(tt.from))
			p.draw()
			p.press(tt.keys...)
			p.at(t, tt.want)
			moved := slices.ContainsFunc(p.got, func(m tea.Msg) bool { _, ok := m.(MoveMsg); return ok })
			if moved != (tt.from != tt.want) && !slices.Contains(tt.keys, "pgup") {
				t.Fatalf("sent %v", p.got)
			}
			if moved {
				if m := last[MoveMsg](t, p); m != (MoveMsg{p.v.ID(), p.v.Cursor(), p.v.Selection()}) {
					t.Fatalf("sent %v", m)
				}
			}
		})
	}
}

// TestSelectWhileTyping uses the keys that don't type a letter.
func TestSelectWhileTyping(t *testing.T) {
	t.Parallel()
	for k, want := range map[string]string{"ctrl+space": "B1:B100", "alt+r": "A2:Z2", "f8": "B2"} {
		p := plainPage(sales())
		p.v.Go(At("B2"))
		p.draw()
		p.press(k)
		p.at(t, want)
		if p.v.Editing() {
			t.Fatalf("%s starts an edit", k)
		}
	}
}

// TestInSight moves all over, and checks that the cursor is always drawn whole.
func TestInSight(t *testing.T) {
	t.Parallel()
	for _, frozen := range []Ref{{}, {1, 1}, {2, 3}} {
		for _, size := range [][2]int{{80, 24}, {50, 9}, {30, 12}} {
			p := newPage(terminals()["nocolor"], size[0], size[1], sales())
			p.v.ReadOnly(true).Freeze(frozen.Col, frozen.Row).Width(3, 14)
			for k := range strings.FieldsSeq("right right right right right down down down down pgdown right right right right " +
				"ctrl+down ctrl+right ctrl+up ctrl+left end home pgdown pgup down G g ctrl+right ctrl+down left up") {
				p.press(k)
				d, at := &p.v.drawn, p.v.Cursor()
				x, y, w := d.place(at)
				i := slices.IndexFunc(d.across, func(c placed) bool { return c.col == at.Col })
				if i < 0 || x != d.across[i].x || w != p.v.widthOf(at.Col)+2*d.pad && at.Col != d.left {
					t.Fatalf("frozen %v, %v: after %s, the column of %v isn't in sight: %+v", frozen, size, k, at, d)
				}
				if row := d.rowAt(y - d.head); row != at.Row {
					t.Fatalf("frozen %v, %v: after %s, row %d is where that of %v should be", frozen, size, k, row, at)
				}
			}
		}
	}
}

func TestEdit(t *testing.T) {
	t.Parallel()
	t.Run("enter", func(t *testing.T) {
		t.Parallel()
		p := plainPage(sales())
		p.v.Go(At("B2"))
		p.draw()
		p.press("enter")
		if !p.v.Editing() {
			t.Fatal("there's no edit")
		}
		p.press("backspace", "backspace")
		p.write("99")
		p.has(t, "fx 12499")
		p.press("enter")
		p.at(t, "B3")
		if got := p.texts("B2"); got != "12499" {
			t.Fatalf("it's %q", got)
		}
		p.has(t, "56349")
		if m := last[ChangeMsg](t, p); m != (ChangeMsg{p.v.ID(), Range{At("B2"), At("B2")}}) {
			t.Fatalf("sent %v", m)
		}
	})
	t.Run("cancel", func(t *testing.T) {
		t.Parallel()
		p := plainPage(sales())
		p.v.Go(At("B2"))
		p.draw()
		p.write("7")
		p.has(t, "fx 7")
		p.press("esc")
		p.at(t, "B2")
		if got := p.texts("B2"); got != "12400" || p.v.Editing() || p.v.CanUndo() {
			t.Fatalf("it's %q", got)
		}
	})
	for keys, want := range map[string]string{
		"enter": "C4", "shift+enter": "C2", "tab": "D3", "shift+tab": "B3", "down": "C4", "up": "C2", "left enter": "C4",
	} {
		t.Run(keys, func(t *testing.T) {
			t.Parallel()
			p := plainPage(sales())
			p.v.Go(At("C3"))
			p.draw()
			p.write("hjkl 1") // no key of the view's, and that of a space neither
			p.press(strings.Fields(keys)...)
			p.at(t, want)
			if got := p.texts("C3"); got != "hjkl 1" || p.v.Editing() {
				t.Fatalf("it's %q", got)
			}
		})
	}
	t.Run("nothing changed", func(t *testing.T) {
		t.Parallel()
		p := plainPage(sales())
		p.press("enter", "enter")
		if p.v.CanUndo() || slices.ContainsFunc(p.got, func(m tea.Msg) bool { _, ok := m.(ChangeMsg); return ok }) {
			t.Fatalf("sent %v", p.got)
		}
	})
	t.Run("read only", func(t *testing.T) {
		t.Parallel()
		p := plainPage(sales())
		was := p.v.Sheet().Rows()
		p.v.Go(At("C3")).ReadOnly(true)
		p.draw()
		p.press("enter", "delete", "x", "ctrl+x", "ctrl+d", "ctrl+r", "ctrl+v", "ctrl+z")
		p.write("5")
		p.take(tea.PasteMsg{Content: "1\t2"})
		p.click(t, "9100")
		p.click(t, "9100")
		p.v.Edit()
		if p.v.Editing() || !reflect.DeepEqual(p.v.Sheet().Rows(), was) {
			t.Fatal("it changed")
		}
	})
	t.Run("letters as keys", func(t *testing.T) {
		t.Parallel()
		p := plainPage(sales())
		p.v.TypeToEdit(false)
		p.draw()
		p.press("j", "l", "l", "x")
		p.at(t, "C2")
		if got := p.texts("C2"); got != "" {
			t.Fatalf("it's %q", got)
		}
		p.press("i")
		p.write("xj")
		p.press("enter")
		if got := p.texts("C2"); got != "xj" {
			t.Fatalf("it's %q", got)
		}
	})
	t.Run("blurred", func(t *testing.T) {
		t.Parallel()
		p := plainPage(sales())
		p.write("abc")
		p.focus.Clear()
		p.draw()
		p.write("def")
		p.focus.Set(p.v.ID())
		p.draw()
		p.write("g")
		p.press("enter")
		if got := p.texts("A1"); got != "abcg" {
			t.Fatalf("it's %q", got)
		}
	})
}

// TestPoint picks cells for a formula.
func TestPoint(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		do   func(p *page)
		want string
	}{
		"an arrow":             {func(p *page) { p.write("="); p.press("up") }, "=B6"},
		"more arrows":          {func(p *page) { p.write("="); p.press("up", "up", "left") }, "=A5"},
		"a range":              {func(p *page) { p.write("=SUM("); p.press("up", "up", "shift+up", "shift+up") }, "=SUM(B3:B5)"},
		"after an operator":    {func(p *page) { p.write("="); p.press("up"); p.write("*2+"); p.press("right") }, "=B6*2+C7"},
		"after a comma":        {func(p *page) { p.write("=SUM(1,"); p.press("up") }, "=SUM(1,B6)"},
		"not after a number":   {func(p *page) { p.write("=12"); p.press("up") }, "=12"},
		"not in a text":        {func(p *page) { p.write("12+"); p.press("up") }, "12+"},
		"not after the caret":  {func(p *page) { p.write("=1+"); p.press("home", "right", "right", "backspace"); p.write("7") }, "=7+"},
		"not after it's typed": {func(p *page) { p.write("=A1"); p.press("up") }, "=A1"},
		"not sideways in an edit": {func(p *page) {
			p.v.Sheet().Set(At("B7"), "=1+")
			p.press("enter", "left")
			p.write("0")
		}, "=10+"},
		"up in an edit": {func(p *page) { p.v.Sheet().Set(At("B7"), "=1+"); p.press("enter", "up", "left") }, "=1+A6"},
		"the mouse":     {func(p *page) { p.write("="); p.mouse(clickAt(p, "C3")...) }, "=C3"},
		"another cell":  {func(p *page) { p.write("="); p.mouse(clickAt(p, "C3")...); p.mouse(clickAt(p, "D4")...) }, "=D4"},
		"dragging": {func(p *page) {
			p.write("=SUM(")
			x, y := p.cell("D5")
			toX, toY := p.cell("B3")
			p.drag(x, y, toX, toY)
			p.write(")/2")
		}, "=SUM(B3:D5)/2"},
		"a click elsewhere": {func(p *page) { p.write("=1"); p.mouse(clickAt(p, "C3")...) }, "=1"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := plainPage(sales())
			p.v.Go(At("B7"))
			p.draw()
			tt.do(p)
			p.press("enter")
			if got := p.texts("B7"); got != tt.want {
				t.Fatalf("it's %q, want %q", got, tt.want)
			}
		})
	}
}

// cell returns where a cell is on the screen.
func (p *page) cell(name string) (x, y int) {
	r, ok := p.ui.Frame().Rect(p.v.ID().Sub("grid"))
	if !ok {
		panic("there's no grid")
	}
	x, y, _ = p.v.drawn.place(At(name))
	return r.Min.X + x + 1, r.Min.Y + y
}

func clickAt(p *page, name string) []tea.MouseMsg {
	x, y := p.cell(name)
	at := tea.Mouse{X: x, Y: y, Button: tea.MouseLeft}
	return []tea.MouseMsg{tea.MouseClickMsg(at), tea.MouseReleaseMsg(at)}
}

func TestMouse(t *testing.T) {
	t.Parallel()
	p := plainPage(sales())
	p.mouse(clickAt(p, "C3")...)
	p.at(t, "C3")
	x, y := p.cell("E5")
	p.mouse(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft, Mod: tea.ModShift}, tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
	p.at(t, "E5:C3")
	fromX, fromY := p.cell("D4")
	p.drag(fromX, fromY, x, y)
	p.at(t, "E5:D4")
	p.has(t, "D4:E5", "4 cells")

	p.click(t, " 5 │") // the number of a row
	p.at(t, "A5:Z5")
	headX, headY := p.find(t, "B  ")
	p.drag(headX, headY, x, headY)
	p.at(t, "E1:B100")
	p.mouse(tea.MouseClickMsg{X: 1, Y: headY, Button: tea.MouseLeft}, tea.MouseReleaseMsg{X: 1, Y: headY, Button: tea.MouseLeft})
	p.at(t, "A1:Z100")

	// The edge of a column.
	edge := p.v.drawn.across[1].x + p.v.drawn.across[1].w
	was := p.v.widthOf(1)
	p.drag(edge, headY, edge+5, headY)
	if got := p.v.widthOf(1); got != was+5 {
		t.Fatalf("it's %d wide, and was %d", got, was)
	}
	p.drag(edge+5, headY, 0, headY)
	if got := p.v.widthOf(1); got != 1 {
		t.Fatalf("it's %d wide", got)
	}
	edge = p.v.drawn.across[1].x + p.v.drawn.across[1].w
	at := tea.Mouse{X: edge, Y: headY, Button: tea.MouseLeft}
	p.mouse(tea.MouseClickMsg(at), tea.MouseReleaseMsg(at), tea.MouseClickMsg(at), tea.MouseReleaseMsg(at))
	if got := p.v.widthOf(1); got != was {
		t.Fatalf("it's %d wide after a double click, and was %d", got, was)
	}

	// A double click edits.
	c := clickAt(p, "B8")
	p.mouse(append(c, c...)...)
	if !p.v.Editing() {
		t.Fatal("there's no edit")
	}
	p.mouse(clickAt(p, "D2")...)
	p.at(t, "D2")
	if p.v.Editing() {
		t.Fatal("the edit goes on")
	}
	p.click(t, "fx")
	if !p.v.Editing() {
		t.Fatal("there's no edit from the bar")
	}
}

func TestWheel(t *testing.T) {
	t.Parallel()
	p := plainPage(sales())
	p.v.Freeze(1, 1)
	p.draw()
	x, y := p.cell("C3")
	wheel := func(b tea.MouseButton, mod tea.KeyMod) { p.mouse(tea.MouseWheelMsg{X: x, Y: y, Button: b, Mod: mod}) }
	wheel(tea.MouseWheelDown, 0)
	p.hasNot(t, "North")
	p.has(t, "Region")
	wheel(tea.MouseWheelRight, 0)
	p.hasNot(t, "Q1")
	wheel(tea.MouseWheelDown, tea.ModShift)
	p.hasNot(t, "Q2")
	p.has(t, "Region", "Q3", "◂")
	p.at(t, "A1")
	wheel(tea.MouseWheelUp, 0)
	p.has(t, "North")
	// A move brings the cursor back.
	p.v.Go(At("B2"))
	p.has(t, "Q1")
}

func TestClipboard(t *testing.T) {
	t.Parallel()
	t.Run("formulas", func(t *testing.T) {
		t.Parallel()
		p := plainPage(sales())
		p.v.Select(Range{At("B6"), At("C6")})
		p.draw()
		p.press("ctrl+c")
		if got := strings.Join(p.clip, "|"); got != "45000\t46300" {
			t.Fatalf("it copied %q", got)
		}
		p.v.Go(At("B7"))
		p.draw()
		p.take(tea.PasteMsg{Content: p.clip[0]})
		p.at(t, "B7:C7")
		if got := p.texts("B7", "C7"); got != "=SUM(B3:B6)|=SUM(C3:C6)" {
			t.Fatalf("they're %q", got)
		}
	})
	t.Run("line ends of a terminal", func(t *testing.T) {
		t.Parallel()
		p := plainPage(NewSheet([]string{"1", "=A1*2"}, []string{"2", "=A2*2"}))
		p.v.Select(Range{At("B1"), At("B2")})
		p.draw()
		p.press("ctrl+c")
		p.v.Go(At("C1"))
		p.draw()
		p.take(tea.PasteMsg{Content: strings.ReplaceAll(p.clip[0], "\n", "\r")})
		if got := p.texts("C1", "C2"); got != "=B1*2|=B2*2" {
			t.Fatalf("they're %q", got)
		}
	})
	t.Run("cut", func(t *testing.T) {
		t.Parallel()
		p := plainPage(sales())
		p.v.Go(At("B6"))
		p.draw()
		p.press("ctrl+x")
		if got := p.texts("B6"); got != "" {
			t.Fatalf("it's %q", got)
		}
		p.v.Select(Range{At("B9"), At("C9")})
		p.draw()
		p.take(tea.PasteMsg{Content: p.clip[0]})
		if got := p.texts("B9", "C9"); got != "=SUM(B2:B5)|=SUM(B2:B5)" {
			t.Fatalf("they're %q", got)
		}
	})
	t.Run("from elsewhere", func(t *testing.T) {
		t.Parallel()
		p := plainPage(sales())
		p.v.Go(At("B9"))
		p.draw()
		p.take(tea.PasteMsg{Content: "1\t2\r\n=B9*2\tx\r\n"})
		p.at(t, "B9:C10")
		if got := p.texts("B9", "C9", "B10", "C10"); got != "1|2|=B9*2|x" {
			t.Fatalf("they're %q", got)
		}
		p.press("ctrl+z")
		if got := p.texts("B9", "C9", "B10", "C10"); got != "|||" {
			t.Fatalf("undone they're %q", got)
		}
		p.press("ctrl+y")
		if got := p.texts("B9", "C9", "B10", "C10"); got != "1|2|=B9*2|x" {
			t.Fatalf("done again they're %q", got)
		}
	})
	for name, answer := range map[string]tea.Msg{"answer": tea.ClipboardMsg{Content: "5"}, "no answer": nil, "empty answer": tea.ClipboardMsg{}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := plainPage(sales())
			p.v.OnPaste(func() tea.Cmd { return func() tea.Msg { return answer } }).Go(At("B2"))
			p.draw()
			p.press("alt+c")
			p.v.Go(At("B9"))
			p.draw()
			p.press("ctrl+v")
			want := "12400"
			if name == "answer" {
				want = "5"
			}
			if got := p.texts("B9"); got != want {
				t.Fatalf("it's %q, want %q", got, want)
			}
		})
	}
	t.Run("ctrl+c of one cell", func(t *testing.T) {
		t.Parallel()
		p := plainPage(sales())
		p.press("ctrl+c")
		if len(p.clip) > 0 {
			t.Fatalf("it copied %q", p.clip)
		}
	})
	t.Run("into an edit", func(t *testing.T) {
		t.Parallel()
		p := plainPage(sales())
		p.write("a")
		p.take(tea.PasteMsg{Content: "b\tc"})
		p.press("enter")
		if got := p.texts("A1", "B1"); !strings.HasPrefix(got, "ab") || !strings.HasSuffix(got, "|Q1") {
			t.Fatalf("they're %q", got)
		}
	})
}

func TestFill(t *testing.T) {
	t.Parallel()
	p := plainPage(NewSheet([]string{"1", "=A1*$A$1"}, []string{"2"}, []string{"3", "x"}))
	p.v.Select(Range{At("B1"), At("B3")})
	p.draw()
	p.press("ctrl+d")
	if got := p.texts("B2", "B3"); got != "=A2*$A$1|=A3*$A$1" {
		t.Fatalf("they're %q", got)
	}
	p.v.Go(At("C2"))
	p.draw()
	p.press("ctrl+r")
	if got := p.texts("C2"); got != "=B2*$A$1" {
		t.Fatalf("it's %q", got)
	}
	p.v.Select(Range{At("A1"), At("C3")})
	p.draw()
	p.press("delete")
	if cols, rows := p.v.Sheet().Size(); cols != 0 || rows != 0 {
		t.Fatalf("it's %d by %d", cols, rows)
	}
	p.press("ctrl+z", "ctrl+z", "ctrl+z")
	if got := p.texts("A1", "B1", "B2", "B3", "C2"); got != "1|=A1*$A$1||x|" || p.v.CanUndo() {
		t.Fatalf("undone they're %q", got)
	}
}

// TestHandlers sets functions in place of the messages.
func TestHandlers(t *testing.T) {
	t.Parallel()
	p := plainPage(sales())
	var moves, changes int
	p.v.OnMove(func(MoveMsg) tea.Cmd { moves++; return nil }).OnChange(func(ChangeMsg) tea.Cmd { changes++; return nil })
	p.press("down", "delete")
	if moves != 1 || changes != 1 || slices.ContainsFunc(p.got, func(m tea.Msg) bool {
		switch m.(type) {
		case MoveMsg, ChangeMsg:
			return true
		}
		return false
	}) {
		t.Fatalf("%d moves and %d changes, and %v", moves, changes, p.got)
	}
}

// TestOwnKeys has a program that routes the keys itself.
func TestOwnKeys(t *testing.T) {
	t.Parallel()
	v := New(sales())
	r := bloom.New()
	r.Render(80, 20, v)
	for _, k := range []tea.KeyPressMsg{{Code: tea.KeyDown}, {Code: '4', Text: "4"}, {Code: '2', Text: "2"}, {Code: tea.KeyEnter}} {
		if _, ok := v.HandleKey(k, r.Frame()); !ok {
			t.Fatalf("%v wasn't used", k)
		}
		r.Render(80, 20, v)
	}
	if got := v.Sheet().Text(At("A2")); got != "42" {
		t.Fatalf("it's %q", got)
	}
	v.Blur()
	if _, ok := v.HandleKey(tea.KeyPressMsg{Code: tea.KeyDown}, r.Frame()); ok {
		t.Fatal("a key was used without focus")
	}
}

func TestStatus(t *testing.T) {
	t.Parallel()
	p := plainPage(sales())
	p.v.Select(Range{At("B2"), At("B3")})
	p.has(t, "B2:B3  Σ 22200  avg 11100  2 cells")
	p.v.Select(Range{At("A2"), At("A3")})
	p.has(t, "A2:A3  2 cells")
	p.hasNot(t, "Σ")
	p.v.Go(At("C8"))
	p.has(t, "C8: divides by zero")
	p.v.Sheet().Set(At("B6"), "1")
	p.v.Select(Range{At("B2"), At("B2")}).Sheet().Set(At("B2"), "3")
	p.v.Select(Range{At("B2"), At("B3")})
	p.has(t, "Σ 9803")
	p.v.Sheet().Set(At("B2"), "4")
	p.has(t, "Σ 9804")
}

// TestCut checks that a number never loses digits, and that the whole value is in a tooltip.
func TestCut(t *testing.T) {
	t.Parallel()
	p := plainPage(NewSheet([]string{"1234567", "a long text to cut"}))
	p.v.Width(0, 4).Width(1, 6)
	p.has(t, "│    … │ a lon… │")
	p.hasNot(t, "1234567 │")
	x, y := p.cell("B1")
	p.mouse(tea.MouseMotionMsg{X: x, Y: y})
	if got := p.v.tip(); got != "a long text to cut" {
		t.Fatalf("the tooltip is %q", got)
	}
}

// TestSizes draws in all sizes there are, and presses everywhere.
func TestSizes(t *testing.T) {
	t.Parallel()
	tm := terminals()["nocolor"]
	for look := Ruled; look <= Borderless; look++ {
		for w := 1; w <= 64; w += 3 {
			t.Run(fmt.Sprintf("%d/%d", look, w), func(t *testing.T) {
				t.Parallel()
				for h := 1; h <= 16; h++ {
					p := newPage(tm, w, h, sales())
					p.v.Title("sales").Info("one").Look(look).Boxed(w%2 == 0).Freeze(w%4, h%3).Select(Range{At("B2"), At("E7")})
					for range 2 {
						lines := strings.Split(p.draw(), "\n")
						if len(lines) > h {
							t.Fatalf("%d by %d has %d lines", w, h, len(lines))
						}
						for _, l := range lines {
							if got := ansi.StringWidth(l); got > w {
								t.Fatalf("%d by %d has a line of %d", w, h, got)
							}
						}
						p.drag(w/2, h/2, w-1, h-1)
						p.press("pgdown", "end")
						p.write("=SUM(")
						p.press("up", "left")
					}
				}
			})
		}
	}
}

// TestUnlimited measures the view in a scroll, where it's as large as its cells.
func TestUnlimited(t *testing.T) {
	t.Parallel()
	v := New(sales()).Size(8, 30)
	out := bloom.New().Render(120, 50, bloom.Scroll(v, 0))
	if s := ansi.Strip(out); !strings.Contains(s, "30 │") || strings.Contains(s, "31 │") {
		t.Fatalf("it's\n%s", s)
	}
}

func TestSetSheet(t *testing.T) {
	t.Parallel()
	p := plainPage(sales())
	p.press("down", "delete", "ctrl+down", "enter")
	p.v.SetSheet(NewSheet([]string{"other"}))
	p.has(t, "other")
	p.hasNot(t, "South")
	p.at(t, "A1")
	if p.v.Editing() || p.v.CanUndo() {
		t.Fatal("it has something of the other sheet")
	}
}

func TestTone(t *testing.T) {
	t.Parallel()
	p := newPage(terminals()["16"], 80, 24, NewSheet([]string{"5", "500"}))
	plain := p.draw()
	p.v.Tone(func(_ Ref, v Value) style.Tone {
		if v.Number > 100 {
			return style.Warning
		}
		return style.Neutral
	})
	if toned := p.draw(); toned == plain || ansi.Strip(toned) != ansi.Strip(plain) {
		t.Fatalf("it's\n%s", toned)
	}
}

// TestLayoutIsPure draws twice, which has to come to the same.
func TestLayoutIsPure(t *testing.T) {
	t.Parallel()
	p := plainPage(sales())
	p.v.Freeze(1, 1).Go(At("K40"))
	if a, b := p.draw(), p.draw(); a != b {
		t.Fatalf("it's first\n%s\nand then\n%s", a, b)
	}
	if got := p.v.Selection().String(); got != "K40" {
		t.Fatalf("%s is selected", got)
	}
}

// TestBlurWithoutFocus blurs a view that keeps its own focus while a cell is edited.
func TestBlurWithoutFocus(t *testing.T) {
	t.Parallel()
	p := plainPage(sales())
	p.v.FocusFrom(nil)
	p.draw()
	p.write("a")
	p.v.Blur()
	p.draw()
	p.write("zzz")
	if got := p.v.edit.in.Value(); got != "a" {
		t.Fatalf("it's %q", got)
	}
	p.run(p.v.Focus())
	p.draw()
	p.write("b")
	p.press("enter")
	if got := p.texts("A1"); got != "ab" {
		t.Fatalf("it's %q", got)
	}
}

// TestPressFocuses presses parts of a blurred view that keeps its own focus.
func TestPressFocuses(t *testing.T) {
	t.Parallel()
	for name, press := range map[string]func(p *page){
		"cell":           func(p *page) { p.mouse(clickAt(p, "C3")...) },
		"bar":            func(p *page) { p.click(t, "fx") },
		"bar, read only": func(p *page) { p.v.ReadOnly(true); p.click(t, "fx") },
	} {
		p := plainPage(sales())
		p.v.FocusFrom(nil).Blur()
		p.draw()
		press(p)
		if !p.v.Focused() {
			t.Errorf("the %s doesn't focus it", name)
		}
	}
}

// TestEditLines opens a cell that has more than one line, and leaves it as it was.
func TestEditLines(t *testing.T) {
	t.Parallel()
	p := plainPage(NewSheet([]string{"one\ntwo\tx", "2"}))
	p.press("enter", "enter")
	if got := p.texts("A1"); got != "one\ntwo\tx" {
		t.Fatalf("it's %q", got)
	}
	// An edit ends a selection, which the program hears about.
	p.v.Select(Range{At("A1"), At("B1")})
	p.draw()
	p.got = nil
	p.press("enter")
	if m := last[MoveMsg](t, p); m.Selection != (Range{At("B1"), At("B1")}) {
		t.Fatalf("sent %v", m)
	}
}

// TestPointElsewhere picks a cell, moves the caret, and picks another there.
func TestPointElsewhere(t *testing.T) {
	t.Parallel()
	p := plainPage(sales())
	p.v.Go(At("B9"))
	p.draw()
	p.write("=+")
	p.mouse(clickAt(p, "C3")...)
	p.press("home", "right")
	p.mouse(clickAt(p, "D4")...)
	p.press("enter")
	if got := p.texts("B9"); got != "=D4+C3" {
		t.Fatalf("it's %q", got)
	}
}

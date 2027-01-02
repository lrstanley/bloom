// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package table

import (
	"regexp"
	"strconv"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	tea "charm.land/bubbletea/v2"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel"
	"getsteep.dev/steep/reel/vt"
)

// term is a program around a table, for steep to drive through a terminal.
// Its Root routes the keys and the mouse. A status line under the table
// shows where the cursor is, which column the rows are sorted by, and what
// the table last sent.
type term struct {
	ui    *bloom.Root
	focus bloom.Focus
	table *Model[*svc]
	w, h  int
	last  string
}

func (a *term) Init() tea.Cmd { return nil }

func (a *term) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := a.ui.Update(msg)
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.w, a.h = msg.Width, msg.Height
	case ActivateMsg[*svc]:
		a.last = "activated " + msg.Key
	case EditMsg[*svc]:
		a.last = "edited " + msg.Key + "=" + msg.Value
		msg.Row.Owner = msg.Value
	}
	return a, cmd
}

func (a *term) View() tea.View {
	last := "-"
	if a.last != "" {
		last = a.last
	}
	c, desc := a.table.Sorted()
	status := bloom.Text("on " + cursorKey(a.table) + ":" + strconv.Itoa(a.table.CursorColumn()) +
		" | by " + strconv.Itoa(c) + map[bool]string{true: "v", false: "^"}[desc] +
		" | w " + strconv.Itoa(a.table.Width(0)) + " | " + last)
	return a.ui.ViewSize(a.w, a.h, bloom.Column(bloom.Fill(a.table), bloom.Fixed(1, status)))
}

// drive runs m in a terminal w cells wide, with h lines for the table and
// one more for the status line. The table has the model's focus. The program
// quits when the test ends.
func drive(t *testing.T, m *Model[*svc], w, h int, opts ...bloom.Option) *steep.Harness {
	t.Helper()
	a := &term{table: m}
	a.ui = bloom.New(append(opts, bloom.WithFocus(&a.focus))...)
	m.SetID("table").FocusFrom(&a.focus).Focus()
	hs := steep.NewHarness(t, a, steep.WithWindowSize(w, h+1), steep.WithTimeout(5*time.Second))
	t.Cleanup(func() { hs.QuitProgram() })
	return hs
}

// stillClock stops the clock that tells a double click from two clicks, so that two
// clicks are a double click on a slow machine too.
func stillClock() bloom.Option {
	return bloom.WithClock(func() time.Time { return time.Unix(0, 0) })
}

func TestMouseSort(t *testing.T) {
	t.Parallel()

	// Clicks on a title sort by its column, reverse the order, then restore the
	// order given.
	h := drive(t, newTable(), 60, 8)
	h.Wait("by -1^")
	h.Locate(reel.Contains("CPU")).LeftClick()
	h.Wait("by 4^").Wait("CPU ▲")
	h.Locate(reel.Contains("CPU")).LeftClick()
	h.Wait("by 4v").Wait("CPU ▼")
	h.Locate(reel.Contains("CPU")).LeftClick()
	h.Wait("by -1^").WaitNot("▼")

	// OWNER has no comparison, so a click on it doesn't sort.
	h.Locate(reel.Contains("OWNER")).LeftClick()
	h.WaitSettle().Wait("by -1^")
}

func TestMouseResize(t *testing.T) {
	t.Parallel()

	// The NAME column's edge is in the padding after its title. Dragging it
	// sets the column's width, and a double click returns the column to the
	// width of its values.
	h := drive(t, newTable(), 60, 8, stillClock())
	h.Wait("w 0 |")
	name := h.Locate(reel.Contains("NAME"))
	edge := name.Offset(len("billing-worker"), 0) // past the widest name
	edge.Hover()
	h.Locate(reel.Matches(regexp.MustCompile(`NAME {10}┃`))) // the handle shows where the edge is
	edge.LeftDrag(edge.Offset(-4, 0))
	h.Wait("w 10 |").Wait("billing-w…")
	edge = edge.Offset(-4, 0)
	edge.LeftClick()
	edge.LeftClick()
	h.Wait("w 0 |").Wait("billing-worker")
}

func TestMouseCells(t *testing.T) {
	t.Parallel()

	// With a cell cursor, a click moves the cursor to the cell. A double click
	// on a cell that can be edited edits it, and enter commits the value typed.
	h := drive(t, newTable().Cursor(CursorCell), 60, 8, stillClock())
	h.Wait("on api-gateway:0")
	h.Locate(reel.Nth(2, reel.Contains("eu-west"))).LeftClick()
	h.Wait("on billing-worker:3")
	joel := h.Locate(reel.Contains("joel"))
	joel.LeftClick()
	joel.LeftClick()
	h.Wait("on auth-service:2")
	h.Key("ctrl+u").Type("ana").Key("enter")
	h.Wait("edited auth-service=ana").Wait("ana")

	// A double click on any other cell activates the row.
	gw := h.Locate(reel.Contains("api-gateway"))
	gw.LeftClick()
	gw.LeftClick()
	h.Wait("activated api-gateway")
}

func TestMouseScrollColumns(t *testing.T) {
	t.Parallel()

	// When the table is too narrow for every column, the name stays pinned. The
	// other columns scroll with the wheel sideways, or with a click on a mark.
	h := drive(t, newTable(), 26, 8)
	h.Wait("STATUS").WaitNot("CPU")
	h.Locate(reel.Contains("joel")).Wheel(vt.MouseWheelRight)
	h.Wait("◂").WaitNot("STATUS")
	h.Locate(reel.Contains("◂")).LeftClick()
	h.Wait("STATUS").WaitNot("◂")
	h.Locate(reel.Contains("▸")).LeftClick()
	h.Wait("CPU").Wait("NAME").WaitNot("▸")
}

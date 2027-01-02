// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package editor

import (
	"image"
	"strconv"
	"strings"
	"unicode/utf8"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/input/editor/internal/columns"
	"bloomfx.dev/petals/internal/match"
	"bloomfx.dev/petals/internal/safe"
	"bloomfx.dev/petals/internal/tones"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	// menuWidth is how wide the menu is at most, hoverWidth and hoverRows how large what's
	// said about the text is, and callRows how many rows there are about a call.
	menuWidth, hoverWidth, hoverRows, callRows = 60, 72, 12, 5
	// docWidth is how much room there has to be beside the menu to say what's selected.
	docWidth = 24
)

// Styles is how what an [Editor] adds to its view looks. Get one from [DefaultStyles].
type Styles struct {
	// Mode is the style of the mode's name, by its first letter: Modes has those that
	// differ. Status is that of the rest of the line under the text, and Pending that
	// of the keys pressed so far.
	Mode, Status, Pending lipgloss.Style
	Modes                 map[string]lipgloss.Style
	// Notes are the styles of messages, by tone. Ask is that of a question.
	Notes []lipgloss.Style
	Ask   lipgloss.Style

	// Menu is the box of the completions. Item is a row of it, ItemCurrent the one
	// that's selected, Hit the letters in it that were typed, and Detail what's beside
	// it.
	Menu, Item, ItemCurrent, Hit, Detail lipgloss.Style
	// Hover is the box of what's said about the text, and of how a function is called.
	// Param is the parameter in that which is typed. Problems are the styles of the
	// diagnostics in it, by tone.
	Hover, Param lipgloss.Style
	Problems     []lipgloss.Style
}

// DefaultStyles returns the styles of an editor, for drawing on sc.
func DefaultStyles(sc style.Scope) Styles {
	over := sc.On(style.Overlay)
	badge := func(t style.Tone) lipgloss.Style { return sc.Tone(t, style.Solid, style.Idle).Bold(true) }
	box := over.Box(style.Idle)
	st := Styles{
		Mode: badge(style.Primary), Status: sc.Muted(), Pending: sc.Text(), Ask: sc.ToneText(style.Primary).Bold(true),
		Modes: map[string]lipgloss.Style{"INSERT": badge(style.Success), "REPLACE": badge(style.Danger)},
		Menu:  box, Item: over.Text(), ItemCurrent: over.Row(style.Selected),
		Hit: over.ToneText(style.Primary).Bold(true), Detail: over.Subtle(), Hover: box.Padding(0, 1),
		Param: over.ToneText(style.Primary).Bold(true).Underline(true),
	}
	visual := badge(style.Warning)
	st.Modes["VISUAL"], st.Modes["V-LINE"], st.Modes["V-BLOCK"] = visual, visual, visual
	for _, t := range style.Tones() {
		st.Notes = append(st.Notes, sc.ToneText(t))
		st.Problems = append(st.Problems, over.ToneText(t))
	}
	return st
}

// Layout implements [bloom.Child].
func (e *Editor) Layout(ctx bloom.Context) bloom.Child {
	e.frame = ctx.Frame
	st := e.styles.Ref(ctx)
	e.view.CursorShape(e.keys.State().Cursor).Foot(e.foot(st))
	e.view.OnPoint(nil)
	if !e.noMouse && e.hovers() {
		e.view.OnPoint(e.pointed)
	}
	layers := append(e.menuLayers(st, ctx.WidthMethod()), e.callLayers(st)...)
	if e.hover.open && !e.menuOpen() {
		layers = append(layers, e.hoverLayers(st)...)
	}
	if len(layers) == 0 {
		return e.view
	}
	return bloom.Overlay(e.view, layers...)
}

// hoverLayers returns what's said about a part of the text.
func (e *Editor) hoverLayers(st *Styles) []bloom.LayerNode {
	h := &e.hover
	at, ok := e.cell(caretAt(h.at))
	if !ok {
		return nil
	}
	var kids []bloom.Child
	for _, d := range h.problems {
		look := lipgloss.NewStyle()
		if int(d.Tone) < len(st.Problems) {
			look = st.Problems[d.Tone]
		}
		from := safe.Line(strings.TrimSpace(d.Source + " " + d.Code))
		if from != "" {
			from = "  " + st.Detail.Render(from)
		}
		kids = append(kids, bloom.Row(
			bloom.Auto(bloom.Text(tones.Glyph(d.Tone)).Style(look).NoWrap()),
			bloom.Fill(bloom.Text(look.Render(safe.Lines(d.Message))+from)),
		).Gap(1))
	}
	if h.text != "" {
		if len(kids) > 0 {
			kids = append(kids, bloom.Fixed(1, bloom.Text("")))
		}
		kids = append(kids, bloom.Text(e.prose(h.text)))
	}
	box, text := e.ID().Sub("hover"), e.ID().Sub("hover-text")
	return []bloom.LayerNode{
		bloom.Layer(bloom.Box(st.Hover, bloom.Scroll(bloom.Box(lipgloss.NewStyle(), bloom.Column(kids...)).ID(text), h.scroll).ID(box))).
			AnchorTo(e.view.TextID(), bloom.Top).AnchorIn(at).Max(hoverWidth, hoverRows+2).Float().
			On(on.Hover(func(over bool) tea.Cmd {
				switch {
				case over:
					return e.point(place{box: true})
				case e.pointer.box:
					return e.point(place{})
				}
				return nil
			}), on.Scroll(func(_, dy int) tea.Cmd {
				all, _ := e.frame().Rect(text)
				seen, _ := e.frame().Rect(box)
				h.scroll = max(min(h.scroll+dy, all.Dy()-seen.Dy()), 0)
				return nil
			})),
	}
}

// callLayers returns how the function is called whose arguments the caret is in.
func (e *Editor) callLayers(st *Styles) []bloom.LayerNode {
	c := &e.call
	if !c.open {
		return nil
	}
	p := e.sel.Head
	if c.at.Line == p.Line { // it stays where it opened
		p = c.at
	}
	at, ok := e.cell(caretAt(p))
	if !ok {
		return nil
	}
	sig := &c.All[c.Active]
	label := safe.Line(sig.Label)
	tokens, _ := e.lang.Line(0, label, nil)
	param, ok := c.param()
	if !ok || label != sig.Label {
		param = Param{}
	}
	label = e.paint(label, tokens, param.From, param.To, st.Param)
	if n := len(c.All); n > 1 {
		label = st.Detail.Render(strconv.Itoa(c.Active+1)+"/"+strconv.Itoa(n)) + " " + label
	}
	kids := []bloom.Child{bloom.Text(label)}
	anchor := e.view.TextID()
	where, _ := e.frame().Rect(anchor)
	const least = 3 // rows of a box with one line
	tight := where.Min.Y+at.Min.Y < least
	if doc := c.about(); doc != "" && !tight {
		kids = append(kids, bloom.Text(e.prose(doc)))
	}
	n := bloom.Layer(bloom.Box(st.Hover, bloom.Column(kids...))).ID(e.ID().Sub("call")).Max(hoverWidth, callRows+2).Float()
	if tight && e.menuOpen() { // under the menu, since it would be there too
		return []bloom.LayerNode{n.AnchorTo(e.ID().Sub("menu"), bloom.Bottom)}
	}
	return []bloom.LayerNode{n.AnchorTo(anchor, bloom.Top).AnchorIn(at)}
}

// cell returns where the caret of sel is in the text's viewport.
func (e *Editor) cell(sel bloom.Range) (image.Rectangle, bool) {
	vp, ok := e.viewport()
	if !ok {
		return image.Rectangle{}, false
	}
	at, ok := vp.CaretCell(sel)
	return image.Rectangle{Min: at, Max: at.Add(image.Pt(1, 1))}, ok
}

// foot returns what goes on the line under the text.
func (e *Editor) foot(st *Styles) (start, end bloom.Child) {
	text := func(s string, look lipgloss.Style) bloom.TextNode { return bloom.Text(s).Style(look) }
	if e.ask.open {
		label := e.ask.label
		if r, _ := utf8.DecodeLastRuneInString(label); wordy(r) {
			label += " "
		}
		// The space keeps it off the border that it can be on.
		return bloom.Row(bloom.Auto(text(" "+label, st.Ask).NoWrap()), bloom.Fill(e.ask.in), bloom.Fixed(1, text(" ", st.Ask))), nil
	}
	state := e.keys.State()
	var parts []bloom.Child
	if state.Mode != "" && e.status {
		look, ok := st.Modes[state.Mode]
		if !ok {
			look = st.Mode
		}
		parts = append(parts, bloom.Auto(text(" "+state.Mode+" ", look).NoWrap()))
	}
	if n := e.note; n.text != "" {
		line, _, _ := strings.Cut(n.text, "\n")
		look := st.Status
		if int(n.tone) < len(st.Notes) {
			look = st.Notes[n.tone]
		}
		parts = append(parts, bloom.Auto(text(safe.Line(line), look).Truncate()))
	}
	if len(parts) > 0 {
		start = bloom.Row(parts...).Gap(1)
	}
	if !e.status {
		return start, nil
	}
	parts = nil
	if state.Pending != "" {
		parts = append(parts, bloom.Auto(text(state.Pending, st.Pending).NoWrap()))
	}
	var counts [2]int
	for _, p := range e.view.Problems() {
		switch p.Tone { //nolint:exhaustive // The others aren't counted.
		case style.Danger:
			counts[0]++
		case style.Warning:
			counts[1]++
		}
	}
	for i, t := range [...]style.Tone{style.Danger, style.Warning} {
		if counts[i] > 0 {
			parts = append(parts, bloom.Auto(text(tones.Glyph(t)+" "+strconv.Itoa(counts[i]), st.Notes[t]).NoWrap()))
		}
	}
	cols := columns.Of(e.view, e.frame())
	at := strconv.Itoa(e.sel.Head.Line+1) + ":" + strconv.Itoa(cols.Column(e.sel.Head)+1)
	parts = append(parts, bloom.Auto(text(at, st.Status).NoWrap()))
	return start, bloom.Row(parts...).Gap(2)
}

// menuLayers returns the menu of completions and what's said about the one selected.
func (e *Editor) menuLayers(st *Styles, method ansi.Method) []bloom.LayerNode {
	if !e.menuOpen() {
		return nil
	}
	at, ok := e.cell(caretAt(e.complete.from))
	if !ok {
		return nil
	}
	c := &e.complete
	rows := min(len(c.shown), menuRows)
	first := min(max(c.at-rows/2, 0), len(c.shown)-rows)
	name, detail := 0, 0
	for _, i := range c.shown[first : first+rows] {
		name = max(name, method.StringWidth(safe.Line(c.items[i].Label)))
		detail = max(detail, method.StringWidth(safe.Line(c.items[i].Detail)))
	}
	kids := make([]bloom.Child, 0, rows)
	for k := first; k < first+rows; k++ {
		item := &c.items[c.shown[k]]
		look := st.Item
		if k == c.at {
			look = st.ItemCurrent
		}
		label := look
		if code := e.view.CodeStyle(item.Kind); style.HasColor(code.GetForeground()) && k != c.at {
			label = label.Foreground(code.GetForeground())
		}
		s := safe.Line(item.Label)
		if s == item.Label {
			s = match.Highlight(s, c.hits[k], label, st.Hit.Inherit(label))
		} else {
			s = label.Render(s)
		}
		row := bloom.Row(
			bloom.Fixed(name, bloom.Text(s).Truncate()),
			bloom.Auto(bloom.Text(safe.Line(item.Detail)).Style(style.Onto(st.Detail, look)).Truncate()).Collapsible(1),
		).Gap(1)
		kids = append(kids, bloom.Fixed(1, bloom.Box(look.Padding(0, 1), row).On(on.Down(func() tea.Cmd { return e.accept(k) }))))
	}
	w := name + 2
	if detail > 0 {
		w += detail + 1
	}
	frame := st.Menu.GetHorizontalFrameSize()
	menu := e.ID().Sub("menu")
	out := []bloom.LayerNode{
		bloom.Layer(bloom.Box(st.Menu, bloom.Column(kids...))).ID(menu).
			AnchorTo(e.view.TextID(), bloom.Bottom).AnchorIn(at).Size(min(w, menuWidth)+frame, 0).Float().
			On(on.Scroll(func(_, dy int) tea.Cmd {
				c.at = min(max(c.at+dy, 0), len(c.shown)-1)
				return nil
			}), on.ClickOutside(func() tea.Cmd { e.dismiss(); return nil })),
	}
	vp, _ := e.viewport()
	room := vp.Width - min(w, menuWidth) - frame
	if doc := strings.TrimSpace(c.items[c.shown[c.at]].Doc); doc != "" && room >= docWidth {
		out = append(out, bloom.Layer(bloom.Box(st.Hover, bloom.Text(e.prose(doc)))).
			AnchorTo(menu, bloom.Right).Max(hoverWidth/2, hoverRows+2).Float())
	}
	return out
}

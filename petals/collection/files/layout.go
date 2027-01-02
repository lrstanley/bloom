// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package files

import (
	"path"
	"strconv"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/petals/collection/tree"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/drawfocus"
	"bloomfx.dev/petals/walk"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	// previewWidth and parentWidth are how wide the browser is, at least, for
	// the preview and the parent to show.
	previewWidth, parentWidth = 50, 84
	// headerHeight and statusHeight are how tall it is, at least, for the line
	// above the panes and the one under them to show.
	headerHeight, statusHeight = 5, 7
)

// Layout implements [bloom.Child]. It lays out the breadcrumbs, the panes that
// there's room for, and a line about what's marked and under the cursor.
func (m *Model) Layout(ctx bloom.Context) bloom.Child {
	st := m.styles.Ref(ctx)
	m.drawn, m.frame = st, ctx.Frame

	frame := st.Frame
	if drawfocus.Shown(ctx, m.Focused(), m.focus) {
		frame = st.FrameFocused
	}
	w := ctx.Width() - frame.GetHorizontalFrameSize()
	h := ctx.Height() - frame.GetVerticalFrameSize()

	body := m.body(ctx, st, w)
	parts := make([]bloom.Child, 0, 3)
	if h >= headerHeight {
		parts = append(parts, bloom.Fixed(1, m.header(st, w, ctx.WidthMethod())))
	} else {
		body = m.menu.Attach(body) // there's no "★" for it to open under
	}
	parts = append(parts, bloom.Fill(body))
	if h >= statusHeight {
		parts = append(parts, bloom.Fixed(1, bloom.Row(bloom.Fixed(1, nil), bloom.Fill(m.status(st, ctx.WidthMethod())), bloom.Fixed(1, nil))))
	}

	node := bloom.Box(frame, bloom.Column(parts...)).ID(m.id)
	switch {
	case m.focus != nil:
		return node.Keys(m.handlers()...).Focusable()
	case m.focused:
		return node.Keys(m.handlers()...)
	}
	return node
}

// body returns the panes, in w cells.
func (m *Model) body(ctx bloom.Context, st *Styles, w int) bloom.Child {
	if m.jump != nil {
		return m.jump
	}
	divider := bloom.Fixed(ctx.WidthMethod().StringWidth(st.Divider), bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		return bloom.Text(strings.TrimSuffix(strings.Repeat(st.Divider+"\n", max(ctx.Height(), 1)), "\n")).Style(st.DividerStyle).NoWrap()
	}))
	preview := m.look != Single && !m.noPreview && w >= previewWidth
	parent := m.look == Miller && w >= parentWidth
	panes := make([]bloom.Child, 0, 5)
	if parent {
		panes = append(panes, bloom.Fixed(w*22/100, m.parent), divider)
	}
	switch {
	case !preview:
		panes = append(panes, bloom.Fill(m.rows))
	case parent:
		panes = append(panes, bloom.Fixed(w*36/100, m.rows))
	default:
		panes = append(panes, bloom.Fixed(w*45/100, m.rows))
	}
	if preview {
		panes = append(panes, divider, bloom.Fill(bloom.Box(lipgloss.NewStyle(), m.pane(ctx, st)).ID(m.paneID())))
	}
	return bloom.Row(panes...)
}

// row draws a row of the current directory. A directory is in bold, as a branch
// is, and says how many are marked inside it.
func (m *Model) row(r tree.Row) bloom.Child {
	if e, ok := m.shown[r.Key]; ok && e.IsDir() && !r.Item.Disabled {
		r.Branch, r.Inside = true, m.inside[r.Key]
	}
	return m.rows.Content(r)
}

// pane returns the preview of what's under the cursor.
func (m *Model) pane(ctx bloom.Context, st *Styles) bloom.Child {
	p := &m.pv
	switch {
	case !p.on:
		return nil
	case p.entry.Err != "":
		return m.note(st, "Can't be opened: "+p.entry.Err, "")
	case p.entry.IsDir():
		return m.child
	case p.hidden:
		hint := ""
		if b := m.keys.Get().ShowContents; b.Enabled() {
			hint = b.HelpKey() + " shows it"
		}
		return m.note(st, "This file may hold secrets", hint)
	case p.slow:
		return m.note(st, "Reading…", "")
	case p.buf != nil:
		view := bloom.Row(
			bloom.Fill(bloom.Viewport(p.buf).ID(m.textID()).At(p.pos).Style(st.Text).LineNumbers(st.LineNumber).
				Selectable().OnScroll(m.scrolled)),
			bloom.Fixed(1, bloom.ScrollbarOf(m.textID()).Style(st.Rows.Rows.Scrollbar).
				HoverStyle(st.Rows.Rows.ScrollbarHover).OnScroll(func(at int) tea.Cmd {
				m.pv.pos = bloom.ViewportPos{Line: at, X: m.pv.pos.X}
				return nil
			})),
		)
		return m.under(st, view, p.note)
	case p.img != nil && (p.img.CanDraw(ctx) || p.note == ""):
		return m.under(st, p.img, p.note)
	case p.note != "":
		return m.note(st, p.note, "")
	}
	return nil
}

func (m *Model) scrolled(pos bloom.ViewportPos) tea.Cmd { m.pv.pos = pos; return nil }

// under returns c with note on a line under it.
func (m *Model) under(st *Styles, c bloom.Child, note string) bloom.Child {
	if note == "" {
		return c
	}
	return bloom.Column(bloom.Fill(c), bloom.Fixed(1, bloom.Text(" "+note).Style(st.Note).Truncate()))
}

// note returns text in the middle of the pane, with hint under it.
func (m *Model) note(st *Styles, text, hint string) bloom.Child {
	lines := []bloom.Child{bloom.Auto(bloom.Text(text).Style(st.Note.Align(lipgloss.Center)))}
	if hint != "" {
		lines = append(lines, bloom.Auto(bloom.Text(hint).Style(st.Hint.Align(lipgloss.Center))))
	}
	return bloom.Centered(bloom.Column(lines...))
}

// toggle is a kind of files that the user can show or hide.
type toggle struct {
	skip walk.Skip
	name string
	key  key.Binding
}

func (m *Model) toggles() []toggle {
	k := m.keys.Get()
	return []toggle{
		{walk.Hidden, "hidden", k.Hidden},
		{walk.Ignored, "ignored", k.Ignored},
		{generated, "generated", k.Generated},
	}
}

// header returns the breadcrumbs, and as many of the chips as two thirds of w
// cells have room for.
func (m *Model) header(st *Styles, w int, method ansi.Method) bloom.Child {
	k := m.keys.Get()
	row := []bloom.Child{bloom.Fill(m.crumbs)}
	room := w * 2 / 3
	anchored := false
	add := func(label string, lit bool, press func() tea.Cmd) {
		cw := method.StringWidth(label) + 2
		if room -= cw; room < 0 {
			return
		}
		text := bloom.Text(label).Style(st.Chip).NoWrap()
		if lit {
			text = text.Style(st.ChipOn)
		}
		if press != nil {
			text = text.HoverStyle(st.ChipHover).On(on.Click(press))
		}
		var out bloom.Child = text
		if !anchored { // the menu opens under the first chip
			anchored = true
			out = m.menu.Attach(out)
		}
		row = append(row, bloom.Fixed(cw-1, out), bloom.Fixed(1, nil))
	}

	if b := k.Bookmarks; b.Enabled() {
		add("★ bookmarks", m.bookmarked() >= 0, m.openBookmarks)
	}
	if b := k.Jump; b.Enabled() {
		add(b.HelpKey()+" jump", m.jump != nil, m.Jump)
	}
	if len(m.globs) > 0 {
		add(strings.Join(m.globs, " "), true, nil)
	}
	for _, t := range m.toggles() {
		if !t.key.Enabled() {
			continue
		}
		state, shows := "off", !m.skip.Has(t.skip)
		if shows {
			state = "on"
		}
		add(t.key.HelpKey()+" "+t.name+" "+state, shows == usual.Has(t.skip), func() tea.Cmd { return m.toggle(t.skip) })
	}
	if !anchored {
		return m.menu.Attach(bloom.Row(row...))
	}
	return bloom.Row(row...)
}

// status returns the line under the panes.
func (m *Model) status(st *Styles, method ansi.Method) bloom.Child {
	if m.jump != nil {
		if m.jump.Len() < m.most {
			return nil // the finder says how many there are
		}
		return bloom.Text("There are more paths than it can list").Style(st.Status).Truncate()
	}
	var parts []bloom.Child
	if n := len(m.marks); n > 0 {
		text := strconv.Itoa(n) + " selected"
		if m.size > 0 {
			text += " · " + feedback.Bytes(float64(m.size))
		}
		parts = append(parts, bloom.Fixed(method.StringWidth(text)+2, bloom.Text(text).Style(st.Marked).NoWrap()))
	}
	if l := m.dirs[m.dir]; l != nil && l.err != "" && len(l.entries) > 0 {
		text := "not all of it could be read: " + l.err
		parts = append(parts, bloom.Auto(bloom.Text(text+"  ").Style(st.Problem).Truncate()))
	}
	if e, ok := m.Cursor(); ok {
		parts = append(parts, bloom.Fill(bloom.Text(facts(&e)).Style(st.Status).Truncate()))
	}
	return bloom.Row(parts...)
}

// facts returns what's known of e, in a line.
func facts(e *Entry) string {
	out := []string{e.Label()}
	if e.Mode.IsRegular() {
		out = append(out, feedback.Bytes(float64(e.Size)))
	}
	if !e.ModTime.IsZero() {
		out = append(out, e.ModTime.Format("2006-01-02 15:04"))
	}
	if e.Err == "" {
		out = append(out, e.Mode.String())
	}
	if ext := strings.TrimPrefix(path.Ext(e.Name), "."); e.Mode.IsRegular() && ext != "" && !e.Hidden() {
		out = append(out, Clean(ext))
	}
	if e.Link != "" {
		out = append(out, "→ "+Clean(e.Link))
	}
	return strings.Join(out, " · ")
}

// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input

import (
	"strconv"
	"strings"
	"time"

	"bloomfx.dev/petals/internal/drawfocus"
	"bloomfx.dev/petals/internal/fit"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Layout implements [bloom.Child]. It lays out the field, the label before
// it or on its top edge, and the strength meter and the error under it.
//
// Layout doesn't change the input. Only the handlers it makes do, when they
// run. While the value is hidden, it isn't in the layout at all, so nothing
// that reads the frame can find it. Revealed, it's a viewport of one line, as
// in a [Text].
func (m *Secret) Layout(ctx bloom.Context) bloom.Child {
	st := m.styles.Ref(ctx)
	focused := drawfocus.Shown(ctx, m.Focused(), m.focus)
	revealed := focused && m.Revealed()
	box, ink, label := st.State(focused, m.ShowsErr(), m.disabled)
	km := m.km()
	d := lineDrawing{
		box: box, ink: ink, label: label, method: ctx.WidthMethod(),
		text:     m.text(st, ink, focused, revealed),
		parts:    m.parts(st, km, focused, revealed),
		clear:    func() tea.Cmd { m.clicked(); return m.clear(ctx.Frame) },
		handlers: func() []key.Handler { return m.handlers(ctx.Frame) },
	}
	if !m.disabled && m.focus == nil {
		d.mouse = []on.Handler{on.Click(func() tea.Cmd { m.clicked(); return nil })}
	}
	if m.rate != nil {
		d.below = m.meter(st)
	}
	return m.draw(&st.Styles, d)
}

// parts returns what goes after the value: how to paste into an empty
// paste-only field, what the field has to say, the time left until the value
// is hidden, and the buttons.
func (m *Secret) parts(st *SecretStyles, km *SecretKeyMap, focused, revealed bool) []linePart {
	if m.disabled {
		return nil
	}
	var out []linePart
	if m.pasteOnly && focused && m.ed.Empty() && st.AcceptHint && km.Edit.Paste.Enabled() {
		out = append(out, linePart{
			text:    " " + st.Hint.Binding(km.Edit.Paste) + " " + km.Edit.Paste.Label,
			onClick: func() tea.Cmd { m.clicked(); return m.ed.Paste() }, priority: 1,
		})
	}
	if m.note != noteNone && m.now().Before(m.noteUntil) {
		p := linePart{style: st.Done, priority: 4}
		switch m.note {
		case noteCopied:
			p.text = st.Copied
		case notePasted:
			p.text = st.Pasted
		case noteRefused:
			p.text, p.style = st.Refused, st.RefusedStyle
		case noteNone:
		}
		p.text = "  " + p.text
		out = append(out, p)
	}
	if revealed && m.revealFor > 0 {
		if left := m.until.Sub(m.now()); left <= countdownFrom {
			s := int((left + time.Second - 1) / time.Second)
			out = append(out, linePart{text: "  " + st.Countdown + strconv.Itoa(s) + "s", style: st.CountdownStyle, priority: 2})
		}
	}
	button := func(text string, sty lipgloss.Style, priority int, fn func() tea.Cmd) {
		out = append(out, linePart{
			text: "  " + text, style: sty, hover: &st.ButtonHover, priority: priority,
			onClick: func() tea.Cmd { m.clicked(); return fn() },
		})
	}
	if m.copyable && km.Copy.Enabled() && !m.ed.Empty() {
		button(st.Copy, st.Button, 3, m.Copy)
	}
	switch {
	case !m.revealable || !km.Reveal.Enabled():
	case revealed:
		button(st.Hide, st.ButtonHide, 5, func() tea.Cmd { m.Hide(); return nil })
	default:
		button(st.Show, st.Button, 5, m.Reveal)
	}
	return out
}

// text returns the value in a viewport if it's revealed, and otherwise the
// mask. While the value is empty, it returns the placeholder. The caret is
// always after the mask, wherever it is in the value.
func (m *Secret) text(st *SecretStyles, ink lipgloss.Style, focused, revealed bool) bloom.Child {
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		w, method := ctx.Width(), ctx.WidthMethod()
		if revealed && !m.ed.Empty() {
			return m.viewport(st.Cursor, ink, m.scrolled(w, method), focused, m.extend)
		}
		var s string
		cur := st.Cursor
		sty := st.Mask
		switch {
		case m.ed.Empty():
			s, sty = fit.Clip(m.placeholder, w, "…", method), st.Placeholder
		default:
			var grows bool
			s, grows = m.masked(w-1, focused, method)
			cur.X = method.StringWidth(s)
			if !grows && m.now().Before(m.editedUntil) {
				sty = st.MaskEdited
			}
		}
		if s == "" || cur.X > 0 {
			s += " " // for the cursor
		}
		t := bloom.Text(s).Style(style.Onto(sty, ink)).NoWrap()
		if focused {
			t = t.Cursor(&cur)
		}
		return t
	})
}

// masked returns the mask in at most w cells, and whether it changes with each
// character that's typed or deleted. It does once the user edits the value,
// and has room for another one.
func (m *Secret) masked(w int, focused bool, method ansi.Method) (s string, grows bool) {
	// A paste-only value comes in one piece, so there's no typing to show.
	if m.fixedMask || m.pasteOnly || !focused || m.editState() != editNew {
		return fit.Clip(m.mask, w, "", method), false
	}
	dot, _ := ansi.FirstGraphemeCluster(m.mask, ansi.GraphemeWidth)
	if strings.ReplaceAll(m.mask, dot, "") != "" {
		dot = secretDot // the mask is a text, as SecretLabel is
	}
	s = fit.Clip(strings.Repeat(dot, min(m.ed.Count(), max(w, 0))), w, "", method)
	return s, method.StringWidth(s) < w
}

// meter returns the strength meter. While the value is empty, all its steps
// are too, so that nothing under it moves once something is typed.
func (m *Secret) meter(st *SecretStyles) bloom.Child {
	steps := len(st.Strengths)
	if m.ed.Empty() {
		return bloom.Text(strings.Repeat(st.MeterEmpty, steps)).Style(st.MeterEmptyStyle).NoWrap()
	}
	s := min(m.strength, VeryStrong)
	full, sty := int(s)+1, st.Strengths[s]
	return bloom.Row(
		bloom.Auto(bloom.Text(strings.Repeat(st.MeterFull, full)).Style(sty).NoWrap()),
		bloom.Auto(bloom.Text(strings.Repeat(st.MeterEmpty, steps-full)).Style(st.MeterEmptyStyle).NoWrap()),
		bloom.Auto(bloom.Text(" "+s.String()).Style(sty).NoWrap()),
	)
}

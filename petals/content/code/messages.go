// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package code

import (
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code/syntax"
	"bloomfx.dev/petals/internal/safe"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// below is the messages that are under their lines, each in an inset. Their height has to be
// known for all of them, so they're wrapped once, until something they depend on changes.
type below struct {
	of     belowKey
	insets []bloom.Inset
	notes  []note // what each inset shows
}

// note is a message as it's wrapped, and the column it starts at.
type note struct {
	text   string
	indent int
	tone   style.Tone
}

// belowKey is what the messages were wrapped for. rev is the text's revision, and made how
// often the diagnostics were set. line is the caret's, if only its messages are shown.
type belowKey struct {
	rev        uint64
	made, line int
	width      int
	messages   Messages
	tab        int
	method     ansi.Method
}

// MessagesBelow sets whether messages go below their line, and not after the end of it. All
// those of the line are then shown in full, and wrapped.
func (v *View) MessagesBelow(on bool) *View { v.under = on; return v }

// messagesBelow returns the messages to show below the lines, for a text width columns wide.
func (v *View) messagesBelow(width int) *below {
	b := &v.drawn.below
	if !v.under || v.messages == NoMessages || len(v.problems) == 0 || width <= 0 {
		*b = below{}
		return b
	}
	method := v.drawn.method
	k := belowKey{rev: v.buf.Rev(), made: v.made, width: width, messages: v.messages, line: -1, tab: v.buf.TabWidth(), method: method}
	if v.messages == CaretMessages {
		k.line = v.sel.Head.Line
	}
	if b.of == k {
		return b
	}
	*b = below{of: k}
	for i := range v.problems {
		d := &v.problems[i]
		if d.Message == "" || k.line >= 0 && d.From.Line != k.line {
			continue
		}
		indent := min(v.column(d.From, method), max(width/2, 0)) // below what it's about, if there's room
		n := note{text: wrapMessage(d, width-indent-2, method), indent: indent, tone: d.Tone}
		b.notes = append(b.notes, n)
		b.insets = append(b.insets, bloom.Inset{After: d.From.Line, Rows: strings.Count(n.text, "\n") + 1})
	}
	return b
}

// column is [bloom.Buffer.Column] for how the terminal measures text.
func (v *View) column(p bloom.Pos, method ansi.Method) int {
	if method == ansi.GraphemeWidth {
		return v.buf.Column(p)
	}
	p = v.buf.Clamp(p)
	var before bloom.Buffer
	before.SetLiteral(true)
	before.SetTabWidth(v.buf.TabWidth())
	before.SetLines(v.buf.Text(p.Line)[:p.Col])
	return before.Widest(method)
}

// wrapMessage returns a message wrapped to width, with where it's from at the end.
func wrapMessage(d *Diagnostic, width int, method ansi.Method) string {
	lines := strings.Split(strings.TrimRight(d.Message, "\n"), "\n")
	for i := range lines {
		lines[i] = safe.Line(strings.ReplaceAll(lines[i], "\t", "    "))
	}
	from := strings.Trim(safe.Line(d.Source)+" "+safe.Line(d.Code), " ")
	if from != "" {
		lines[len(lines)-1] += " (" + from + ")"
	}
	return method.Wrap(strings.Join(lines, "\n"), max(width, 1), "")
}

// showBelow returns what inset i shows, for a text that starts after gutter columns.
func (v *View) showBelow(b *below, i, gutter int) bloom.Child {
	st, n := v.drawn.st, &b.notes[i]
	look := at(st.Messages, int(n.tone))
	if fg := look.GetForeground(); style.HasColor(fg) {
		look = look.Foreground(style.Readable(fg, v.drawn.bg, syntax.Contrast))
	}
	return bloom.Box(lipgloss.NewStyle(), bloom.Row(
		bloom.Fixed(gutter+max(n.indent-v.pos.X, 0), nil),
		bloom.Fixed(2, bloom.Text(st.MessageBelow).Style(look)),
		bloom.Fill(bloom.Text(n.text).Style(look).NoWrap()),
	))
}

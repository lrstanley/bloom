// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ask

import (
	"cmp"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/petals/feedback"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// labelGap is how many cells are between a label and what's beside it.
const labelGap = 2

// question is what a question shows while it's asked.
type question struct {
	label string
	body  bloom.Child
	// lead is how many cells of a list's left side hang out of the column it's in, for the
	// mark beside its cursor. It's 0 for a body that isn't a list, which can go on the
	// label's row.
	lead int
	note bloom.Child // help or an error, or nil
	keys bloom.Child // the hints
}

// asking lays q out in w cells.
func (st *Styles) asking(q question, w int) bloom.Child {
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child { return st.arrange(q, w, ctx.WidthMethod()) })
}

func (st *Styles) arrange(q question, w int, method ansi.Method) bloom.Child {
	label := bloom.Text(q.label).Style(st.Label)
	beside, _ := canvas.Measure(q.label, method)
	beside += labelGap
	under := func(in int) []bloom.Child {
		var out []bloom.Child
		if q.note != nil {
			out = append(out, bloom.Auto(inset(in, q.note)))
		}
		return append(out, bloom.Fixed(1, inset(in, q.keys)))
	}
	switch st.Look {
	case Marks:
		in := st.Indent + method.StringWidth(st.Asking.Glyph) + 1
		if q.lead == 0 && w-in-beside >= st.StackBelow {
			head := bloom.Row(st.mark(st.Asking), bloom.Fixed(beside, label), bloom.Fill(q.body))
			return bloom.Column(append([]bloom.Child{bloom.Auto(head)}, under(in)...)...)
		}
		return bloom.Column(append([]bloom.Child{
			bloom.Auto(bloom.Row(st.mark(st.Asking), bloom.Fill(label))),
			bloom.Auto(inset(in-q.lead, q.body)),
		}, under(in)...)...)
	case Guide:
		rows := []bloom.Child{bloom.Auto(q.body)}
		if q.note != nil {
			rows = append(rows, bloom.Auto(q.note))
		}
		return bloom.Column(
			bloom.Auto(bloom.Row(st.mark(st.Asking), bloom.Fill(label))),
			bloom.Auto(st.railed(bloom.Column(rows...))),
			bloom.Fixed(1, bloom.Row(bloom.Fixed(st.Indent, nil),
				bloom.Auto(bloom.Text(st.RailEnd+" ").Style(st.RailStyle)), bloom.Fill(q.keys))),
		)
	case Columns:
	}
	if beside <= st.LabelWidth && w-st.Indent-st.LabelWidth >= st.StackBelow {
		return bloom.Row(
			bloom.Fixed(st.Indent, nil),
			bloom.Fixed(st.LabelWidth-q.lead, label),
			bloom.Fill(bloom.Column(append([]bloom.Child{bloom.Auto(q.body)}, under(q.lead)...)...)),
		)
	}
	return bloom.Column(append([]bloom.Child{
		bloom.Auto(inset(st.Indent, label)),
		bloom.Auto(inset(st.Indent-q.lead, q.body)),
	}, under(st.Indent)...)...)
}

// answered lays out what's left of a question, in one row that's w cells wide, or as wide
// as it has to be if w is 0. The answer is canceled if the user left the question.
func (st *Styles) answered(label, answer string, canceled bool, w int) bloom.Child {
	mark, style := st.Answered, st.Answer
	if canceled {
		mark, style, answer = st.Canceled, st.CanceledText, st.CanceledWord
	}
	return st.pair(&mark, bloom.Text(label).Style(st.LabelDone).Truncate(), bloom.Text(answer).Style(style).Truncate(), w)
}

// pair lays out a label and a value side by side in w cells, after a mark in the looks
// that have them, or in line with the text after one if mark is nil.
func (st *Styles) pair(mark *feedback.OutcomeMark, label, value bloom.TextNode, w int) bloom.Child {
	return bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		return st.join(mark, label, value, w, ctx.WidthMethod())
	})
}

func (st *Styles) join(mark *feedback.OutcomeMark, label, value bloom.TextNode, w int, method ansi.Method) bloom.Child {
	lead, leadW := []bloom.Child{bloom.Fixed(st.Indent, nil)}, 0 // without the indent
	switch {
	case st.Look == Columns:
	case mark != nil:
		lead = []bloom.Child{st.mark(*mark)}
		leadW = widthOf(bloom.Text(mark.Glyph).Style(mark.Style), method) + 1
	case st.Look == Guide:
		leadW = method.StringWidth(st.Rail) + 1
		lead = append(lead, bloom.Fixed(leadW, bloom.Text(st.Rail).Style(st.RailStyle)))
	default:
		leadW = method.StringWidth(st.Answered.Glyph) + 1
		lead = append(lead, bloom.Fixed(leadW, nil))
	}

	natural := widthOf(label, method)
	if natural > 0 {
		natural += labelGap
	}
	wide := natural
	if st.Look == Columns {
		wide = max(wide, st.LabelWidth)
	}
	// If they don't fit, the value leaves the column, and then the label is cut, to half of
	// the room if it has to.
	if room := w - st.Indent - leadW - widthOf(value, method); w > 0 && room < wide {
		wide = min(natural, max(room, (w-st.Indent)/2))
	}
	return bloom.Row(append(lead,
		bloom.Fixed(wide, bloom.Row(bloom.Fill(label), bloom.Fixed(min(labelGap, wide), nil))),
		bloom.Auto(value),
	)...)
}

// widthOf returns how wide t gets in a terminal that measures text with method, which
// [bloom.Measure] doesn't ask for.
func widthOf(t bloom.TextNode, method ansi.Method) int {
	s := t.String()
	return bloom.Measure(0, 0, t).W + method.StringWidth(s) - ansi.StringWidth(s)
}

// work lays out child, which is the state of a piece of work, in w cells.
func (st *Styles) work(child bloom.Child, w int) bloom.Child {
	if st.Look == Guide {
		in := st.Indent + 2 // the rail is one cell wide
		return st.railed(bloom.Row(bloom.Fixed(min(w, st.TimeWidth)-in, child)))
	}
	return bloom.Row(bloom.Fixed(st.Indent, nil), bloom.Fixed(min(w, st.TimeWidth)-st.Indent, child))
}

// below lays out text under a piece of work, after a gutter, as a child for each of its
// lines.
func (st *Styles) below(text string, style lipgloss.Style) []bloom.Child {
	var out []bloom.Child
	for line := range strings.SplitSeq(text, "\n") {
		child := bloom.Child(bloom.Row(
			bloom.Fixed(labelGap, nil),
			upright(st.Gutter, st.GutterStyle), bloom.Fixed(1, nil),
			bloom.Auto(bloom.Text(cmp.Or(line, " ")).Style(style)), // a blank line has the gutter too
		))
		if st.Look == Guide {
			child = st.railed(child)
		} else {
			child = inset(st.Indent, child)
		}
		out = append(out, child)
	}
	return out
}

// text lays out a row of text that isn't about a question or work. rail is what the
// guide has beside it.
func (st *Styles) text(text, rail string, style lipgloss.Style) bloom.Child {
	row := bloom.Row(bloom.Auto(bloom.Text(text).Style(style)))
	if st.Look != Guide {
		return inset(st.Indent, row)
	}
	return bloom.Row(bloom.Fixed(st.Indent, nil), bloom.Auto(bloom.Text(rail+" ").Style(st.RailStyle)), bloom.Auto(row))
}

// gap returns n rows of space.
func (st *Styles) gap(n int) bloom.Child {
	if st.Look != Guide {
		return bloom.Text(strings.Repeat("\n", n-1))
	}
	return inset(st.Indent, bloom.Text(strings.TrimSuffix(strings.Repeat(st.Rail+"\n", n), "\n")).Style(st.RailStyle))
}

// railed lays out child beside the guide.
func (st *Styles) railed(child bloom.Child) bloom.Child {
	return bloom.Row(bloom.Fixed(st.Indent, nil), upright(st.Rail, st.RailStyle), bloom.Fixed(1, nil), bloom.Fill(child))
}

// mark lays out a question's mark, with the space around it.
func (st *Styles) mark(m feedback.OutcomeMark) bloom.Child {
	return bloom.Auto(bloom.Row(bloom.Fixed(st.Indent, nil), bloom.Auto(bloom.Text(m.Glyph).Style(m.Style)), bloom.Fixed(1, nil)))
}

// inset lays out child in cells from the left.
func inset(in int, child bloom.Child) bloom.Child {
	return bloom.Row(bloom.Fixed(max(in, 0), nil), bloom.Fill(child))
}

// upright is a line down the rows it's given, one cell wide.
func upright(glyph string, style lipgloss.Style) bloom.Child {
	return bloom.Rule(lipgloss.Border{Left: glyph}).Vertical().Style(style)
}

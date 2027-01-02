// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package control

import (
	"math"
	"strings"
	"time"

	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/blend"
	"bloomfx.dev/petals/internal/drawfocus"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Layout implements [bloom.Child]. It draws the mark or the switch, then the
// label, with the detail under the label. The detail wraps to the room it's
// given, and otherwise the toggle keeps its own size. With
// [Toggle.Trailing], the label is first, and the toggle fills the width it's
// given. A click anywhere on it, including the label, flips it.
//
// Layout doesn't change the toggle. The handlers it makes do, when they run.
func (t *Toggle) Layout(ctx bloom.Context) bloom.Child {
	st := t.styles.In(ctx)
	method := ctx.WidthMethod()
	focused := drawfocus.Visible(ctx, t.Focused(), t.focus)
	mk := st.Marks.Mark(t.status)
	dim := t.disabled || mk.Dim
	labeled := t.label != "" || mk.Prefix != ""

	var mark strings.Builder
	if st.Look.Switch() {
		t.track(&mark, &st, dim, focused && !labeled, method)
	} else {
		t.box(&mark, &st, dim, focused && !labeled, method)
	}
	var label bloom.Child
	if labeled {
		label = bloom.Text(t.labelText(&st, mk, dim, focused)).Truncate()
	}
	var head []bloom.Child
	var indent int // of the detail, to line it up with the label
	if t.trailing {
		head = []bloom.Child{bloom.Fill(label)}
		if labeled {
			head = append(head, bloom.Fixed(st.Gap, nil))
		}
		head = append(head, bloom.Auto(bloom.Text(mark.String()).NoWrap()))
	} else {
		indent = st.markWidth(method)
		if labeled || t.detail != "" {
			mark.WriteString(strings.Repeat(" ", st.Gap))
			indent += st.Gap
		}
		head = []bloom.Child{bloom.Auto(bloom.Text(mark.String()).NoWrap())}
		if labeled {
			head = append(head, bloom.Fill(label))
		}
	}
	rows := []bloom.Child{bloom.Row(head...)}
	if t.detail != "" {
		detail := st.Detail
		if dim {
			detail = st.DetailDisabled
		}
		rows = append(rows, bloom.Row(bloom.Fixed(indent, bloom.Space()), bloom.Fill(bloom.Text(t.detail).Style(detail))))
	}

	tip := feedback.Tip(t.status, t.why)
	size := bloom.Auto
	if t.trailing {
		size = bloom.Fill
	}
	node := size(bloom.Column(rows...)).ID(t.id).Tooltip(tip)
	if !t.disabled {
		node = t.interactive(node.TooltipOpen(t.pinned() && tip != ""))
	}
	// Rows and columns stretch their children across, so a row inside a
	// column keeps the toggle at its own size both ways, unless it's trailing,
	// which fills the row.
	return bloom.Column(bloom.Auto(bloom.Row(node)))
}

// interactive adds the click, pointer and key handlers to the toggle's node.
func (t *Toggle) interactive(node bloom.SlotNode) bloom.SlotNode {
	node = node.On(
		on.Click(t.Flip),
		on.Hover(func(over bool) tea.Cmd {
			t.hovered = over
			if !over {
				t.pinTo = time.Time{}
			}
			return nil
		}),
	)
	// With the model's focus, the Root moves the focus to this node when the
	// mouse button goes down on it, and gives it keys while it has the
	// focus. Without the model's focus, the node can't take focus, so it
	// would get keys wherever the focus is. It's given keys only while the
	// toggle is focused.
	if t.focus != nil || t.focused {
		node = node.Keys(t.handlers()...)
	}
	if t.focus != nil {
		node = node.Focusable()
	}
	return node
}

// labelText returns the label in the style for its state, after the mark of
// the toggle's status, mk.
func (t *Toggle) labelText(st *ToggleStyles, mk feedback.Mark, dim, focused bool) string {
	label := st.Label
	switch {
	case dim && t.disabled:
		// Only a label whose status keeps the toggle from being changed is
		// struck through, so a disabled toggle's isn't.
		label = st.LabelDisabled.Strikethrough(false)
	case dim:
		label = st.LabelDisabled
	case focused:
		label = st.LabelFocused
	}
	var sb strings.Builder
	if mk.Prefix != "" {
		sb.WriteString(mk.PrefixStyle.Render(mk.Prefix))
	}
	sb.WriteString(label.Render(t.label))
	return sb.String()
}

// markStyle returns the style of a checkbox's mark, or of a switch's rail,
// for the toggle's value.
func (t *Toggle) markStyle(st *ToggleStyles, dim bool) lipgloss.Style {
	switch {
	case dim:
		return st.MarkDisabled
	case t.state == Checked:
		return st.MarkOn
	case t.state == Mixed:
		return st.MarkMixed
	case t.hovered:
		return st.MarkHover
	}
	return st.MarkOff
}

// box draws a checkbox's mark into sb, padded to the width of the widest
// mark. If focus is set, it shows the focus on the mark.
func (t *Toggle) box(sb *strings.Builder, st *ToggleStyles, dim, focus bool, method ansi.Method) {
	mark := t.markText(st)
	ms := t.markStyle(st, dim)
	if focus {
		ms = style.Focused(ms)
	}
	sb.WriteString(ms.Render(padTo(mark, st.markWidth(method), method)))
}

// track draws a switch into sb: its two ends, and the rail between them
// with the knob at its current place. If focus is set, it shows the focus
// on the switch.
func (t *Toggle) track(sb *strings.Builder, st *ToggleStyles, dim, focus bool, method ansi.Method) {
	rail := t.markStyle(st, dim)
	knob := st.KnobOff
	switch {
	case dim:
		knob = st.KnobDisabled
	case t.state == Checked:
		knob = st.KnobOn
	case t.state == Unchecked && t.hovered:
		knob = st.KnobHover
	}
	knob = style.Onto(knob, rail)
	// While the switch is on, the rail ahead of the knob keeps the quiet
	// style of a switch that's off, because the knob is sliding from there.
	// Once the knob is in the last cell, nothing is ahead of it.
	ahead := rail
	if t.state == Checked && !dim && t.knobCell(st) < st.Width-1 {
		ahead = st.MarkOff
	}
	left, right := st.Bracket, st.Bracket
	if st.Caps {
		left = lipgloss.NewStyle().Foreground(blend.FillOf(rail))
		right = lipgloss.NewStyle().Foreground(blend.FillOf(ahead))
	}
	if focus {
		rail, ahead, knob = style.Focused(rail), style.Focused(ahead), style.Focused(knob)
		// A line under a cap would spoil the shape of the end.
		if !st.Caps {
			left, right = style.Focused(left), style.Focused(right)
		}
	}
	if st.Open != "" {
		sb.WriteString(left.Render(st.Open))
	}
	if st.Look == OnOff {
		t.word(sb, st, rail, knob, method)
	} else {
		t.rail(sb, st, rail, ahead, knob)
	}
	if st.Close != "" {
		sb.WriteString(right.Render(st.Close))
	}
}

// knobCell returns the cell of the rail that a switch's knob is in now.
func (t *Toggle) knobCell(st *ToggleStyles) int {
	return int(math.Round(t.knobAt() * float64(max(st.Width, 1)-1)))
}

// markText returns what is drawn for the toggle's value: a checkbox's mark,
// a switch's knob, or the word of [OnOff].
func (t *Toggle) markText(st *ToggleStyles) string {
	switch t.state {
	case Checked:
		return st.On
	case Mixed:
		return st.Mixed
	case Unchecked:
	}
	return st.Off
}

// rail draws a switch's rail with the knob in its current cell. While the
// switch is on, the rail behind the knob is RailOn, in the style rail, so
// the rail fills in as the knob slides. Ahead of the knob it's RailOff, in
// the style ahead.
func (t *Toggle) rail(sb *strings.Builder, st *ToggleStyles, rail, ahead, knob lipgloss.Style) {
	k := t.knobCell(st)
	if k > 0 {
		glyph := st.RailOff
		if t.state == Checked {
			glyph = st.RailOn
		}
		sb.WriteString(rail.Render(strings.Repeat(glyph, k)))
	}
	sb.WriteString(knob.Render(t.markText(st)))
	if n := st.Width - 1 - k; n > 0 {
		sb.WriteString(ahead.Render(strings.Repeat(st.RailOff, n)))
	}
}

// word draws the well of [OnOff], the fill its word slides across, with the
// word at its current place. The word's fill starts a cell before its text.
func (t *Toggle) word(sb *strings.Builder, st *ToggleStyles, well, word lipgloss.Style, method ansi.Method) {
	x := int(math.Round(t.knobAt() * float64(st.Width)))
	if x > 0 {
		sb.WriteString(well.Render(strings.Repeat(" ", x)))
	}
	s := t.markText(st)
	n := st.wordWidth(method) - method.StringWidth(s)
	sb.WriteString(word.Render(strings.Repeat(" ", n-n/2) + s + strings.Repeat(" ", n/2)))
	if r := st.Width - x; r > 0 {
		sb.WriteString(well.Render(strings.Repeat(" ", r)))
	}
}

// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package gauge

import (
	"math"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/fit"
	"bloomfx.dev/petals/internal/limit"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	// minBar is the least length of a bar in cells. Labels are cut to keep it.
	minBar = 4
	// minUpright is the least height of an upright bar. The values and the labels
	// are left out to keep it.
	minUpright = 2
	// naturalUpright is the height of an upright bar with no limit on it.
	naturalUpright = 8
	// minLabel is how much of a label is kept, as long as there's room.
	minLabel = 3
)

// written is a meter's value as it's shown.
type written struct {
	text  string // with its mark
	style lipgloss.Style
	level *Level
}

// write returns the value of meter i. Its mark takes marks cells, even if it
// has none.
func (m *Meters) write(st *MetersStyles, i, marks int, method ansi.Method) written {
	it := &m.meters[i]
	w := written{text: m.format(it.Value, it.most()), style: st.Value, level: st.Levels.at(m.limitsOf(it), it.fraction())}
	mark := ""
	if w.level != nil {
		mark = w.level.Mark
		if c := w.level.Fill.GetForeground(); st.Bar.TintPercent && style.HasColor(c) {
			w.style = w.style.Foreground(c)
		}
	}
	w.text += mark + strings.Repeat(" ", max(marks-method.StringWidth(mark), 0))
	return w
}

func (m *Meters) limitsOf(it *Meter) limit.Limits {
	if own := (limit.Limits{Warn: it.Warn, Danger: it.Danger}); own != (limit.Limits{}) {
		return own
	}
	return m.limits
}

// bars returns the styles of a bar at a level.
func (s *MetersStyles) bars(l *Level) feedback.ProgressStyles {
	bar := s.Bar
	if l != nil {
		bar.Fill, bar.Color = l.Fill, nil
	}
	return bar
}

// widths returns the width of the widest label, and of the widest value that
// there is or that a full meter would have. marks is the part of it that's for
// marks.
func (m *Meters) widths(st *MetersStyles, method ansi.Method) (label, value, marks int) {
	limited := false
	for i := range m.meters {
		it := &m.meters[i]
		limited = limited || m.limitsOf(it) != limit.Limits{}
		label = max(label, method.StringWidth(it.Label))
		value = max(value, method.StringWidth(m.format(it.Value, it.most())), method.StringWidth(m.format(it.most(), it.most())))
	}
	if limited {
		marks = st.Levels.markWidth(method)
	}
	if !m.values {
		return label, 0, marks
	}
	return label, value + marks, marks
}

// columns is widths for rows that are w cells wide. To keep the bars, labels are
// cut first. Then the values are left out, and then the labels.
func (m *Meters) columns(st *MetersStyles, w int, method ansi.Method) (label, value, marks int) {
	label, value, marks = m.widths(st, method)
	short := min(label, minLabel)
	room := w - max(m.length, minBar)
	lead := short
	if short > 0 {
		lead += st.Gap
	}
	if value > 0 && lead+st.Gap+value > room {
		value = 0
	}
	if value > 0 {
		room -= st.Gap + value
	}
	if label = min(label, room-st.Gap); label < short {
		label = 0
	}
	return label, value, marks
}

// Layout implements [bloom.Child]. In little room, it leaves out the values
// first, and then the labels.
func (m *Meters) Layout(ctx bloom.Context) bloom.Child {
	st, method := m.styles.Ref(ctx), ctx.WidthMethod()
	if len(m.meters) == 0 {
		return nil
	}
	if m.vertical {
		return m.uprights(ctx, st)
	}
	labelW, valueW, marks := m.columns(st, ctx.Width(), method)
	rows := make([]bloom.Child, 0, len(m.meters))
	for i := range m.meters {
		it := &m.meters[i]
		val := m.write(st, i, marks, method)
		parts := make([]bloom.Child, 0, 3)
		if labelW > 0 {
			parts = append(parts, bloom.Fixed(labelW, bloom.Text(it.Label).Style(st.Label).Truncate()))
		}
		bar := feedback.NewProgress().Styles(st.bars(val.level)).Readouts(0).Set(m.glide.at(i))
		slot := bloom.Fill(bar).Min(minBar)
		if m.length > 0 {
			slot = bloom.Fixed(m.length, bar)
		}
		if valueW == 0 {
			slot = slot.Tooltip(strings.TrimSpace(it.Label + " " + strings.TrimSpace(val.text)))
		}
		parts = append(parts, slot)
		if valueW > 0 {
			pad := strings.Repeat(" ", max(valueW-method.StringWidth(val.text), 0))
			parts = append(parts, bloom.Fixed(valueW, bloom.Text(pad+val.style.Render(val.text)).NoWrap()))
		}
		rows = append(rows, bloom.Fixed(1, bloom.Row(parts...).Gap(st.Gap)))
	}
	return bloom.Column(rows...)
}

// uprights lays out vertical meters.
func (m *Meters) uprights(ctx bloom.Context, st *MetersStyles) bloom.Child {
	method := ctx.WidthMethod()
	labelW, valueW, marks := m.widths(st, method)
	n, bar, gap := len(m.meters), max(st.ColumnWidth, 1), max(st.ColumnGap, 0)
	need := func(w int) int { return n*w + (n-1)*gap }
	w := max(bar, labelW, valueW)
	if (need(w) > ctx.Width() || ctx.Height() < minUpright+2) && valueW > 0 {
		valueW, w = 0, max(bar, labelW)
	}
	if need(w) > ctx.Width() {
		w = min(w, max((ctx.Width()-(n-1)*gap)/n, 1))
	}
	if need(w) > ctx.Width() {
		gap = 0
	}
	if w < labelW && w < minLabel || ctx.Height() < minUpright+1 {
		labelW = 0
	}
	cols := make([]bloom.Child, 0, n)
	for i := range m.meters {
		it := &m.meters[i]
		val := m.write(st, i, marks, method)
		styles, shown := st.bars(val.level), m.glide.at(i)
		column := bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
			h := within(ctx.Height(), max(m.length, naturalUpright))
			return bloom.Text(upright(st, &styles, shown, w, h)).NoWrap()
		})
		slot := bloom.Fill(column)
		if m.length > 0 {
			slot = slot.Max(m.length)
		}
		parts := make([]bloom.Child, 0, 3)
		if valueW > 0 {
			parts = append(parts, bloom.Fixed(1, middle(w, val.style.Render(strings.TrimRight(val.text, " ")), method)))
		}
		parts = append(parts, slot)
		if labelW > 0 {
			parts = append(parts, bloom.Fixed(1, middle(w, st.Label.Render(fit.Clip(it.Label, w, "…", method)), method)))
		}
		cols = append(cols, bloom.Fixed(w, bloom.Column(parts...)).
			Tooltip(strings.TrimSpace(it.Label+" "+strings.TrimSpace(val.text))))
	}
	return bloom.Row(cols...).Gap(gap)
}

// middle places s, which may have styles, in the middle of w cells.
func middle(w int, s string, method ansi.Method) bloom.Child {
	return bloom.Text(strings.Repeat(" ", max(w-method.StringWidth(s), 0)/2) + s).NoWrap()
}

// upright draws a bar h cells high that fills from the bottom, in the middle of
// w cells.
func upright(st *MetersStyles, bar *feedback.ProgressStyles, shown float64, w, h int) string {
	cells := min(max(st.ColumnWidth, 1), w)
	pad := strings.Repeat(" ", (w-cells)/2)
	levels := len(st.Column.Partial) + 1
	units := int(math.Floor(shown*float64(h*levels) + 1e-9))
	full, part := units/levels, units%levels
	empty, track := st.Column.Empty, bar.Track
	filled := bar.TrackFill && style.HasColor(track.GetForeground())
	if filled {
		empty, track = " ", lipgloss.NewStyle().Background(track.GetForeground())
	}
	lines := make([]string, h)
	for i := range lines {
		up := h - 1 - i // cells from the bottom
		glyph, ink := empty, track
		if up < full || up == full && part > 0 {
			glyph, ink = st.Column.Full, bar.Fill
			if bar.Color != nil {
				if c := bar.Color(shown, (float64(up)+0.5)/float64(h)); style.HasColor(c) {
					ink = ink.Foreground(c)
				}
			}
			if up == full {
				glyph = st.Column.Partial[part-1]
				if filled {
					ink = ink.Background(track.GetBackground())
				}
			}
		}
		lines[i] = pad + ink.Render(strings.Repeat(glyph, cells))
	}
	return strings.Join(lines, "\n")
}

// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package gauge

import (
	"math"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/feedback"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// naturalSplit is the width of a bar with no limit on it.
const naturalSplit = 24

// entry is a part as it's shown, or what's left of the total.
type entry struct {
	label, value, percent string
	swatch                Swatch
}

// tip returns what the tooltip on the part says.
func (e *entry) tip() string {
	tip := strings.TrimSpace(e.label + " " + e.value)
	if e.value != e.percent {
		tip += " · " + e.percent
	}
	return tip
}

// entries returns the parts, and then what's left if there's any.
func (s *Split) entries(st *SplitStyles) []entry {
	used, total := s.sums()
	out := make([]entry, 0, len(s.parts)+1)
	for i := range s.parts {
		p := &s.parts[i]
		out = append(out, entry{p.Label, s.format(p.value(), total), Percent(p.value(), total), st.swatch(i, p.Tone)})
	}
	if left := total - used; left > 0 || used == 0 {
		out = append(out, entry{s.rest, s.format(left, total), Percent(left, total), st.Rest})
	}
	return out
}

// Layout implements [bloom.Child].
func (s *Split) Layout(ctx bloom.Context) bloom.Child {
	st := s.styles.Ref(ctx)
	entries := s.entries(st)
	bar := bloom.Fill(bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		return s.bar(st, entries, within(ctx.Width(), max(s.length, naturalSplit)))
	})).Min(minBar)
	if s.length > 0 {
		bar = bar.Max(s.length)
	}
	rows := []bloom.Child{bloom.Fixed(1, bloom.Row(bar))}
	switch s.legend {
	case LegendWrap:
		rows = append(rows, bloom.Auto(s.wrapped(st, entries, ctx.Width())))
	case LegendList:
		rows = append(rows, s.list(st, entries)...)
	case LegendNone:
	}
	return bloom.Column(rows...)
}

// wrapped returns the legend with as many names to a line of w cells as fit.
func (s *Split) wrapped(st *SplitStyles, entries []entry, w int) bloom.Child {
	names := make([]bloom.Child, 0, len(entries))
	for i := range entries {
		e := &entries[i]
		if e.label == "" {
			continue
		}
		name := e.swatch.Style.Render(e.swatch.Glyph) + " " + st.Label.Render(e.label) + " " + st.Value.Render(e.value)
		names = append(names, bloom.Text(ansi.Truncate(name, w, "…")).NoWrap().Tooltip(e.tip()))
	}
	return bloom.Wrap(names...).Gap(st.LegendGap, 0)
}

// list returns the lines of the legend with one name each, with the values in
// a column.
func (s *Split) list(st *SplitStyles, entries []entry) []bloom.Child {
	labelW, valueW := 0, 0
	for i := range entries {
		if e := &entries[i]; e.label != "" {
			labelW, valueW = max(labelW, ansi.StringWidth(e.label)), max(valueW, ansi.StringWidth(e.value))
		}
	}
	rows := make([]bloom.Child, 0, len(entries))
	for i := range entries {
		e := &entries[i]
		if e.label == "" {
			continue
		}
		pad := strings.Repeat(" ", valueW-ansi.StringWidth(e.value))
		rows = append(rows, bloom.Fixed(1, bloom.Row(
			bloom.Fixed(1, bloom.Text(e.swatch.Style.Render(e.swatch.Glyph)).NoWrap()),
			bloom.Fill(bloom.Text(e.label).Style(st.Label).Truncate()).Max(labelW),
			bloom.Fixed(valueW, bloom.Text(pad+st.Value.Render(e.value)).NoWrap()),
		).Gap(1)))
	}
	return rows
}

// bar draws the bar w cells wide, with a node for each part, so that each has
// a tooltip.
func (s *Split) bar(st *SplitStyles, entries []entry, w int) bloom.Child {
	if w <= 0 {
		return nil
	}
	shown := make([]float64, len(s.parts))
	for i := range shown {
		shown[i] = s.glide.at(i)
	}
	ends := divide(shown, w)
	if len(entries) > len(ends) {
		ends = append(ends, w*8) // the rest
	}
	// Those without a size aren't next to any other.
	drawn, from := make([]int, 0, len(entries)), 0
	for i, end := range ends {
		if end > from {
			drawn, from = append(drawn, i), end
		}
	}
	nodes := make([]bloom.Child, 0, len(drawn))
	// Each part draws the cells it starts in, and the one it ends in.
	at := 0 // cells drawn
	for n, i := range drawn {
		sw, end := entries[i].swatch, ends[i]
		color := sw.solid()
		if color == nil {
			// A pattern can't share the cell that the part before it ends in.
			end = min(max(int(math.Round(float64(end)/8)), at+1), w) * 8
		}
		cells := max(end/8-at, 0)
		text := sw.Style.Render(strings.Repeat(sw.Glyph, cells))
		if part := end % 8; part > 0 && end/8 >= at {
			// The next part shows behind what's left of the cell.
			edge := lipgloss.NewStyle().Foreground(color)
			if n+1 < len(drawn) {
				if c := entries[drawn[n+1]].swatch.solid(); c != nil {
					edge = edge.Background(c)
				}
			}
			text += edge.Render(feedback.BlockBar.Partial[part-1])
			cells++
		}
		if cells > 0 {
			nodes = append(nodes, bloom.Fixed(cells, bloom.Text(text).NoWrap().Tooltip(entries[i].tip())))
			at += cells
		}
	}
	if left := w - at; left > 0 { // as the parts spring to all of it
		nodes = append(nodes, bloom.Fixed(left, bloom.Text(st.Rest.Style.Render(strings.Repeat(st.Rest.Glyph, left))).NoWrap()))
	}
	return bloom.Row(nodes...)
}

// divide returns where each of the fractions ends on a bar of w cells, in
// eighths of a cell. As long as there's room, a part that isn't zero has at
// least a cell, which the largest ones make room for.
func divide(fractions []float64, w int) []int {
	total := w * 8
	sizes := make([]int, len(fractions))
	ends := make([]int, len(fractions))
	some, sum, upTo := 0, 0, 0.0
	for i, f := range fractions {
		// Rounding where each ends, rather than its size, adds up to the total.
		upTo += f
		end := min(int(math.Round(upTo*float64(total))), total)
		sizes[i] = max(end-sum, 0)
		sum = max(end, sum)
		if f > 0 {
			some++
		}
	}
	if some <= w {
		sum = 0
		for i, f := range fractions {
			if f > 0 {
				sizes[i] = max(sizes[i], 8)
			}
			sum += sizes[i]
		}
		for ; sum > total; sum-- {
			largest := 0
			for i := range sizes {
				if sizes[i] > sizes[largest] {
					largest = i
				}
			}
			sizes[largest]--
		}
	}
	at := 0
	for i, n := range sizes {
		at += n
		ends[i] = at
	}
	return ends
}

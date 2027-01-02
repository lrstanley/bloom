// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chat

import (
	"slices"
	"sort"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code/syntax"
	"bloomfx.dev/petals/internal/lexed"
	"bloomfx.dev/petals/internal/seek"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// textSize is what the height of a text is estimated from without reading it again.
type textSize struct{ lines, bytes int }

func sizeOf(s string) textSize {
	var t textSize
	t.add(s)
	return t
}

func (t *textSize) add(s string) {
	if s == "" {
		return
	}
	if t.lines == 0 {
		t.lines = 1
	}
	t.lines += strings.Count(s, "\n")
	t.bytes += len(s)
}

// rows estimates how many rows the text takes in w columns. In prose, half of the lines are
// empty and the others wrap, and in code they mostly don't.
func (t *textSize) rows(w int) int {
	return max(t.lines, t.lines/2+t.bytes/max(w, 1))
}

// flow is a text in a buffer that's drawn a part at a time. Its lines wrap, but what's copied
// from it is as it was.
type flow struct {
	buf    *bloom.Buffer
	text   string // what's in buf
	colors *lexed.Text
	marks  []bloom.Mark
	found  found
	// starts are the rows that every [stride]th line starts on when the lines wrap at w. The
	// lines before next are in them, and have rows rows.
	w, next, above int
	starts         []int
	method         ansi.Method // how the terminal measures text, which they were counted for
}

// found is what a search marks in a flow.
type found struct {
	what           *finding // or nil
	at             spot     // the current match, if it's in there
	match, current lipgloss.Style
}

// stride is how many lines there are from one of a flow's starts to the next. Between them,
// they're counted for each frame.
const stride = 128

// newFlow returns a flow that h highlights, or that isn't if it's nil.
func newFlow(h syntax.Highlighter) *flow {
	f := &flow{buf: &bloom.Buffer{}}
	f.buf.SetTabWidth(tabWidth)
	if h != nil {
		f.colors = &lexed.Text{Buf: f.buf}
		f.colors.Use(h)
	}
	return f
}

const tabWidth = 4

// set shows text. If that's what was there with more at its end, only that is read.
func (f *flow) set(text string) {
	text = strings.TrimRight(text, "\n")
	switch {
	case text == f.text:
		return
	case f.text != "" && strings.HasPrefix(text, f.text):
		last := f.buf.Len() - 1
		_, _ = f.buf.WriteString(text[len(f.text):])
		if f.colors != nil {
			f.colors.Changed(last, last, f.buf.Len()-1)
		}
	default:
		f.buf.Clear()
		_, _ = f.buf.WriteString(text) // SetContent would end its last line
		f.starts, f.next, f.above = f.starts[:0], 0, 0
		if f.colors != nil {
			f.colors.Reset()
		}
	}
	f.text = text
}

func (f *flow) rowsOf(line int) int {
	return f.buf.RowsOf(line, f.w, bloom.WrapWords, f.method)
}

// rows returns how many rows the text takes in w columns.
func (f *flow) rows(w int, method ansi.Method) int {
	if w = max(w, 1); w != f.w || method != f.method {
		f.w, f.method, f.starts, f.next, f.above = w, method, f.starts[:0], 0, 0
	}
	if f.text == "" {
		return 0
	}
	last := f.buf.Len() - 1 // can still get longer
	for ; f.next < last; f.next++ {
		if f.next%stride == 0 {
			f.starts = append(f.starts, f.above)
		}
		f.above += f.rowsOf(f.next)
	}
	return f.above + f.rowsOf(last)
}

// rowAt returns the row that has byte at of a line, after [flow.rows].
func (f *flow) rowAt(line, at int) int {
	row := f.above
	if line < f.next {
		from := line - line%stride
		row = f.starts[line/stride]
		for ; from < line; from++ {
			row += f.rowsOf(from)
		}
	}
	text := f.buf.Text(line)
	if at = min(at, len(text)); at == 0 {
		return row
	}
	var one bloom.Buffer
	one.SetTabWidth(tabWidth)
	return row + seek.Row(&one, text, at, f.w, f.method)
}

// at returns the position that has a row at the top, after [flow.rows].
func (f *flow) at(row int) bloom.ViewportPos {
	i := max(sort.SearchInts(f.starts, row+1)-1, 0)
	line, at := i*stride, 0
	if i < len(f.starts) {
		at = f.starts[i]
	}
	for ; line < f.buf.Len()-1; line++ {
		n := f.rowsOf(line)
		if at+n > row {
			break
		}
		at += n
	}
	return bloom.ViewportPos{Line: line, Row: row - at}
}

// view returns the rows from one on. w is how wide the text is, without what's
// before it.
func (f *flow) view(w, from int, st *lipgloss.Style, code syntax.Styles) bloom.ViewportNode {
	f.rows(w, f.method)
	vp := bloom.Viewport(f.buf).At(f.at(from)).Wrap(bloom.WrapWords).Style(*st)
	if f.colors == nil && f.found.what == nil {
		return vp
	}
	return vp.Marks(func(line int, text string) []bloom.Mark {
		f.marks = f.found.marks(f.marks[:0], line, text)
		if f.colors == nil {
			return f.marks
		}
		hits := f.marks
		for _, t := range f.colors.Line(line) {
			if t.Kind == syntax.Plain {
				continue
			}
			// A mark that overlaps another isn't drawn, so it's cut around the matches.
			look, at := code.Of(t.Kind), t.Start
			for len(hits) > 0 && hits[0].End <= at {
				hits = hits[1:]
			}
			for i := 0; i < len(hits) && hits[i].Start < t.End; i++ {
				if hits[i].Start > at {
					f.marks = append(f.marks, bloom.Mark{Start: at, End: hits[i].Start, Style: look})
				}
				at = hits[i].End
			}
			if at < t.End {
				f.marks = append(f.marks, bloom.Mark{Start: at, End: t.End, Style: look})
			}
		}
		return f.marks
	})
}

// markBytes is how much of a line has its matches marked. Lines are rarely longer, and it
// would take too long for a frame in those that are.
const markBytes = 64 << 10

// marks adds the matches on a line.
func (d *found) marks(out []bloom.Mark, line int, text string) []bloom.Mark {
	if d.what == nil {
		return out
	}
	here := d.at.in != nowhere && d.at.line == line
	d.what.in(text[:min(len(text), markBytes)], func(from, to int) bool {
		look := d.match
		if here && d.at.start == from {
			look = d.current
		}
		out = append(out, bloom.Mark{Start: from, End: to, Style: look})
		return true
	})
	if here && d.at.end > markBytes && d.at.end <= len(text) {
		out = append(out, bloom.Mark{Start: d.at.start, End: d.at.end, Style: d.current})
	}
	return out
}

// Prose draws the text of a message. Each text has its own, which is made when it's about to
// be seen, and dropped some time after it was.
//
// The Markdown viewer of package bloomfx.dev/petals/content/markdown has one. To draw texts
// in another way, make them as tall as they need, and draw only what's asked for. For a search
// to go to what it finds in them, implement [Finder] too.
//
// Rows has no [bloom.Context] to ask how the terminal measures text. It goes by the
// [bloom.Context.WidthMethod] that Part was last laid out with, and by [ansi.WcWidth] before
// that. When the terminal measures in another way, a Part without rows is laid out first.
type Prose interface {
	// SetText sets the text. Done is false while more can be added to it.
	SetText(text string, done bool)
	// Rows returns how many rows it takes in w columns, drawn on sc.
	Rows(sc style.Scope, w int) int
	// Part returns the rows from one up to another, in as many columns as it was last
	// measured for. It's as tall as that, also if that's 0.
	Part(from, to int) bloom.Child
}

// plain is text as it is, without markup.
type plain struct {
	flow   *flow
	w      int
	look   lipgloss.Style
	method ansi.Method
}

func newPlain() Prose { return &plain{flow: newFlow(nil)} }

func (p *plain) SetText(text string, _ bool) { p.flow.set(text) }

func (p *plain) Rows(_ style.Scope, w int) int {
	p.w = w
	return p.flow.rows(w, p.method)
}

func (p *plain) Part(from, to int) bloom.Child {
	// A layout can try other widths, and a long line would be wrapped again for each.
	return bloom.Fixed(to-from, bloom.Row(bloom.Fixed(p.w, p.flow.view(p.w, from, &p.look, nil))))
}

// heights are how tall the units of a conversation are. What's above one, and which one is at
// a row, takes no longer to find in a long one.
type heights struct {
	rows []int32
	// sums has in place i, counted from 1, the sum of the i&-i rows up to it.
	sums []int
}

// reset has n heights that are all 0.
func (h *heights) reset(n int) {
	h.rows = append(h.rows[:0], make([]int32, n)...)
	h.sums = append(h.sums[:0], make([]int, n+1)...)
}

// fill sets every height. It's faster than setting one after another.
func (h *heights) fill(of func(i int) int) {
	for i := range h.rows {
		h.rows[i] = int32(max(of(i), 0)) //nolint:gosec // No part has that many rows.
	}
	h.sum()
}

// insert adds a height before i.
func (h *heights) insert(i, rows int) {
	h.rows = slices.Insert(h.rows, i, int32(rows)) //nolint:gosec // No part has that many rows.
	h.sum()
}

// sum works the sums out from the heights.
func (h *heights) sum() {
	h.sums = append(h.sums[:0], make([]int, len(h.rows)+1)...)
	for i, n := range h.rows {
		h.sums[i+1] += int(n)
		if up := i + 1 + (i+1)&-(i+1); up < len(h.sums) {
			h.sums[up] += h.sums[i+1]
		}
	}
}

// add adds a height at the end.
func (h *heights) add(rows int) {
	if len(h.sums) == 0 {
		h.sums = append(h.sums, 0)
	}
	i := len(h.sums)
	sum := rows
	for d := 1; d < i&-i; d <<= 1 {
		sum += h.sums[i-d]
	}
	h.rows, h.sums = append(h.rows, int32(rows)), append(h.sums, sum) //nolint:gosec // No part has that many rows.
}

// set sets height i.
func (h *heights) set(i, rows int) {
	d := rows - int(h.rows[i])
	if d == 0 {
		return
	}
	h.rows[i] = int32(rows) //nolint:gosec // No part has that many rows.
	for i++; i < len(h.sums); i += i & -i {
		h.sums[i] += d
	}
}

// cut drops the heights from i on.
func (h *heights) cut(i int) { h.rows, h.sums = h.rows[:i], h.sums[:i+1] }

// above returns the sum of the heights before i.
func (h *heights) above(i int) (sum int) {
	for ; i > 0; i -= i & -i {
		sum += h.sums[i]
	}
	return sum
}

func (h *heights) total() int { return h.above(len(h.rows)) }

// at returns which one has a row, and which of its rows that is.
func (h *heights) at(row int) (i, sub int) {
	n := len(h.rows)
	step := 1
	for step*2 <= n {
		step *= 2
	}
	for ; step > 0; step /= 2 {
		if i+step <= n && h.sums[i+step] <= row {
			i += step
			row -= h.sums[i]
		}
	}
	if i >= n {
		return max(n-1, 0), 0
	}
	return i, row
}

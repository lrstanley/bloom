// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package markdown

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection/table"
	"bloomfx.dev/petals/content/code/syntax"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// cache is what was worked out about a block. Another version of the document that has the
// same block keeps it.
type cache struct {
	// tokens are the parts of the code, by line.
	tokens [][]syntax.Token
	read   bool

	at                 paintKey
	drawn              bloom.Child
	probeW, probeLooks int
	// tall is how tall the block is in a width and with styles of a size.
	tall, tallW int
	tallSize    size
	probe       *canvas.Canvas
}

// paintKey is what a block looks different for.
type paintKey struct {
	i, w           int // the block's index and how wide it is
	looks          int // which styles
	search, match  int // which search, and which of its matches in the block was gone to
	current, hover int
	copied         bool
}

// painter paints a block.
type painter struct {
	st *Styles
	b  *block
	w  int
	// probing makes each link go to its index, as in "#1", and the matches to "#m". So what
	// is where shows once the block is laid out.
	probing        bool
	current, hover int // which links the keys and the pointer are on, from 1
	marks          []mark
	tokens         [][]syntax.Token
	copied, chosen bool
	copy           func() tea.Cmd
	id             bloom.ID
}

// mark is a part of a block's text that's drawn in a style of its own.
type mark struct {
	from, to int
	look     lipgloss.Style
}

const probeMatch = "#m"

// piece adds s, which starts at at in the block's text, in st. The marks go over it.
func (p *painter) piece(out *strings.Builder, s string, at int, st lipgloss.Style, url string) {
	i, _ := slices.BinarySearchFunc(p.marks, at, func(m mark, at int) int {
		if m.to <= at {
			return -1
		}
		return 1
	})
	for s != "" {
		n, look, to := len(s), st, url
		if i < len(p.marks) {
			switch m := &p.marks[i]; {
			case m.from > at:
				n = min(n, m.from-at)
			case m.to > at:
				n = min(n, m.to-at)
				look = style.Onto(m.look, st)
				if bg := m.look.GetBackground(); style.HasColor(bg) {
					look = look.Background(bg)
				}
				if p.probing {
					to = probeMatch
				}
				if at+n == m.to {
					i++
				}
			}
		}
		if to != "" {
			look = look.Hyperlink(to)
		}
		write(out, s[:n], look)
		s, at = s[n:], at+n
	}
}

// write adds s in st. A style would pad its lines to the same width.
func write(out *strings.Builder, s string, st lipgloss.Style) {
	for {
		line, rest, more := strings.Cut(s, "\n")
		if line != "" {
			out.WriteString(st.Render(line))
		}
		if !more {
			return
		}
		out.WriteByte('\n')
		s = rest
	}
}

// cell returns the text of c on base.
func (p *painter) cell(c *cell, base lipgloss.Style) string {
	var out strings.Builder
	at := c.at
	for i := range c.runs {
		r := &c.runs[i]
		look, url := p.look(r, base)
		if r.look&image != 0 {
			write(&out, p.st.ImageMark, look)
		}
		if r.look&codeSpan != 0 {
			write(&out, p.st.CodeMark, look)
		}
		p.piece(&out, r.text, at, look, url)
		if r.look&codeSpan != 0 {
			write(&out, p.st.CodeMark, look)
		}
		at += len(r.text)
	}
	return out.String()
}

// look returns how r is drawn on base, and where a terminal opens it.
func (p *painter) look(r *run, base lipgloss.Style) (_ lipgloss.Style, url string) {
	st, out := p.st, base
	add := func(l lipgloss.Style) {
		was := out.GetBackground()
		out = style.Onto(l, out)
		if bg := l.GetBackground(); style.HasColor(bg) {
			out = out.Background(bg)
		} else if style.HasColor(was) {
			out = out.Background(was)
		}
	}
	for _, l := range []struct {
		is   look
		look *lipgloss.Style
	}{
		{image, &st.Image},
		{codeSpan, &st.Code},
		{keyCap, &st.Key},
		{emphasis, &st.Emphasis},
		{strong, &st.Strong},
		{strike, &st.Strike},
		{underline, &st.Underline},
	} {
		if r.look&l.is != 0 {
			add(*l.look)
		}
	}
	if r.link == 0 {
		return out, ""
	}
	switch {
	case r.link == p.current:
		add(st.LinkCurrent)
	case r.link == p.hover:
		add(st.LinkHover)
	case r.look&(codeSpan|image) == 0:
		add(st.Link)
	default:
		out = out.Underline(true)
	}
	if p.probing {
		return out, "#" + strconv.Itoa(r.link)
	}
	if url = p.b.links[r.link-1].url; !external(url) {
		url = "" // a terminal can't tell what it's relative to
	}
	return out, ascii(url)
}

// ascii returns url with an escape such as "%C3" for each byte that isn't ASCII. A
// hyperlink can't have those: some terminals go byte by byte, and end it at the last of "✜".
func ascii(url string) string {
	if !strings.ContainsFunc(url, func(r rune) bool { return r >= utf8.RuneSelf }) {
		return url
	}
	var out strings.Builder
	for i := range len(url) {
		if c := url[i]; c < utf8.RuneSelf {
			out.WriteByte(c)
		} else {
			fmt.Fprintf(&out, "%%%02X", c)
		}
	}
	return out.String()
}

// external reports whether url is one that a terminal can open.
func external(url string) bool {
	scheme, _, ok := strings.Cut(url, ":")
	if !ok {
		return false
	}
	switch strings.ToLower(scheme) {
	case "http", "https", "mailto":
		return true
	}
	return false
}

// base returns the style of the block's text.
func (p *painter) base() lipgloss.Style {
	base := p.st.Text
	for i := range p.b.leads {
		if l := &p.b.leads[i]; l.quote && !l.note {
			base = style.Onto(p.st.Quote, base)
		}
	}
	if p.b.Kind == Title {
		base = style.Onto(level(p.st.Headings, p.b.Level-1), base)
	}
	return base
}

// content returns the block without what's before it.
func (p *painter) content() bloom.Child {
	b, st := p.b, p.st
	switch b.Kind {
	case Title:
		text := bloom.Text(p.shown(true))
		rule := level(st.HeadingRules, b.Level-1)
		if rule == "" {
			return text
		}
		return bloom.Column(text, bloom.Fixed(1, bloom.Rule(lipgloss.Border{Top: rule}).Style(st.HeadingRule)))
	case Divider:
		return bloom.Fixed(1, bloom.Rule(lipgloss.Border{Top: st.Divider}).Style(st.DividerLine))
	case Code:
		return p.code()
	case Table:
		if p.stacks() {
			return bloom.Text(p.cards())
		}
		return bloom.Text(p.table()).NoWrap()
	case Paragraph, Image:
	}
	return bloom.Text(p.shown(true))
}

// shown returns the text of the block, with what the styles put before it. Without styled,
// it's only right for how tall it is.
func (p *painter) shown(styled bool) string {
	b, st := p.b, p.st
	if !styled {
		var out strings.Builder
		if b.Kind == Title {
			out.WriteString(level(st.HeadingMarks, b.Level-1))
		}
		if b.label {
			out.WriteString(levelOf(st.NoteMarks, b.leads[len(b.leads)-1].tone))
		}
		for i := range b.cells[0].runs {
			r := &b.cells[0].runs[i]
			if r.look&image != 0 {
				out.WriteString(st.ImageMark)
			}
			if r.look&codeSpan != 0 {
				out.WriteString(st.CodeMark)
			}
			out.WriteString(r.text)
			if r.look&codeSpan != 0 {
				out.WriteString(st.CodeMark)
			}
		}
		return out.String()
	}
	if b.label {
		tone := b.leads[len(b.leads)-1].tone
		look := levelOf(st.Notes, tone)
		return look.Render(levelOf(st.NoteMarks, tone)) + p.cell(&b.cells[0], look)
	}
	text := p.cell(&b.cells[0], p.base())
	if b.Kind == Title {
		if m := level(st.HeadingMarks, b.Level-1); m != "" {
			text = st.HeadingMark.Render(m) + text
		}
	}
	return text
}

// levelOf returns what's for tone t in list, or nothing.
func levelOf[T any](list []T, t style.Tone) (out T) {
	if int(t) < len(list) {
		out = list[t]
	}
	return out
}

// height returns how many lines the block is tall.
func (p *painter) height() int {
	switch p.b.Kind {
	case Paragraph, Image:
		return bloom.Measure(p.w, 0, bloom.Text(p.shown(false))).H
	case Title:
		h := bloom.Measure(p.w, 0, bloom.Text(p.shown(false))).H
		if level(p.st.HeadingRules, p.b.Level-1) != "" {
			h++
		}
		return h
	case Divider:
		return 1
	case Code:
		w, above, below := p.codeRoom()
		return above + max(bloom.Measure(w, 0, bloom.Text(untab(p.b.Text))).H, 1) + below
	case Table:
		if p.stacks() {
			return bloom.Measure(p.w, 0, bloom.Text(p.cards())).H
		}
		if h, ok := p.flat(); ok {
			return h
		}
		return bloom.Measure(p.w, 0, p.grid()).H
	}
	return 0
}

// codeRoom returns how wide the code of a block is, and how many lines there are above and
// below it.
func (p *painter) codeRoom() (w, above, below int) {
	if p.w < codeMin {
		return p.w, 0, 0
	}
	st := &p.st.CodeBlock
	w = p.w - st.GetHorizontalFrameSize()
	above = st.GetMarginTop() + st.GetBorderTopSize() + st.GetPaddingTop()
	below = st.GetVerticalFrameSize() - above
	if p.b.Lang != "" {
		above++
	} else {
		w -= p.copyWidth() + 1
	}
	return max(w, 1), above, below
}

// codeRow returns the line of the block that m, which is in its code, starts on. Only the
// line of the code with the match is drawn for that, since there can be thousands.
func (p *painter) codeRow(m match) int {
	text := p.b.Text
	from := strings.LastIndexByte(text[:m.from], '\n') + 1
	w, row, _ := p.codeRoom()
	if from > 0 {
		row += max(bloom.Measure(w, 0, bloom.Text(untab(text[:from-1]))).H, 1)
	}
	line, _, _ := strings.Cut(text[from:], "\n")
	one := painter{
		st: p.st, b: &block{Text: line}, probing: true,
		marks: []mark{{from: m.from - from, to: min(m.to-from, len(line))}},
	}
	return row + rowOf(canvas.Parse(bloom.Render(w, 0, bloom.Text(one.lines())), ansi.GraphemeWidth), probeMatch)
}

const (
	tabWidth = 4
	// codeMin is how wide a block of code is at least for a box and a button. In less,
	// there's only the code.
	codeMin = 16
)

// untab returns s with spaces for its tabs.
func untab(s string) string {
	if !strings.Contains(s, "\t") {
		return s
	}
	var out strings.Builder
	for i, line := range strings.Split(s, "\n") {
		if i > 0 {
			out.WriteByte('\n')
		}
		col := 0
		for j, part := range strings.Split(line, "\t") {
			if j > 0 {
				n := tabWidth - col%tabWidth
				out.WriteString(strings.Repeat(" ", n))
				col += n
			}
			out.WriteString(part)
			col += ansi.StringWidth(part)
		}
	}
	return out.String()
}

func (p *painter) copyWidth() int {
	return max(ansi.StringWidth(p.st.CopyText), ansi.StringWidth(p.st.CopiedText))
}

// code returns a block of code, with its language and a button to copy it on the first
// line. Without a language, the button is beside the code.
func (p *painter) code() bloom.Child {
	st := p.st
	text := bloom.Text(p.lines())
	if p.w < codeMin {
		return text
	}
	var button bloom.Child
	if p.copied {
		button = bloom.Text(st.CopiedText).Style(st.Copied).NoWrap()
	} else {
		press := bloom.Text(st.CopyText).Style(st.Copy).HoverStyle(st.CopyHover).NoWrap()
		if p.copy != nil {
			press = press.ID(p.id).On(on.Down(p.copy))
		}
		button = press
	}
	button = bloom.Fixed(p.copyWidth(), bloom.Column(bloom.Fixed(1, bloom.Row(bloom.Fill(nil), bloom.Auto(button)))))
	label := st.CodeLabel
	if p.chosen {
		label = st.CodeCurrent
	}
	if p.b.Lang == "" {
		return bloom.Box(st.CodeBlock, bloom.Row(bloom.Fill(text), button).Gap(1))
	}
	return bloom.Box(st.CodeBlock, bloom.Column(
		bloom.Fixed(1, bloom.Row(bloom.Auto(bloom.Text(clean(p.b.Lang)).Style(label).Truncate()), bloom.Fill(nil), button).Gap(1)),
		text,
	))
}

// lines returns the code with its colors.
func (p *painter) lines() string {
	var out strings.Builder
	base := p.st.Text
	at := 0
	for i, line := range strings.Split(p.b.Text, "\n") {
		if i > 0 {
			out.WriteByte('\n')
		}
		col, from := 0, 0
		add := func(to int, look lipgloss.Style) {
			for from < to {
				n := strings.IndexByte(line[from:to], '\t')
				if n == 0 {
					w := tabWidth - col%tabWidth
					out.WriteString(strings.Repeat(" ", w))
					col, from = col+w, from+1
					continue
				}
				if n < 0 {
					n = to - from
				}
				p.piece(&out, line[from:from+n], at+from, look, "")
				col += ansi.StringWidth(line[from : from+n])
				from += n
			}
		}
		if i < len(p.tokens) {
			for _, t := range p.tokens[i] {
				if t.Start < from || t.End > len(line) {
					continue
				}
				add(t.Start, base)
				add(t.End, style.Onto(p.st.Syntax.Of(t.Kind), base))
			}
		}
		add(len(line), base)
		at += len(line) + 1
	}
	return out.String()
}

// highlight finds the parts of code, all at once.
func highlight(h syntax.Highlighter, code string) (out [][]syntax.Token) {
	if whole, ok := h.(syntax.Whole); ok {
		return whole(context.Background(), code)
	}
	var state syntax.State
	for line := range strings.SplitSeq(code, "\n") {
		var ts []syntax.Token
		ts, state = h.Line(state, line, nil)
		out = append(out, ts)
	}
	return out
}

// row is one of a table, by where its cells start in those of the block.
type row int

// grid returns the block's table.
func (p *painter) grid() *table.Model[row] {
	b, st := p.b, p.st.Table
	plain := lipgloss.NewStyle()
	rs := &st.Rows
	rs.Lead, rs.LeadTail = "", ""
	rs.Cursor, rs.CursorBlurred, rs.CursorHover, rs.CursorBlurredHover, rs.Hover, rs.Item = plain, plain, plain, plain, plain, plain
	st.Frame, st.FrameFocused = plain, plain

	least, _ := p.columns()
	cols := make([]table.Column[row], b.cols)
	for i := range cols {
		title := p.cell(&b.cells[i], style.Onto(st.Header, p.base()))
		c := table.NewColumn(title, func(r row) string { return b.cells[int(r)+i].text() })
		cols[i] = c.Align(b.align[i]).Min(least[i]).Render(func(tc table.Cell[row]) bloom.Child {
			text := cmp.Or(p.cell(&b.cells[int(tc.Row)+i], p.base()), " ") // a row of nothing is a line too
			return bloom.Text(text).Style(plain.Align(b.align[i]))
		})
	}
	rows := make([]row, 0, len(b.Rows))
	for r := 1; r < len(b.Rows); r++ {
		rows = append(rows, row(r*b.cols))
	}
	t := table.New(cols...).Measure(0).SetRows(rows).HideScrollbar(true).Filterable(false).Empty("", "").Styles(st)
	t.Blur()
	return t
}

// table returns the block's table as text. A table in the program has a cursor and takes
// the wheel, which one in a document shouldn't.
func (p *painter) table() string { return bloom.Render(p.w, 0, p.grid()) }

// flat returns how tall the block's table is if no cell of it wraps, and whether that's so.
// It doesn't make the table for that, which costs far more, and a document can have
// thousands.
func (p *painter) flat() (h int, ok bool) {
	b, st := p.b, p.st
	// A column is as wide as its widest text. The marks in a cell aren't counted for that.
	wide, marked := make([]int, b.cols), make([]int, b.cols)
	for i := range b.cells {
		c, text := i%b.cols, b.cells[i].text()
		n, marks := ansi.StringWidth(text), 0
		if strings.Contains(text, "\n") || n == 0 && text != "" || n < len(text) && len(b.cells[i].runs) > 1 {
			return 0, false // it has lines, or characters that can join others but not across runs
		}
		for _, r := range b.cells[i].runs {
			if r.look&image != 0 {
				marks += ansi.StringWidth(st.ImageMark)
			}
			if r.look&codeSpan != 0 {
				marks += 2 * ansi.StringWidth(st.CodeMark)
			}
		}
		if i < b.cols {
			n, marks = n+marks, 0 // a title has them
		}
		wide[c], marked[c] = max(wide[c], n), max(marked[c], n+marks)
	}
	sum := (b.cols - 1) * ansi.StringWidth(st.Table.Separator)
	for c := range wide {
		if marked[c] > wide[c] || wide[c]+st.Table.Pad == 0 {
			return 0, false
		}
		sum += wide[c] + 2*st.Table.Pad
	}
	h = max(len(b.Rows), 2) // without rows, there's an empty line
	if st.Table.Rule != "" {
		h++
	}
	return h, sum <= p.w
}

// stacks reports whether the table is too narrow for its columns.
func (p *painter) stacks() bool { _, ok := p.columns(); return !ok }

// columns returns how narrow each column can get, and whether they all fit then. A column
// has room for its title and its longest word, or where there's less, for the start of
// those.
func (p *painter) columns() (least []int, ok bool) {
	b := p.b
	words := make([]int, b.cols)
	for i := range b.cells {
		text := b.cells[i].text()
		if i < b.cols {
			words[i] = ansi.StringWidth(text)
			continue
		}
		for w := range strings.FieldsSeq(text) {
			words[i%b.cols] = max(words[i%b.cols], ansi.StringWidth(w))
		}
	}
	for _, most := range [...]int{24, 16, 10} {
		sum := 0
		least = make([]int, b.cols)
		for i, w := range words {
			least[i] = min(w, most)
			sum += least[i] + 2*p.st.Table.Pad
		}
		if sum <= p.w {
			return least, true
		}
	}
	return words, false
}

// cards returns the table with each row as lines of its own, where there's no room for the
// columns.
func (p *painter) cards() string {
	b := p.b
	var out strings.Builder
	// The titles are in each card, so a long one would be there as many times.
	head := style.Onto(p.st.Table.Header, p.base())
	titles := make([]string, b.cols)
	for c := range titles {
		if b.Rows[0][c] != "" {
			titles[c] = ansi.Truncate(p.cell(&b.cells[c], head), max(p.w-2, 1), "…") + head.Render(":") + " "
		}
	}
	for r := 1; r < len(b.Rows); r++ {
		if r > 1 {
			out.WriteString("\n\n")
		}
		for c := range b.cols {
			if c > 0 {
				out.WriteByte('\n')
			}
			out.WriteString(titles[c])
			out.WriteString(p.cell(&b.cells[r*b.cols+c], p.base()))
		}
	}
	if len(b.Rows) == 1 {
		for c := range b.cols {
			out.WriteString(p.cell(&b.cells[c], head) + " ")
		}
	}
	return out.String()
}

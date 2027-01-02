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
	"bloomfx.dev/petals/content/code/lang"
	"bloomfx.dev/petals/content/code/syntax"
	"bloomfx.dev/petals/internal/fit"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// cache is what was worked out about a block. Another version of the document that has the
// same block keeps it.
type cache struct {
	// parts is what's highlighted in the code, or nil for nothing. was is that of the last
	// version of the block, while it's being written.
	parts, was *highlighted
	read       bool
	// guessed is what language the code seems to be in, as of when it had guessedAt bytes.
	guessed   string
	guessedAt int
	// written is the code while it's being written, to count its lines, or nil.
	written *written
	// buf is the code as it's drawn, made for code.
	buf  *bloom.Buffer
	code codeKey

	at                 paintKey
	drawn              bloom.Child
	probeW, probeLooks int
	probeMethod        ansi.Method
	// tall is how tall the block is in a width and with styles of a size.
	tall, tallW int
	tallSize    size
	probe       *canvas.Canvas
}

// paintKey is what a block looks different for.
type paintKey struct {
	i, w           int // the block's index and how wide it is
	method         ansi.Method
	looks          int // which styles
	search, match  int // which search, and which of its matches in the block was gone to
	current, hover int
	copied         bool
}

// painter paints a block.
type painter struct {
	st     *Styles
	looks  int // which styles
	b      *block
	w      int
	method ansi.Method // how the terminal measures text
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
		return p.textHeight(p.shown(false))
	case Title:
		h := p.textHeight(p.shown(false))
		if level(p.st.HeadingRules, p.b.Level-1) != "" {
			h++
		}
		return h
	case Divider:
		return 1
	case Code:
		w, above, below := p.codeRoom()
		return above + codeHeight(p.b.cache.counted(p.b.Text), w, p.method) + below
	case Table:
		if p.stacks() {
			return p.textHeight(p.cards())
		}
		if h, ok := p.flat(); ok {
			return h
		}
		// Drawing it takes longer than measuring it, and there's rarely a need for that.
		if p.method == ansi.GraphemeWidth || alike(p.b.Text+p.st.ImageMark+p.st.CodeMark+p.st.Table.Separator) {
			return bloom.Measure(p.w, 0, p.grid()).H
		}
		return strings.Count(p.table(), "\n") + 1
	}
	return 0
}

// alike reports whether text is as wide in every terminal (see [bloom.Context.WidthMethod]).
func alike(s string) bool {
	for s != "" {
		if s[0] < utf8.RuneSelf && (len(s) == 1 || s[1] < utf8.RuneSelf) {
			s = s[1:]
			continue
		}
		c, w := ansi.FirstGraphemeCluster(s, ansi.WcWidth)
		if w != ansi.StringWidth(c) {
			return false
		}
		s = s[len(c):]
	}
	return true
}

// textHeight returns how many lines a [bloom.Text] with s, which has no tabs, is tall.
func (p *painter) textHeight(s string) int {
	if s == "" {
		return 0
	}
	if len(s) <= p.w {
		return strings.Count(s, "\n") + 1 // a cell takes at least a byte
	}
	var buf bloom.Buffer
	buf.SetLines(s + "\n")                 // which only ends the last line
	return codeHeight(&buf, p.w, p.method) // it wraps as a viewport does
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
		row += codeHeight(codeBuffer(text[:from-1]), w, p.method)
	}
	line, _, _ := strings.Cut(text[from:], "\n")
	one := painter{
		st: p.st, b: &block{Text: line}, probing: true,
		marks: []mark{{from: m.from - from, to: min(m.to-from, len(line))}},
	}
	return row + rowOf(canvas.Parse(p.render(w, bloom.Viewport(codeBuffer(one.lines(0))).Wrap(bloom.WrapWords)), p.method), probeMatch)
}

const (
	tabWidth = 4
	// codeMin is how wide a block of code is at least for a box and a button. In less,
	// there's only the code.
	codeMin = 16
)

// codeBuffer returns a buffer with code.
func codeBuffer(text string) *bloom.Buffer {
	buf := &bloom.Buffer{}
	buf.SetTabWidth(tabWidth)
	buf.SetContent(text + "\n") // which only ends the last line, also if that's empty
	return buf
}

// written is a buffer with a text that's added to.
type written struct {
	buf  *bloom.Buffer
	text string
}

// counted returns a buffer with text, which is the code of a block. While that's being
// written, only what was added to it is read.
func (c *cache) counted(text string) *bloom.Buffer {
	w := c.written
	if w == nil || !strings.HasPrefix(text, w.text) {
		return codeBuffer(text)
	}
	w.buf.Insert(w.buf.End(), text[len(w.text):])
	w.text = text
	return w.buf
}

// codeHeight returns how many lines the code in buf takes in w columns.
func codeHeight(buf *bloom.Buffer, w int, method ansi.Method) (n int) {
	for i := range buf.Len() {
		n += buf.RowsOf(i, w, bloom.WrapWords, method)
	}
	return max(n, 1)
}

func (p *painter) copyWidth() int {
	return max(p.method.StringWidth(p.st.CopyText), p.method.StringWidth(p.st.CopiedText))
}

// code returns a block of code, with its language and a button to copy it on the first
// line. Without a language, the button is beside the code.
func (p *painter) code() bloom.Child {
	st := p.st
	// A viewport copies the code as it is, with its tabs, and not as it's drawn.
	text := bloom.Viewport(p.coded()).Wrap(bloom.WrapWords)
	if len(p.marks) > 0 && !p.probing {
		marks := p.lineMarks()
		text = text.Marks(func(line int, _ string) []bloom.Mark { return marks[line] })
	}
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
	button = bloom.Row(bloom.Fill(nil), bloom.Auto(button))
	label := st.CodeLabel
	if p.chosen {
		label = st.CodeCurrent
	}
	if p.b.Lang == "" {
		return bloom.Box(st.CodeBlock, bloom.Row(bloom.Fill(text), bloom.Fixed(p.copyWidth(), bloom.Column(bloom.Fixed(1, button))).Unselectable()).Gap(1))
	}
	return bloom.Box(st.CodeBlock, bloom.Column(
		bloom.Fixed(1, bloom.Row(
			bloom.Auto(bloom.Text(clean(p.b.Lang)).Style(label).Truncate()), bloom.Fill(nil), bloom.Fixed(p.copyWidth(), button),
		).Gap(1)).Unselectable(),
		bloom.Auto(text),
	))
}

// coded returns the code with its colors. The buffer of the last version of the block is kept,
// with only what was added to it changed.
func (p *painter) coded() *bloom.Buffer {
	c := p.b.cache
	if p.probing {
		return codeBuffer(p.lines(0)) // with the matches in it
	}
	bare := *p
	bare.marks = nil // the viewport draws them
	key := codeKey{text: p.b.Text, looks: p.looks}
	if c.parts != nil {
		key.lang = c.parts.lang
	}
	switch was := c.code; {
	case c.buf == nil || was.looks != key.looks || was.lang != key.lang || !strings.HasPrefix(key.text, was.text):
		c.buf = codeBuffer(bare.lines(0))
	case was.text != key.text:
		// The last line can have got longer, and the one before it look different.
		from := max(c.buf.Len()-2, 0)
		c.buf.Replace(bloom.Pos{Line: from}, c.buf.End(), bare.lines(from))
	}
	c.code = key
	return c.buf
}

// lineMarks returns the marks of the code for each of its lines.
func (p *painter) lineMarks() map[int][]bloom.Mark {
	out := make(map[int][]bloom.Mark, len(p.marks))
	text, line, start, read := p.b.Text, 0, 0, 0 // up to where it looked for lines
	for i := range p.marks {
		m := &p.marks[i]
		for from := m.from; from < m.to; {
			if n := strings.LastIndexByte(text[read:from], '\n'); n >= 0 {
				line += strings.Count(text[read:from], "\n")
				start = read + n + 1
			}
			read = from
			to := m.to
			if n := strings.IndexByte(text[from:to], '\n'); n >= 0 {
				to = from + n
			}
			out[line] = append(out[line], bloom.Mark{Start: from - start, End: to - start, Style: m.look})
			from = to + 1
		}
	}
	return out
}

// codeKey is what the buffer of a block of code is made from.
type codeKey struct {
	text, lang string
	looks      int
}

// lines returns the code with its colors, from line first on.
func (p *painter) lines(first int) string {
	var out strings.Builder
	base := p.st.Text
	at := 0
	i := -1
	for line := range strings.SplitSeq(p.b.Text, "\n") {
		i++
		if i < first {
			at += len(line) + 1
			continue
		}
		if i > first {
			out.WriteByte('\n')
		}
		from := 0
		add := func(to int, look lipgloss.Style) {
			for from < to {
				// A style would turn the tabs into spaces.
				n := strings.IndexByte(line[from:to], '\t')
				if n == 0 {
					out.WriteByte('\t')
					from++
					continue
				}
				if n < 0 {
					n = to - from
				}
				p.piece(&out, line[from:from+n], at+from, look, "")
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

// guess returns the language that code seems to be in, or "". While more of it is being
// written, that's looked at again only now and then.
func (c *cache) guess(code string) string {
	if c.guessedAt == 0 || len(code) < c.guessedAt || len(code) >= c.guessedAt+c.guessedAt/4 {
		c.guessed, c.guessedAt = "", max(len(code), 1)
		if l := lang.Guess(code); l != lang.Text {
			c.guessed = l.Name
		}
	}
	return c.guessed
}

// highlighted is what was found in a block of code, and the state after each line.
type highlighted struct {
	lang   string
	text   string
	tokens [][]syntax.Token
	states []syntax.State
}

// highlight finds the parts of code in the language called name. was is what was found in the
// last version of it, or nil. The lines that are the same in both aren't read again.
func highlight(h syntax.Highlighter, name, code string, was *highlighted) *highlighted {
	if whole, ok := h.(syntax.Whole); ok {
		return &highlighted{lang: name, text: code, tokens: whole(context.Background(), code)}
	}
	out := &highlighted{lang: name, text: code}
	skip := 0
	if was != nil && len(was.states) > 0 && was.lang == name && strings.HasPrefix(code, was.text) {
		skip = len(was.states) - 1 // the last line can have got longer
		out.tokens, out.states = was.tokens[:skip], was.states[:skip]
	}
	var state syntax.State
	if skip > 0 {
		state = out.states[skip-1]
	}
	i := -1
	for line := range strings.SplitSeq(code, "\n") {
		i++
		if i < skip {
			continue
		}
		var ts []syntax.Token
		ts, state = h.Line(state, line, nil)
		out.tokens, out.states = append(out.tokens, ts), append(out.states, state)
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
func (p *painter) table() string { return p.render(p.w, p.grid()) }

// render is [bloom.Render] in w columns, for how the terminal measures text.
func (p *painter) render(w int, c bloom.Child) string {
	if p.method == ansi.GraphemeWidth {
		return bloom.Render(w, 0, c)
	}
	return bloom.New(bloom.WithWidthMethod(p.method)).Render(w, 0, c)
}

// flat returns how tall the block's table is if no cell of it wraps, and whether that's so.
// It doesn't make the table for that, which costs far more, and a document can have
// thousands.
func (p *painter) flat() (h int, ok bool) {
	b, st := p.b, p.st
	// A column is as wide as its widest text. The marks in a cell aren't counted for that.
	wide, marked := make([]int, b.cols), make([]int, b.cols)
	for i := range b.cells {
		c, text := i%b.cols, b.cells[i].text()
		n, marks := p.method.StringWidth(text), 0
		if strings.Contains(text, "\n") || n == 0 && text != "" || n < len(text) && len(b.cells[i].runs) > 1 {
			return 0, false // it has lines, or characters that can join others but not across runs
		}
		for _, r := range b.cells[i].runs {
			if r.look&image != 0 {
				marks += p.method.StringWidth(st.ImageMark)
			}
			if r.look&codeSpan != 0 {
				marks += 2 * p.method.StringWidth(st.CodeMark)
			}
		}
		if i < b.cols {
			n, marks = n+marks, 0 // a title has them
		}
		wide[c], marked[c] = max(wide[c], n), max(marked[c], n+marks)
	}
	sum := (b.cols - 1) * p.method.StringWidth(st.Table.Separator)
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
			words[i] = p.method.StringWidth(text)
			continue
		}
		for w := range strings.FieldsSeq(text) {
			words[i%b.cols] = max(words[i%b.cols], p.method.StringWidth(w))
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
			titles[c] = fit.Clip(p.cell(&b.cells[c], head), max(p.w-2, 1), "…", p.method) + head.Render(":") + " "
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

// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chat

import (
	"image"
	"strconv"
	"strings"
	"unicode/utf8"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code/syntax"
	"bloomfx.dev/petals/content/diff"
	"bloomfx.dev/petals/internal/safe"
	"bloomfx.dev/petals/media/picture"
	"github.com/charmbracelet/x/ansi"
)

const (
	// cellW and cellH are about how many pixels a cell has, for a picture that's small.
	cellW, cellH = 9, 18
	// narrow is how wide a message is at least for what's under a name to be indented.
	narrow = 32
)

// view is what it takes to draw a part.
type view struct {
	used uint64 // the frame it was last used for
	segs []seg
	rows int

	prose Prose
	waits bool   // for a picture, which is measured again once it was read
	read  uint32 // the revision of the part that prose has the text of, or 0

	// text is what came back, and cut the first or the last lines of it. command is what was
	// run.
	text, cut, command *flow
	diff               *diff.Flow
	method             ansi.Method // how the prose and the diff know that the terminal measures text
}

// segKind is what a part of a part is.
type segKind uint8

const (
	proseSeg segKind = iota
	headSeg
	groupSeg
	outputSeg
	moreSeg
	diffSeg
	imageSeg
	noticeSeg
	widgetSeg
)

// seg is some rows of a part that are drawn in one way.
type seg struct {
	kind  segKind
	rows  int
	flow  *flow
	from  int  // the first row of the flow, or of the diff, that shows
	first int  // which line of the text the flow starts with
	num   int  // the number of the flow's first line, or 0 for none
	more  int  // how many lines or rows there are that don't show
	over  bool // they're before those that do
	pic   *picture.Picture
	cols  int // how wide the picture is
}

// shown returns the text that shows by now, and whether that's all there will be.
func (p *part) shown() (text string, done bool) {
	if p.late == 0 {
		return p.text, !p.tail
	}
	n := len(p.text) - p.late
	for n > 0 && !utf8.RuneStart(p.text[n]) {
		n--
	}
	return p.text[:n], false
}

// railWidth returns how wide what's before a message is.
func (r *RoleStyles) railWidth(method ansi.Method) int {
	return max(method.StringWidth(r.Rail.Text), method.StringWidth(r.Mark.Text))
}

// roleOf returns the styles of a message.
func (m *Model) roleOf(e *Entry) *RoleStyles { return &m.laid.st.Roles[min(e.role, System)] }

// room returns how wide the parts of a message are in w columns.
func (m *Model) room(e *Entry, w int) int {
	r := m.roleOf(e)
	return max(w-r.railWidth(m.method)-r.Panel.GetHorizontalFrameSize(), 1)
}

// nameRows returns how many rows the name of a message has, with the gap over it.
func (m *Model) nameRows(u int) int {
	e, st := m.units[u].e, m.laid.st
	n := m.roleOf(e).Panel.GetPaddingTop()
	if e.index > 0 {
		n += st.Gap
	}
	if st.Names {
		n++
	}
	return n
}

// endRows returns how many rows there are after the last part of a message.
func (m *Model) endRows(u int) int {
	e := m.units[u].e
	n := m.roleOf(e).Panel.GetPaddingBottom()
	if m.works(e) {
		n++
		if m.worded(e) {
			n += m.laid.st.PartGap
		}
	}
	return n
}

// works reports whether a message says at its end that it's being written.
func (m *Model) works(e *Entry) bool { return e.open && m.working != "" }

// worded reports whether anything of a message shows.
func (m *Model) worded(e *Entry) bool {
	for i := range e.parts {
		if !e.hides(i) {
			return true
		}
	}
	return false
}

// measure works out the rows of part i of e.
func (m *Model) measure(e *Entry, i int, v *view) {
	p, w := e.parts[i], m.room(e, m.laid.w)
	v.segs, v.rows, v.waits = v.segs[:0], 0, false
	switch p.kind {
	case textPart:
		if v.prose == nil {
			if v.prose, v.read, v.method = m.format(e.role), 0, ansi.WcWidth; v.prose == nil {
				v.prose = newPlain()
			}
		}
		if v.read != p.rev+1 {
			v.prose.SetText(p.shown())
			v.read = p.rev + 1
		}
		r := m.roleOf(e)
		if p, ok := v.prose.(*plain); ok {
			p.look, p.method = r.Text, m.method
		} else {
			m.tell(v, v.prose.Part)
		}
		v.add(seg{kind: proseSeg, rows: v.prose.Rows(m.laid.sc.On(r.On), w)})
	case reasoningPart:
		v.add(seg{kind: headSeg, rows: 1})
		if d := m.reasoning(p); d >= Preview {
			text, _ := p.shown()
			m.textSegs(v, thought(text), nil, 0, m.inner(w), d, true)
		}
	case toolPart:
		m.toolSegs(e, i, v, w)
	case imagePart:
		v.picture(p.image, w, m.opts.PictureLines)
	case noticePart:
		v.add(seg{kind: noticeSeg, rows: 1})
	case widgetPart:
		v.add(seg{kind: widgetSeg, rows: m.laid.ctx.Measure(w, 0, p.own.Child).H})
	}
}

// tell has the prose or the diff of v know how the terminal measures text. They only do from
// being laid out, and have to be measured before that.
func (m *Model) tell(v *view, part func(from, to int) bloom.Child) {
	if v.method == m.method {
		return
	}
	v.method = m.method
	if c := part(0, 0); c != nil {
		c.Layout(m.laid.ctx)
	}
}

func (v *view) add(s seg) {
	if s.rows > 0 {
		v.segs = append(v.segs, s)
		v.rows += s.rows
	}
}

// inner returns how wide what's under a name is.
func (m *Model) inner(w int) int { return max(w-m.indent(w)-m.bar(w), 1) }

func (m *Model) indent(w int) int {
	if w < narrow {
		return 0
	}
	return m.laid.st.Indent
}

func (m *Model) bar(w int) int {
	if w < narrow {
		return 0
	}
	return m.method.StringWidth(m.laid.st.Bar.Text)
}

func (m *Model) toolSegs(e *Entry, i int, v *view, w int) {
	p := e.parts[i]
	t := p.tool
	if first, n := e.group(i); n > 1 {
		if first == i {
			v.add(seg{kind: groupSeg, rows: 1})
			if !m.unfolded(p) {
				return
			}
		}
		w -= groupIndent
	}
	d := m.detail(p)
	if t.Kind != Run || t.Arg == "" {
		v.add(seg{kind: headSeg, rows: 1})
	} else {
		if v.command == nil {
			v.command = newFlow(m.highlight("x.sh"))
		}
		v.command.set(t.Arg)
		rows := v.command.rows(m.commandWidth(t, w), m.method)
		show, limit := rows, max(m.opts.CommandLines, 1)
		if d < Preview {
			show = 1
		} else if d == Preview && rows > limit+1 {
			show = limit
		}
		v.add(seg{kind: headSeg, rows: show, flow: v.command, more: rows - show})
		if d == Preview && show < rows {
			v.add(seg{kind: moreSeg, rows: 1, more: rows - show})
		}
	}
	if len(t.Diff) > 0 {
		if dd := m.diffs(p); dd >= Preview {
			if v.diff == nil {
				v.diff, v.method = m.differ(hunks(t.Diff) > 1).Flow(), ansi.WcWidth
				v.diff.SetFiles(t.Diff...)
			}
			m.tell(v, v.diff.Part)
			rows := v.diff.Rows(max(w-m.indent(w), 1))
			show := rows
			if limit := max(m.opts.DiffLines, 1); dd == Preview && rows > limit+1 {
				show = limit
			}
			v.add(seg{kind: diffSeg, rows: show})
			if show < rows {
				v.add(seg{kind: moreSeg, rows: 1, more: rows - show})
			}
		}
	}
	if p.text != "" && d >= Preview && m.returns(p) {
		var h syntax.Highlighter
		if t.File != "" {
			h = m.highlight(t.File)
		}
		line := t.Line
		if !m.opts.Numbers {
			line = 0
		}
		m.textSegs(v, p.text, h, line, m.inner(w), d, m.fromEnd(t))
	}
	if d >= Preview {
		for _, pic := range t.Images {
			v.picture(pic, w-m.indent(w), m.opts.PictureLines)
		}
	}
}

// differ returns what diffs are made of: with the headers of files and hunks, or without.
func (m *Model) differ(headers bool) *diff.View {
	at := 0
	if headers {
		at = 1
	}
	if m.differs[at] == nil {
		look, match, current := m.laid.st.Diff, m.laid.st.Match, m.laid.st.MatchCurrent
		m.differs[at] = diff.New().Highlighter(m.highlight).Mode(m.opts.Split.mode()).SplitFrom(m.opts.SplitFrom).
			Numbers(m.opts.Numbers).Headers(headers).Wrap(true).StylesFunc(func(sc style.Scope) diff.Styles {
			st := diff.StylesFor(sc, look)
			st.Match, st.MatchCurrent = match, current
			return st
		})
	}
	return m.differs[at]
}

// fromEnd reports whether a preview of what came back has its last lines.
func (m *Model) fromEnd(t *Tool) bool {
	switch m.opts.From {
	case Head:
		return false
	case Tail:
		return true
	case Either:
	}
	return t.Kind == Run || t.Kind == Delegate || !t.Status.Ended()
}

func hunks(files []diff.File) (n int) {
	for i := range files {
		n += max(len(files[i].Hunks), 1)
	}
	return n
}

// commandWidth returns how wide the column with a command is at most in w columns. It's beside
// the tool's name, and has the same place whether all of the command shows or only its first
// line.
func (m *Model) commandWidth(t *Tool, w int) int {
	button := 0
	if w >= narrow {
		button = m.copyWidth()
	}
	w = max(w-m.leadWidth()-m.method.StringWidth(clean(t.Name))-1, 1)
	if w-noteRoom < noteRoom {
		return max(w-button, 1)
	}
	return w - noteRoom
}

// copyWidth returns how wide the button that copies something is, with what it says after.
func (m *Model) copyWidth() int {
	st := m.laid.st
	return max(m.method.StringWidth(st.Copy.Text), m.method.StringWidth(st.Copied.Text))
}

// spills reports whether a command has more than a line.
func (m *Model) spills(t *Tool, w int) bool {
	return t.Kind == Run && (strings.Contains(strings.TrimRight(t.Arg, "\n"), "\n") || m.method.StringWidth(t.Arg) > m.commandWidth(t, w))
}

// noteRoom is how much of a line is left for how a call went, how long it took, and the button
// that copies it.
const noteRoom = 24

// textSegs adds what shows of a text that's w columns wide.
func (m *Model) textSegs(v *view, text string, h syntax.Highlighter, num, w int, d Detail, tail bool) {
	text = strings.TrimRight(text, "\n")
	if text == "" {
		return
	}
	lines := strings.Count(text, "\n") + 1
	if num > 0 {
		w -= numberWidth(num + lines - 1)
	}
	w = max(w, 1)
	limit := max(m.opts.Lines, 1)
	if d >= Full || lines <= limit+1 {
		if v.text == nil {
			v.text = newFlow(h)
		}
		v.text.set(text)
		rows := v.text.rows(w, m.method)
		if d >= Full || rows <= limit+1 {
			v.add(seg{kind: outputSeg, rows: rows, flow: v.text, num: num})
			return
		}
	}
	// Only the lines that can show are read, however many there are.
	part, before := firstLines(text, limit), 0
	if tail {
		part = lastLines(text, limit)
		before = lines - strings.Count(part, "\n") - 1
	}
	if v.cut == nil {
		v.cut = newFlow(h)
	}
	v.cut.set(part)
	rows := v.cut.rows(w, m.method)
	show := min(rows, limit)
	if num > 0 {
		num += before
	}
	if tail {
		v.add(seg{kind: moreSeg, rows: 1, more: before + v.cut.at(rows-show).Line, over: true})
		v.add(seg{kind: outputSeg, rows: show, flow: v.cut, from: rows - show, num: num, first: before})
		return
	}
	v.add(seg{kind: outputSeg, rows: show, flow: v.cut, num: num})
	v.add(seg{kind: moreSeg, rows: 1, more: lines - v.cut.at(show-1).Line - 1})
}

// numberWidth returns how wide the numbers up to n are, with the space after them.
func numberWidth(n int) int { return len(strconv.Itoa(n)) + 1 }

func firstLines(s string, n int) string {
	at := 0
	for range n {
		i := strings.IndexByte(s[at:], '\n')
		if i < 0 {
			return s
		}
		at += i + 1
	}
	return s[:at-1]
}

func lastLines(s string, n int) string {
	at := len(s)
	for range n {
		i := strings.LastIndexByte(s[:at], '\n')
		if i < 0 {
			return s
		}
		at = i
	}
	return s[at+1:]
}

// picture adds a picture that's at most w columns wide and h rows tall. In no rows, it's only
// what it's called.
func (v *view) picture(pic *picture.Picture, w, h int) {
	if pic == nil {
		return
	}
	if h <= 0 {
		v.add(seg{kind: imageSeg, rows: 1, pic: pic})
		return
	}
	size := image.Pt(40*cellW, h*cellH)
	switch img := pic.Image(); {
	case img != nil:
		size = img.Bounds().Size()
	case pic.Err() != nil:
		size.Y = cellH // for what went wrong
	default:
		v.waits = true
	}
	cols, rows := fitted(size, w, h)
	v.add(seg{kind: imageSeg, rows: rows, cols: cols, pic: pic})
}

// fitted returns how many cells a picture of a size takes in at most w columns and h rows.
func fitted(size image.Point, w, h int) (cols, rows int) {
	if size.X <= 0 || size.Y <= 0 {
		return 1, 1
	}
	scale := min(1, float64(w*cellW)/float64(size.X), float64(h*cellH)/float64(size.Y))
	cols = int(float64(size.X)*scale/cellW + 0.5)
	rows = int(float64(size.Y)*scale/cellH + 0.5)
	return min(max(cols, 1), max(w, 1)), min(max(rows, 1), h)
}

// foldable reports whether there's something of part i to unfold or to fold.
func (m *Model) foldable(e *Entry, i int) bool {
	p := e.parts[i]
	switch p.kind {
	case reasoningPart:
		return p.text != ""
	case toolPart:
		_, n := e.group(i)
		t := p.tool
		return n > 1 || m.has(p) || m.spills(t, m.room(e, m.laid.w))
	case textPart, imagePart, noticePart, widgetPart:
	}
	return false
}

// partial reports whether some of a part that could show doesn't.
func (m *Model) partial(e *Entry, i int) bool {
	p := e.parts[i]
	switch p.kind {
	case reasoningPart:
		return m.reasoning(p) < Preview || m.viewOf(p).cuts()
	case toolPart:
		if m.detail(p) < Preview || len(p.tool.Diff) > 0 && m.diffs(p) == Brief {
			return true
		}
		return m.viewOf(p).cuts()
	case textPart, imagePart, noticePart, widgetPart:
	}
	return false
}

// cuts reports whether there are lines that don't show.
func (v *view) cuts() bool {
	for i := range v.segs {
		if v.segs[i].kind == moreSeg {
			return true
		}
	}
	return false
}

// clean returns s, which can come from anywhere, for a line.
func clean(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	return safe.Line(strings.ReplaceAll(s, "\t", " "))
}

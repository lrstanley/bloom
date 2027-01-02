// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package diff

import (
	"path"
	"strconv"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/drawfocus"
	textfit "bloomfx.dev/petals/internal/fit"
	"bloomfx.dev/petals/internal/safe"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	// numbersFrom is how many columns the lines need for the numbers to be beside them.
	numbersFrom = 24
	// stickyFrom is how many rows the view needs for the headers to stay in sight.
	stickyFrom = 6
	// signWide is how wide the sign of a line is, with the space after it.
	signWide = 2
)

// Layout implements [bloom.Child]. It lays out the rows in sight, however many there are.
//
// It keeps what it worked out about the files, to draw the next frame faster. It doesn't
// change the view otherwise. The handlers it makes do, when they run.
func (v *View) Layout(ctx bloom.Context) bloom.Child {
	st := v.restyled(ctx)
	frame := st.Frame
	if drawfocus.Shown(ctx, v.Focused(), v.focus) {
		frame = st.FrameFocused
	}
	wide := v.splits(ctx.Width())
	var inner bloom.Child = bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		return v.body(ctx, st, wide, bloom.Size{W: ctx.Width(), H: ctx.Height()})
	})
	switch {
	case len(v.files) > 0:
	case v.empty != nil:
		inner = v.empty
	default:
		inner = bloom.Centered(bloom.Text("No changes").Style(st.Note))
	}
	edged := frame.GetBorderRightSize() > 0
	var bar bloom.Child
	if !v.noScrollbar && len(v.files) > 0 {
		bars := st.Scrollbar
		if !style.HasColor(bars.ThumbStyle.GetForeground()) {
			bars.ThumbStyle = bars.ThumbStyle.Foreground(frame.GetBorderTopForeground())
		}
		bar = bloom.ScrollbarOf(v.TextID()).Style(bars).HoverStyle(st.ScrollbarHover)
		if !edged {
			inner = bloom.Row(bloom.Fill(inner), bloom.Fixed(1, bar))
		}
	}
	title, info := v.head(st)
	topped := frame.GetBorderTopSize() > 0
	if (title != "" || info != "") && !topped {
		inner = bloom.Column(bloom.Fixed(1, bloom.Row(
			bloom.Fill(bloom.Text(title).Style(st.Title).Truncate()),
			bloom.Auto(bloom.Text(info).Style(st.Info).NoWrap()).Collapsible(1),
		).Gap(1)), bloom.Fill(inner))
	}
	node := bloom.Box(frame, inner).ID(v.id)
	if v.focus != nil {
		node = node.Keys(v.handlers()...).Focusable()
	} else if v.focused {
		node = node.Keys(v.handlers()...)
	}
	if topped {
		edge := lipgloss.NewStyle().Background(frame.GetBorderTopBackground())
		if title != "" {
			node = node.Edge(bloom.Top, bloom.Start, bloom.Text(" "+title+" ").Style(style.Onto(st.Title, edge)).Truncate())
		}
		if info != "" {
			node = node.Edge(bloom.Top, bloom.End, bloom.Text(" "+info+" ").Style(style.Onto(st.Info, edge)).NoWrap())
		}
	}
	if bar != nil && edged {
		node = node.Edge(bloom.Right, bloom.Stretch, bar)
	}
	return node
}

// restyled returns the styles for ctx, and has the lines drawn in them.
func (v *View) restyled(ctx bloom.Context) *Styles {
	sc := ctx.Theme()
	var st *Styles
	if v.shared != nil {
		st, _ = v.shared.On(sc)
	} else {
		st = v.styles.Ref(ctx)
	}
	if d := &v.drawn; d.sc != sc || d.st != st {
		d.st, d.sc = st, sc
		clear(d.marks.made)
	}
	return st
}

// head returns the title and the info.
func (v *View) head(st *Styles) (title, info string) {
	if v.noTitle {
		return "", ""
	}
	title, info = safe.Line(v.title), safe.Line(v.info)
	if len(v.files) == 0 {
		return title, info
	}
	switch {
	case title != "":
	case len(v.files) == 1:
		title = names(&v.files[0].File)
	default:
		title = strconv.Itoa(len(v.files)) + " files"
	}
	if info == "" {
		added, removed := 0, 0
		for i := range v.files {
			added, removed = added+v.files[i].added, removed+v.files[i].removed
		}
		info = stat(st, added, removed)
	}
	return title, info
}

// names returns the name of a file, or both if it has another one now.
func names(f *File) string {
	if s := f.Status(); s == Renamed || s == Copied {
		return safe.Line(f.Old) + " → " + safe.Line(f.New)
	}
	return safe.Line(f.Name())
}

// stat returns how many lines were added and removed.
func stat(st *Styles, added, removed int) string {
	var parts []string
	if added > 0 {
		parts = append(parts, st.Added.Stat.Render("+"+strconv.Itoa(added)))
	}
	if removed > 0 {
		parts = append(parts, st.Removed.Stat.Render("−"+strconv.Itoa(removed)))
	}
	return strings.Join(parts, " ")
}

// columns returns how wide each side is when the text has w columns, and how many more
// columns go before the numbers on the left. each is how many numbers there are beside a
// line, room how wide the text is, and wrapped what its lines are wrapped to, or 0.
func (v *View) columns(w int, split bool) (side, odd, each, room, wrapped int) {
	// Each side has the same width, so that both can be scrolled as far. If there's a column
	// more, it goes before the numbers on the left.
	side, each = w, 2
	if split {
		side, odd, each = max((w-1)/2, 0), (w-1)&1, 1
		if w == 0 {
			odd = 0
		}
	}
	numbers := v.gutter(each)
	if v.noNumbers || w > 0 && side-numbers-signWide < numbersFrom {
		each = 0
		numbers = v.gutter(each)
	}
	room = side - numbers - signWide
	if v.carets(split) {
		room-- // a viewport keeps the last one for its caret
	}
	if v.wrap && w > 0 {
		wrapped = max(room, 1)
	}
	return side, odd, each, room, wrapped
}

// body lays out the lines, and the headers over them, in a size.
func (v *View) body(ctx bloom.Context, st *Styles, split bool, in bloom.Size) bloom.Child {
	w, h := in.W, in.H
	side, odd, each, room, columns := v.columns(w, split)
	t := v.table(split, columns, ctx.WidthMethod())
	if size := (bloom.Size{W: w, H: h}); t.size != size || t.columns != room {
		t.size, t.columns = size, room
		// When the text of a viewport changes size, it scrolls to keep what's selected in sight. The
		// other side wouldn't, so they start over.
		for i := range t.cols {
			if v.carets(split) {
				was := t.cols[i].buf
				t.cols[i].buf = v.buffer()
				t.cols[i].buf.Restore(was.Snapshot())
			}
		}
	}
	top := v.row(t)
	if h == 0 {
		h = t.rows
	}
	var base bloom.Child
	if split {
		base = bloom.Row(
			bloom.Fixed(side+odd, v.lines(t, top, h, before, each, odd)),
			bloom.Fixed(1, bloom.Rule(lipgloss.NormalBorder()).Vertical().Style(st.Divider)),
			bloom.Fixed(side, v.lines(t, top, h, after, each, 0)),
		)
	} else {
		base = v.lines(t, top, h, after, each, 0)
	}
	// A header goes across both sides, so it's drawn over the space that each leaves for it.
	var layers []bloom.LayerNode
	add := func(y int, it *item) {
		id := bloom.ID(v.partID(it.file, it.part)) + "/row"
		if it.kind == noteRow {
			id += "/note"
		}
		// A header would be selected after the lines, and not among them.
		layers = append(layers, bloom.Layer(v.across(it, st)).ID(id).Unselectable().
			Anchor(bloom.Start, bloom.Start).Offset(0, y).Size(w, 1).On(v.wheel(ctx)))
	}
	stuck := v.stuck(t, top)
	for y, i := range stuck {
		add(y, &t.items[i])
	}
	if first := top + len(stuck); first < t.rows {
		for i := t.at(first); i < len(t.items) && t.items[i].row < top+h; i++ {
			if it := &t.items[i]; it.kind.spans() {
				add(it.row-top, it)
			}
		}
	}
	return bloom.Overlay(base, layers...)
}

// partID returns the ID of the header of a part of a file.
func (v *View) partID(file, part int) string {
	return string(v.id) + "/" + strconv.Itoa(file) + "." + strconv.Itoa(part)
}

// sticks reports whether headers stay in sight above their lines.
func (v *View) sticks(t *table) bool { return !v.noSticky && v.shared == nil && t.size.H >= stickyFrom }

// stuck returns the headers that stay in sight while the first row is top.
func (v *View) stuck(t *table, top int) (items []int) {
	if !v.sticks(t) || top >= t.rows {
		return nil
	}
	if it := &t.items[t.at(top)]; v.headed() && it.kind != fileRow {
		items = append(items, t.search(it.file, -1))
	}
	if row := top + len(items); row < t.rows {
		if it := &t.items[t.at(row)]; it.kind == codeRow {
			if head := t.search(it.file, it.part); t.items[head].kind.spans() {
				items = append(items, head)
			}
		}
	}
	return items
}

// gutter returns how wide the numbers beside a line are, if there are n of them.
func (v *View) gutter(n int) int { return n*(v.digits+1) + 1 }

// lines returns the viewport of a side, or that of both. It shows h rows, from row top.
func (v *View) lines(t *table, top, h, side, each, odd int) bloom.ViewportNode {
	d, col := &v.drawn, t.col(side)
	st := d.st
	wrap := bloom.WrapNone
	if t.wrap > 0 {
		wrap = bloom.WrapWords
	}
	wide := odd + v.gutter(each)
	at := t.scrolled(side, top)
	at.X = v.x
	vp := bloom.Viewport(col.buf).ID(v.sideID(side)).At(at).Wrap(wrap).Style(st.Text).Unprintable(st.Unprintable).
		Marks(func(line int, text string) []bloom.Mark { return v.marks(t, line, side, text) }).
		LineStyle(func(line int) lipgloss.Style { return v.line(t, t.item(side, line), side) }).
		LineEnd(func(line, width int) string { return v.lineEnd(t, line, side, width) }).
		Folds(col.hide).
		Insets(col.spaces, func(i int) bloom.Child { return v.space(t, side, i, top, h, wide+signWide) }).
		SelectionText(func(from, to bloom.Pos) string { return t.textIn(side, from, to) })
	if v.shared == nil {
		vp = vp.OnScroll(func(p bloom.ViewportPos) tea.Cmd { return v.scroll(t.top(side, p), p.X) })
	}
	if v.carets(t.split) {
		vp = vp.Caret(&t.sel[side]).OnCaret(func(sel bloom.Range) tea.Cmd {
			t.sel[1-side] = bloom.Range{}
			return v.clicked(t.item(side, sel.Head.Line))
		})
	}
	of := func(line int) (it *item, s *SideStyles, look lipgloss.Style) {
		if it = t.item(side, line); it == nil || it.kind != codeRow {
			return nil, nil, look
		}
		return it, st.side(t.opOf(it, side)), v.line(t, it, side)
	}
	vp = vp.Gutter(wide, func(at bloom.GutterRow) string {
		it, s, line := of(at.Line)
		if it == nil {
			return ""
		}
		look := st.Number
		if s != nil {
			look = s.Number
		}
		var b strings.Builder
		b.WriteString(strings.Repeat(" ", odd))
		for i := range each {
			c := &it.cells[i]
			if each == 1 {
				c = &it.cells[side]
			}
			n := ""
			if c.number > 0 && !at.Continued {
				n = strconv.Itoa(c.number)
			}
			b.WriteString(strings.Repeat(" ", max(v.digits+1-len(n), 0)) + n)
		}
		b.WriteByte(' ')
		return style.Onto(look, line).Render(b.String())
	})
	return vp.Gutter(signWide, func(at bloom.GutterRow) string {
		it, s, line := of(at.Line)
		switch {
		case it == nil:
			return ""
		case s == nil || !s.SignRows && at.Continued:
			return line.Render(strings.Repeat(" ", signWide))
		}
		return style.Onto(s.SignStyle, line).Render(s.Sign + strings.Repeat(" ", max(signWide-t.method.StringWidth(s.Sign), 0)))
	})
}

// space returns what's in space i between the lines of a side, for the rows in sight, which
// are h from top on. It's empty where a header goes, and otherwise filled.
func (v *View) space(t *table, side, i, top, h, gutter int) bloom.Child {
	col := t.col(side)
	at, it := col.at[i], &t.items[col.at[i].item]
	if it.kind.spans() {
		return nil
	}
	skip := max(top-at.row, 0)
	rows := max(min(at.row+col.spaces[i].Rows, top+h)-at.row-skip, 0)
	fill := bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		return bloom.Text(strings.TrimSuffix(strings.Repeat(v.blank(gutter, ctx.Width(), t.method)+"\n", rows), "\n")).NoWrap()
	})
	return bloom.Column(bloom.Fixed(skip, nil), bloom.Fixed(rows, fill)).
		On(on.Click(func() tea.Cmd {
			t.sel = [2]bloom.Range{}
			return v.clicked(it)
		}))
}

// blank returns a row where there's no line, which is filled after the gutter.
func (v *View) blank(gutter, width int, method ansi.Method) string {
	st := v.drawn.st
	gutter = min(gutter, width)
	return st.Blank.Render(strings.Repeat(" ", gutter) + v.hatch(width-gutter, method))
}

// hatch returns what fills columns without a line.
func (v *View) hatch(width int, method ansi.Method) string {
	h := v.drawn.st.Hatch
	if h == "" {
		h = " "
	}
	return textfit.Clip(strings.Repeat(h, width), width, "", method)
}

// lineEnd returns what's after the end of a line: that the text ends without a newline, or
// what fills the row that stands for a side without lines.
func (v *View) lineEnd(t *table, line, side, width int) string {
	it, st := t.item(side, line), v.drawn.st
	if it == nil || it.kind != codeRow || width <= 0 {
		return ""
	}
	look := v.line(t, it, side)
	if !t.split {
		side = it.side()
	}
	if it.cells[side].number == 0 {
		return st.Blank.Render(v.hatch(width, t.method))
	}
	if !v.files[it.file].unended(it, side) {
		return ""
	}
	return style.Onto(st.Note, look).Render(ansi.Truncate("  no newline at the end", width, "…"))
}

// clicked goes to the hunk of an item that was clicked.
func (v *View) clicked(it *item) tea.Cmd {
	if v.focus == nil {
		v.focused = true
	}
	if it != nil {
		if at, ok := v.placeOf(it); ok {
			was := v.at
			v.at = at
			return v.moved(was)
		}
	}
	return nil
}

// wheel scrolls the lines for something that's drawn over them.
func (v *View) wheel(ctx bloom.Context) on.Handler {
	return on.Scroll(func(dx, dy int) tea.Cmd {
		if v.shared != nil {
			return on.Pass
		}
		step, t, x := ctx.WheelStep(), v.rows(), v.x
		row := v.row(t)
		cmd := v.scroll(row+dy*step, x+dx*step)
		if v.row(t) == row && v.x == x {
			return on.Pass
		}
		return cmd
	})
}

// across returns a header, which goes across both sides.
func (v *View) across(it *item, st *Styles) bloom.Child {
	switch it.kind {
	case fileRow:
		return v.fileHead(it, st)
	case hunkRow:
		return v.hunkHead(it, st)
	case gapRow:
		return v.gapHead(it, st)
	case noteRow:
		return bloom.Box(lipgloss.NewStyle(), bloom.Text("   "+note(&v.files[it.file].File)).Style(st.Note).Truncate())
	case codeRow:
	}
	return nil
}

// note says what happened to a file without hunks.
func note(f *File) string {
	switch s := f.Status(); {
	case f.Binary:
		return "binary file"
	case s == Renamed || s == Copied:
		return s.String() + " without other changes"
	case f.OldMode != f.NewMode && s == Modified:
		return "mode changed from " + safe.Line(f.OldMode) + " to " + safe.Line(f.NewMode)
	case s == Created || s == Deleted:
		return "empty file"
	}
	return "no changes"
}

// header returns a row with a marker, a sign to fold it, what it says, and what's at the
// other end.
func (v *View) header(at At, look, current lipgloss.Style, name bloom.SlotNode, rest ...bloom.Child) bloom.Child {
	st := v.drawn.st
	marker := " "
	if at == v.at {
		look, marker = current, st.Marker
	}
	fold := st.FoldOpen
	if v.Folded(at) {
		fold = st.FoldClosed
	}
	kids := []bloom.Child{
		bloom.Fixed(1, bloom.Text(marker).Style(st.MarkerStyle)),
		bloom.Fixed(2, bloom.Text(fold).Style(st.Fold)),
		name,
	}
	if v.badge != nil {
		if b := v.badge(at); b != nil {
			rest = append(rest, bloom.Auto(b).Collapsible(2), bloom.Fixed(1, nil).Collapsible(2))
		}
	}
	for i := range v.actions {
		if v.has(&v.actions[i], at) {
			rest = append(rest, bloom.Auto(v.button(i, at, st)).Collapsible(1))
		}
	}
	if len(rest) > 0 {
		kids = append(kids, bloom.Fixed(1, nil))
	}
	row := bloom.Box(look, bloom.Row(append(kids, rest...)...))
	if v.shared != nil {
		return row // what a [Flow] is in doesn't know that it got shorter
	}
	return row.On(on.Click(func() tea.Cmd {
		was := v.at
		v.Fold(at, !v.Folded(at))
		v.at = v.near(at)
		return v.moved(was)
	}))
}

func (v *View) hunkHead(it *item, st *Styles) bloom.Child {
	at := At{it.file, it.hunk()}
	h := &v.files[at.File].Hunks[at.Hunk]
	n := &v.files[at.File].sizes[at.Hunk]
	text := st.Range.Render("@@ -" + lineRange(h.Old, n.lines[before]) + " +" + lineRange(h.New, n.lines[after]) + " @@")
	if h.Section != "" {
		text += " " + st.Section.Render(safe.Line(h.Section))
	}
	var rest []bloom.Child
	if v.Folded(at) {
		rest = append(rest, bloom.Auto(bloom.Text(stat(st, n.added, n.removed)).NoWrap()).Collapsible(3), bloom.Fixed(1, nil).Collapsible(3))
	}
	return v.header(at, st.Hunk, st.HunkCurrent, bloom.Fill(bloom.Text(text).Truncate()).Min(12), rest...)
}

func (v *View) fileHead(it *item, st *Styles) bloom.Child {
	f := &v.files[it.file]
	at := At{it.file, -1}
	name := names(&f.File)
	text := bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		s, method := name, ctx.WidthMethod()
		if over := method.StringWidth(s) - ctx.Width(); over > 0 && ctx.Width() > 0 {
			s = method.TruncateLeft(s, over+1, "…") // the end of a path says more
		}
		dir, base := path.Split(s)
		t := bloom.Text(st.Dir.Render(dir) + st.Name.Render(base)).Truncate()
		if s != name {
			t = t.Tooltip(name)
		}
		return t
	})
	var rest []bloom.Child
	put := func(s string, drop int) {
		if s != "" {
			rest = append(rest, bloom.Auto(bloom.Text(s).NoWrap()).Collapsible(drop), bloom.Fixed(1, nil).Collapsible(drop))
		}
	}
	if s := f.Status(); s != Modified {
		put(st.Status.Render(s.String()), 2)
	}
	put(stat(st, f.added, f.removed), 3)
	return v.header(at, st.File, st.FileCurrent, bloom.Fill(text).Min(12), rest...)
}

func (v *View) gapHead(it *item, st *Styles) bloom.Child {
	i := it.part / 2
	_, _, n, known := v.files[it.file].gap(i)
	open := known && v.openGap(it.file, i)
	sign, text := st.GapSign, " unchanged lines"
	if open {
		sign = st.FoldOpen
	}
	if n == 1 {
		text = " unchanged line"
	}
	t := bloom.Text(" " + sign + " " + strconv.Itoa(n) + text).Style(st.Gap).Truncate()
	if !known || v.shared != nil {
		return t
	}
	return bloom.Box(lipgloss.NewStyle(), t.HoverStyle(st.GapHover)).On(on.Click(func() tea.Cmd {
		set(v.open, v.gapOf(it.file, i), !open)
		v.changed()
		return nil
	}))
}

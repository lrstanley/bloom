// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package hex

import (
	"image"
	"strconv"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/drawfocus"
	"bloomfx.dev/petals/internal/safe"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const (
	// unlimited is the room of a view without a limit to it, as when a [bloom.Scroll]
	// measures what's in it.
	unlimited = 1 << 15
	// perBlock is how many bytes there are between wider spaces.
	perBlock = 8
	// offsetDigits is how many digits an offset has at least, and offsetGap what's after it.
	offsetDigits, offsetGap = 8, 2
	// paneGap is what's between the panes: a line, and a space on each side.
	paneGap = 3
	// inspectorMin and inspectorMax are how wide the inspector is, and inspectorGap what's
	// before it.
	inspectorMin, inspectorMax, inspectorGap = 30, 40, 3
)

// follow is how the next frame scrolls to the cursor.
type follow uint8

const (
	stay   follow = iota
	near          // as little as needed
	center        // into the middle, unless it's in sight
)

// drawn is how the view was last laid out, for the handlers.
type drawn struct {
	plan

	top    int // the offset of the first byte in sight
	rows   int // how many rows are in sight
	follow follow
	roomy  bool // there's room for the inspector
}

// plan is where the parts of a row are.
type plan struct {
	cols  int // how many bytes it has
	group int
	each  int // how many digits a byte has
	// offset is how wide the offset is, or 0 if it's left out. digits is where that pane
	// starts, and text where the other does, or -1.
	offset, digits, text int
	w                    int
}

// pos returns where a byte of a row is in the pane with the digits.
func (p *plan) pos(i int) int { return i*p.each + i/p.group + i/perBlock }

// plan returns what fits in w columns. The offsets go first if there's too little room, and
// then the characters.
func (v *View) plan(w int) plan {
	offset := max(len(strconv.FormatUint(v.base+uint64(max(len(v.data)-1, 0)), 16)), offsetDigits) //nolint:gosec // it's not negative
	p := plan{group: v.group, each: 2}
	if v.format == Binary {
		p.each = 8
	}
	least := 8 / p.each
	for _, full := range [...]struct{ offset, text bool }{{true, true}, {false, true}, {false, false}} {
		for p.cols = v.columns; p.cols > 0; {
			p.offset, p.digits, p.text = 0, 0, -1
			if full.offset {
				p.offset, p.digits = offset, offset+offsetGap
			}
			p.w = p.digits + p.pos(p.cols-1) + p.each
			if full.text && !v.noText {
				p.text = p.w + paneGap
				p.w = p.text + p.cols
			}
			if p.w <= w && (p.cols >= min(least, v.columns) || !full.text) {
				return p
			}
			next := 0 // the largest power of two below it
			for n := 1; n < p.cols; n *= 2 {
				next = n
			}
			p.cols = next
		}
	}
	p.cols, p.w = 1, p.each
	return p
}

// total returns how many rows there are.
func (v *View) total(cols int) int { return (len(v.data) + cols - 1) / cols }

// address returns an offset as it's shown.
func (v *View) address(off int) string {
	return "0x" + strconv.FormatUint(v.base+uint64(off), 16) //nolint:gosec // it's not negative
}

// place scrolls to where the next frame is, for a plan with rows in sight.
func (v *View) place(p plan, rows int) {
	d := &v.drawn
	row, cur := d.top/p.cols, v.at/p.cols
	switch {
	case d.follow == stay, cur >= row && cur < row+rows:
	case d.follow == center:
		row = cur - rows/2
	default:
		row = max(min(row, cur), cur-rows+1)
	}
	if d.follow == center {
		d.follow = near
	}
	row = max(min(row, v.total(p.cols)-rows), 0)
	d.plan, d.rows = p, rows
	if d.top/p.cols != row || row == 0 {
		d.top = row * p.cols // otherwise, it's kept for when the rows are as long as before
	}
}

// Layout implements [bloom.Child]. It lays out the rows in sight, however much data there is.
//
// It remembers where the bytes are, for the handlers it makes. It doesn't change the view
// otherwise. The handlers do, when they run.
func (v *View) Layout(ctx bloom.Context) bloom.Child {
	st := v.styles.Ref(ctx)
	focused := drawfocus.Shown(ctx, v.Focused(), v.focus)
	frame := st.Frame
	if focused {
		frame = st.FrameFocused
	}
	title, info := v.head()
	topped := frame.GetBorderTopSize() > 0
	headed := (title != "" || info != "") && !topped
	edged := frame.GetBorderRightSize() > 0
	find := v.findBar(st)

	room := func(all, taken int) int {
		if all <= 0 || all >= unlimited {
			return unlimited
		}
		return max(all-taken, 1)
	}
	around := frame.GetVerticalFrameSize()
	for _, row := range [...]bool{headed, v.ruler, find != nil} {
		if row {
			around++
		}
	}
	w, h := room(ctx.Width(), frame.GetHorizontalFrameSize()), room(ctx.Height(), around)

	var inner, bar bloom.Child
	switch {
	case len(v.data) > 0:
		inner, bar = v.body(ctx, st, frame, image.Pt(w, h), focused)
	case v.empty != nil:
		inner = v.empty
	default:
		inner = bloom.Centered(bloom.Text("No data").Style(st.Empty))
	}
	if headed || find != nil {
		var rows []bloom.Child
		if headed {
			rows = append(rows, bloom.Fixed(1, bloom.Row(
				bloom.Fill(bloom.Text(title).Style(st.Title).Truncate()),
				bloom.Auto(bloom.Text(info).Style(st.Info).NoWrap()).Collapsible(1),
			).Gap(1)))
		}
		if rows = append(rows, bloom.Fill(inner)); find != nil {
			rows = append(rows, bloom.Fixed(1, find))
		}
		inner = bloom.Column(rows...)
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

// body returns the bytes in size, with what's beside them, and the scrollbar if that goes on
// the border.
func (v *View) body(ctx bloom.Context, st *Styles, frame lipgloss.Style, size image.Point, focused bool) (inner, bar bloom.Child) {
	edged, w := frame.GetBorderRightSize() > 0, size.X
	if !v.noScrollbar && !edged {
		w--
	}
	p := v.plan(w - inspectorGap - inspectorMin)
	v.drawn.roomy = p.offset > 0 && (p.cols >= min(perBlock, v.columns) || p.each > 2)
	inspect := v.inspect && v.drawn.roomy
	if !inspect {
		p = v.plan(w)
	}
	v.place(p, size.Y)

	grid := bloom.Drawable(v.painter(st, focused)).ID(v.id.Sub("grid")).On(on.Drag(v.onDrag), on.Scroll(func(_, dy int) tea.Cmd { return v.onWheel(dy * ctx.WheelStep()) }))
	kids := []bloom.Child{bloom.Fixed(p.w, grid)}
	if !v.noScrollbar {
		bars := st.Scrollbar
		if !style.HasColor(bars.ThumbStyle.GetForeground()) {
			bars.ThumbStyle = bars.ThumbStyle.Foreground(frame.GetBorderTopForeground())
		}
		bar = bloom.Scrollbar(v.total(p.cols), v.drawn.rows, v.drawn.top/p.cols).Style(bars).HoverStyle(st.ScrollbarHover).
			OnScroll(func(row int) tea.Cmd { v.scroll(row); return nil })
		if !edged {
			kids = append(kids, bloom.Fixed(1, bar))
		}
	}
	if inspect {
		rule := bloom.Rule(lipgloss.Border{Left: st.Rule}).Vertical().Style(st.RuleStyle)
		kids = append(kids, bloom.Fixed(1, nil), bloom.Fixed(1, rule), bloom.Fixed(1, nil),
			bloom.Fixed(min(w-p.w-inspectorGap, inspectorMax), v.inspector))
	}
	return bloom.Row(kids...), bar
}

// head returns the title and the info.
func (v *View) head() (title, info string) {
	if v.noTitle {
		return "", ""
	}
	title, info = safe.Line(v.title), safe.Line(v.info)
	if info != "" || len(v.data) == 0 {
		return title, info
	}
	// As in the inspector, what's selected is in the range that it starts in.
	at, where := v.at, ""
	if from, to, ok := v.Selection(); ok {
		at, where = from, strconv.Itoa(to-from)+" bytes from "
		if to-from == 1 {
			where = "1 byte from "
		}
	}
	where += v.address(at)
	if r, ok := v.RangeAt(at); ok && r.Label != "" {
		where = safe.Line(r.Label) + " · " + where
	}
	return title, where
}

// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package terminal

import (
	"fmt"
	"image"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// cell is how large a cell is said to be, in pixels. The size of those that the user has isn't
// known.
var cell = image.Pt(10, 20)

// The methods here are what the program around a run has it do. They don't wait for that.

// key sends a key. What's typed shows at the end, so it also scrolls there.
func (r *run) key(k tea.KeyMsg) {
	r.do(func(w *worker) {
		if _, ok := k.(tea.KeyPressMsg); ok {
			w.bottom()
		}
		w.em.Key(k)
	})
}

// send sends text as it is.
func (r *run) send(text string) {
	r.do(func(w *worker) {
		w.bottom()
		w.typed.add([]byte(text))
	})
}

// paste sends text as if it were typed, or as the clipboard's if the program tells those apart.
func (r *run) paste(text string) {
	r.do(func(w *worker) {
		if text == "" {
			return
		}
		w.bottom()
		text = pasted(text)
		if w.now().Modes.Paste {
			text = ansi.BracketedPasteStart + text + ansi.BracketedPasteEnd
		}
		w.typed.add([]byte(text))
	})
}

// pasted returns text without what could end the paste, or do anything else than typing could,
// and with the enter key in place of line feeds.
func pasted(text string) string {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\r"), "\n", "\r")
	return strings.Map(func(r rune) rune {
		if r != '\r' && r != '\t' && (r < 0x20 || r >= 0x7f && r < 0xa0) {
			return -1
		}
		return r
	}, text)
}

// focus tells the program whether it has the focus.
func (r *run) focus(on bool) {
	r.do(func(w *worker) {
		switch {
		case !w.now().Modes.Focus:
		case on:
			w.typed.add([]byte(ansi.Focus))
		default:
			w.typed.add([]byte(ansi.Blur))
		}
	})
}

// colors sets what the program is told the colors to be.
func (r *run) colors(c Colors) {
	r.do(func(w *worker) {
		w.em.Colors(c)
		w.stale = true
		if s, ok := w.session.(Colored); ok {
			s.Colors(c)
		}
	})
}

// bottom scrolls to the end.
func (w *worker) bottom() {
	if w.now().Offset != 0 {
		w.scrollTo(0)
	}
}

// scrollTo scrolls up from the end by some rows.
func (w *worker) scrollTo(offset int) {
	st := w.now()
	offset = max(min(offset, st.History), 0)
	if offset == st.Offset {
		return
	}
	w.em.Scroll(offset)
	w.touch(time.Now())
	w.prompt = true
}

// scroll scrolls up by some rows, or down if it's negative.
func (r *run) scroll(by int) {
	r.do(func(w *worker) { w.scrollTo(w.now().Offset + by) })
}

// scrollTo puts a row of the history at the top.
func (r *run) scrollTo(row int) {
	r.do(func(w *worker) { w.scrollTo(w.now().History - row) })
}

// jump scrolls to the prompt above the first row in sight, or to the one below it.
func (r *run) jump(down bool) {
	r.do(func(w *worker) {
		st := w.now()
		top, to := st.History-st.Offset, -1
		for _, p := range st.Prompts {
			if !down && p.Row < top {
				to = p.Row
			}
			if down && p.Row > top && to < 0 {
				to = p.Row
			}
		}
		switch {
		case to >= 0:
			w.scrollTo(st.History - to)
		case down:
			w.scrollTo(0)
		}
	})
}

// selection is a part of the text, with rows counted from the first one in the history.
type selection struct {
	from, to image.Point // both are included, and to can be before from
	block    bool
}

// ordered returns the first cell and the last.
func (s selection) ordered() (from, to image.Point) {
	if before(s.to, s.from) {
		return s.to, s.from
	}
	return s.from, s.to
}

// columns returns the columns that are selected in a row, both included. ok is false if none
// are.
func (s selection) columns(row int) (from, to int, ok bool) {
	a, b := s.ordered()
	if row < a.Y || row > b.Y {
		return 0, 0, false
	}
	if s.block {
		return min(a.X, b.X), max(a.X, b.X), true
	}
	from, to = 0, 1<<20
	if row == a.Y {
		from = a.X
	}
	if row == b.Y {
		to = b.X
	}
	return from, to, true
}

// watch has the frames tell when what's selected isn't what it was. n tells selections apart,
// and is 0 for none.
func (r *run) watch(s selection, n uint64) {
	r.do(func(w *worker) {
		w.selected, w.selectedN = s, n
		if n != 0 {
			w.lines = w.edges()
		}
	})
}

// edges returns what's selected in the first row and in the last.
func (w *worker) edges() [2]string {
	from, to := w.selected.ordered()
	var out [2]string
	for i, row := range []int{from.Y, to.Y} {
		if a, b, ok := w.selected.columns(row); ok {
			b = min(b, w.size.X-1)
			out[i] = w.em.Text(image.Pt(min(a, b), row), image.Pt(b, row), false)
		}
	}
	return out
}

// verify ends the selection if other text is there now.
func (w *worker) verify() {
	if w.selectedN != 0 && w.edges() != w.lines {
		w.unselect, w.selectedN = w.selectedN, 0
	}
}

// watched reports whether the first row that's selected is in sight, or the last. The others
// are slow to read, so they're only looked at once that's needed.
func (w *worker) watched() bool {
	st := w.now()
	top := st.History - st.Offset
	in := func(row int) bool { return row >= top && row < top+w.size.Y }
	return in(w.selected.from.Y) || in(w.selected.to.Y)
}

// text returns what's in a selection. Unlike the others, it waits for that.
func (r *run) text(s selection) string {
	got := make(chan string, 1)
	r.do(func(w *worker) {
		if s == w.selected {
			w.verify()
			if w.selectedN == 0 { // other text is there now
				w.touch(time.Now()) // for a frame that tells
				got <- ""
				return
			}
		}
		from, to := s.ordered()
		if s.block {
			from.X, to.X = min(s.from.X, s.to.X), max(s.from.X, s.to.X)
		}
		got <- w.em.Text(from, to, s.block)
	})
	select {
	case text := <-got:
		return text
	case <-r.done:
		return ""
	}
}

// mouse is what a program knows of the mouse.
type mouse struct {
	at     image.Point
	button tea.MouseButton // that's down
}

// pointer sends an event of the mouse at a cell. For the wheel, lines is how many rows
// that usually scrolls by.
func (r *run) pointer(msg tea.MouseMsg, at image.Point, lines int) {
	r.do(func(w *worker) {
		st := w.now()
		at.X, at.Y = max(min(at.X, w.size.X-1), 0), max(min(at.Y, w.size.Y-1), 0)
		if wheel, ok := msg.(tea.MouseWheelMsg); ok && st.Modes.Mouse < MouseClick {
			if !st.Alt || !st.Modes.Wheel {
				return
			}
			k := tea.KeyPressMsg{Code: tea.KeyUp}
			if wheel.Button == tea.MouseWheelDown {
				k.Code = tea.KeyDown
			}
			for range lines {
				w.em.Key(k)
			}
			return
		}
		w.typed.add([]byte(w.mouse.encode(msg, at, st.Modes)))
	})
}

// encode returns what a program is sent for an event of the mouse at a cell, or "" if nothing.
func (m *mouse) encode(msg tea.MouseMsg, at image.Point, modes Modes) string {
	e := msg.Mouse()
	button, motion, release := e.Button, false, false
	moved := at != m.at
	m.at = at
	switch msg.(type) {
	case tea.MouseClickMsg:
		m.button = button
	case tea.MouseReleaseMsg:
		release = true
		if button == tea.MouseNone { // as from terminals that don't tell
			button = m.button
		}
		m.button = tea.MouseNone
		if modes.Mouse < MouseClick {
			return ""
		}
	case tea.MouseMotionMsg:
		motion = true
		if !moved || modes.Mouse < MouseDrag || modes.Mouse == MouseDrag && m.button == tea.MouseNone {
			return ""
		}
		button = m.button
	case tea.MouseWheelMsg:
		if modes.Mouse < MouseClick {
			return ""
		}
	}
	if modes.Mouse == MouseOff {
		return ""
	}
	shift, alt, ctrl := e.Mod.Contains(tea.ModShift), e.Mod.Contains(tea.ModAlt), e.Mod.Contains(tea.ModCtrl)
	if modes.Mouse == MousePress {
		shift, alt, ctrl = false, false, false
	}
	sgr := modes.Encoding == EncodingSGR || modes.Encoding == EncodingPixels
	if release && !sgr {
		button = tea.MouseNone // which is how these write a release
	}
	b := ansi.EncodeMouseButton(button, motion, shift, alt, ctrl)
	if b == 0xff {
		return ""
	}
	switch modes.Encoding {
	case EncodingSGR:
		return ansi.MouseSgr(b, at.X, at.Y, release)
	case EncodingPixels:
		return ansi.MouseSgr(b, at.X*cell.X+cell.X/2, at.Y*cell.Y+cell.Y/2, release)
	case EncodingURXVT:
		return fmt.Sprintf("\x1b[%d;%d;%dM", int(b)+32, at.X+1, at.Y+1)
	case EncodingUTF8:
		if at.X > 2014 || at.Y > 2014 {
			return ""
		}
		return "\x1b[M" + string([]rune{rune(b) + 32, rune(at.X + 33), rune(at.Y + 33)}) //nolint:gosec // They're limited.
	case EncodingX10:
		if at.X > 222 || at.Y > 222 {
			return ""
		}
	}
	return ansi.MouseX10(b, at.X, at.Y)
}

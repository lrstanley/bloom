// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package editor

import (
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	tea "charm.land/bubbletea/v2"
)

func (p *page) wheel(rows int) {
	b := tea.MouseWheelDown
	if rows < 0 {
		b, rows = tea.MouseWheelUp, -rows
	}
	for range rows {
		p.run(p.ui.View(p.e).OnMouse(tea.MouseWheelMsg{X: 10, Y: 3, Button: b}))
	}
	p.draw()
}

func TestScrollMovesCaret(t *testing.T) {
	t.Parallel()
	p := newPage(t, 40, 11, strings.Repeat("abcdef\n", 100))
	p.e.Status(false).ScrollMargin(2).View().HideScrollbar(true)
	p.e.Go(bloom.Pos{Line: 1, Col: 4})
	at := func(what string, line int) {
		t.Helper()
		if got := p.e.Caret(); got != (bloom.Pos{Line: line, Col: 4}) {
			t.Errorf("%s: the caret is at %v, want line %d", what, got, line)
		}
	}
	p.draw()
	top := func() int { return p.e.View().Pos().Line }
	p.wheel(2)
	at("down", top()+2)
	first := p.e.Caret().Line
	p.wheel(-1)
	at("up, with the caret in sight", first)
	p.wheel(-50)
	at("up to the start", min(first, 11-1-2))
	p.wheel(100)
	at("down to the end", top()+2)
	p.e.Go(bloom.Pos{Line: 0, Col: 4})
	p.draw()
	p.wheel(1)
	p.wheel(-1)
	at("back at the start", 5)

	// It stays where it is while something is selected, or if it's meant to.
	p.e.Select(bloom.Range{Head: bloom.Pos{Line: 0, Col: 4}})
	p.wheel(10)
	at("with a selection", 0)
	p.e.Go(bloom.Pos{Line: 0, Col: 4})
	p.e.ScrollMoves(false)
	p.draw()
	p.wheel(10)
	at("without", 0)
	if top() == 0 {
		t.Error("it didn't scroll")
	}
	p.press("right")
	if top() != 0 {
		t.Error("a key doesn't go back to the caret")
	}
}

func TestStickyDoesNotHideCaret(t *testing.T) {
	t.Parallel()
	p := newPage(t, 40, 8, "a {\n\tb {\n"+strings.Repeat("\t\tc\n", 40)+"\t}\n}")
	p.e.Status(false).View().Sticky(3)
	p.e.Go(bloom.Pos{Line: 30})
	p.draw()
	for range 20 {
		p.press("up")
		vp, ok := p.e.viewport()
		at, seen := vp.CaretCell(p.e.Selection())
		if !ok || !seen || at.Y < 2 {
			t.Fatalf("on line %d, the caret is in row %d", p.e.Caret().Line, at.Y)
		}
	}
	p.wheel(2)
	vp, _ := p.e.viewport()
	if at, seen := vp.CaretCell(p.e.Selection()); !seen || at.Y < 2 {
		t.Errorf("after the wheel, the caret is in row %d", at.Y)
	}
}

func TestAskCoversBorder(t *testing.T) {
	t.Parallel()
	p := newPage(t, 40, 6, "one")
	p.e.View().Boxed(true)
	p.e.Ask(":", "wq", nil)
	lines := strings.Split(p.screen(), "\n")
	if got := lines[len(lines)-1]; !strings.HasPrefix(got, "╰─ :wq ") {
		t.Errorf("got %q", got)
	}
	p.e.Ask("line", "12", nil)
	lines = strings.Split(p.screen(), "\n")
	if got := lines[len(lines)-1]; !strings.HasPrefix(got, "╰─ line 12 ") {
		t.Errorf("got %q", got)
	}
}

// TestCursorUnderSticky has the caret where the first line of its block is drawn over the
// text, so the cursor of the terminal isn't shown there.
func TestCursorUnderSticky(t *testing.T) {
	t.Parallel()
	p := newPage(t, 40, 11, "func a() {\n"+strings.Repeat("\tb()\n", 100)+"}\n")
	p.e.Status(false).ScrollMoves(false).View().Sticky(1)
	p.e.Go(bloom.Pos{Line: 21, Col: 1})
	for from, shown := range map[int]bool{20: true, 21: false, 22: false} {
		p.e.View().ScrollTo(bloom.ViewportPos{Line: from})
		if got := p.ui.View(p.e).Cursor != nil; got != shown {
			t.Errorf("scrolled to line %d, the cursor is shown: %t", from, got)
		}
	}
}

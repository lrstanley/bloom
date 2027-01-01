// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package diff

import (
	"math"
	"slices"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/content/code/syntax"
	"bloomfx.dev/petals/internal/lexed"
	tea "charm.land/bubbletea/v2"
)

// KeyMap holds the keys that a [View] handles while it has focus. Those of the actions are
// in each [Action].
type KeyMap struct {
	// Up, Down, Left and Right scroll by a row or some columns, and the others by a
	// screen, half of one, or to the ends.
	Up, Down, Left, Right                           key.Binding
	PageUp, PageDown, HalfUp, HalfDown, Top, Bottom key.Binding
	// NextHunk and PrevHunk go to the next hunk and the one before, and NextFile and
	// PrevFile to the files.
	NextHunk, PrevHunk, NextFile, PrevFile key.Binding
	// Fold folds the current hunk or opens it, and FoldFile its file. FoldAll folds all
	// files, or all hunks of the only one, and UnfoldAll opens everything.
	Fold, FoldFile, FoldAll, UnfoldAll key.Binding
	// Context shows the unchanged lines around the current hunk, and AllContext all of
	// them. They hide them again too.
	Context, AllContext key.Binding
	// Split switches between showing the texts side by side and in one column, and Wrap
	// between wrapping the lines and scrolling them sideways.
	Split, Wrap key.Binding
	// Copy copies what's selected, or without a selection, the current hunk as a patch.
	// CopyAll copies the patch of all files.
	Copy, CopyAll key.Binding
	// Clear ends the selection.
	Clear key.Binding
}

// DefaultKeyMap returns the default keys, which are those of a pager, with n and N for the
// hunks.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Up:         key.New("diff.up", "up", "up", "k").WithHelp("↑").WithGroup("scroll"),
		Down:       key.New("diff.down", "down", "down", "j").WithHelp("↓").WithGroup("scroll"),
		Left:       key.New("diff.left", "left", "left", "h").WithSecondary(),
		Right:      key.New("diff.right", "right", "right", "l").WithSecondary(),
		PageUp:     key.New("diff.page-up", "page up", "pgup", "b").WithSecondary(),
		PageDown:   key.New("diff.page-down", "page down", "pgdown", "f", "space").WithSecondary(),
		HalfUp:     key.New("diff.half-up", "half a page up", "ctrl+u", "u").WithSecondary(),
		HalfDown:   key.New("diff.half-down", "half a page down", "ctrl+d", "d").WithSecondary(),
		Top:        key.New("diff.top", "start", "home", "g").WithSecondary(),
		Bottom:     key.New("diff.bottom", "end", "end", "G").WithSecondary(),
		NextHunk:   key.New("diff.next-hunk", "next hunk", "n", "]").WithGroup("hunks"),
		PrevHunk:   key.New("diff.prev-hunk", "previous hunk", "N", "p", "[").WithGroup("hunks"),
		NextFile:   key.New("diff.next-file", "next file", "}").WithGroup("files"),
		PrevFile:   key.New("diff.prev-file", "previous file", "{").WithGroup("files"),
		Fold:       key.New("diff.fold", "fold", "enter"),
		FoldFile:   key.New("diff.fold-file", "fold file", "F").WithSecondary(),
		FoldAll:    key.New("diff.fold-all", "fold all", "-").WithSecondary(),
		UnfoldAll:  key.New("diff.unfold-all", "unfold all", "+", "=").WithHelp("+").WithSecondary(),
		Context:    key.New("diff.context", "context", "e"),
		AllContext: key.New("diff.all-context", "all context", "E").WithSecondary(),
		Split:      key.New("diff.split", "split", "v"),
		Wrap:       key.New("diff.wrap", "wrap", "w"),
		Copy:       key.New("diff.copy", "copy", "y"),
		CopyAll:    key.New("diff.copy-all", "copy all", "Y").WithSecondary(),
		Clear:      key.New("diff.clear", "clear", "esc").WithSecondary(),
	}
}

// Registered so that a [key.Map] knows the view's IDs.
var _ = key.Register(DefaultKeyMap())

// sideways is how many columns the left and right keys scroll.
const sideways = 4

// handlers returns the view's bindings.
func (v *View) handlers() []key.Handler {
	km := v.keys.Get()
	shown := func() bool { return len(v.files) > 0 }
	scroll := func(b key.Binding, by func(page int) int) key.Handler {
		return key.Do(b, func() tea.Cmd {
			t := v.rows()
			row := v.row(t)
			return v.scroll(row+by(max(t.size.H-len(v.stuck(t, row)), 1)), v.x)
		}).When(shown)
	}
	aside := func(b key.Binding, by int) key.Handler {
		return key.Do(b, func() tea.Cmd { return v.scroll(v.row(v.rows()), v.x+by) }).
			When(func() bool { return shown() && !v.wrap })
	}
	do := func(b key.Binding, fn func()) key.Handler {
		return key.Do(b, func() tea.Cmd {
			was := v.at
			fn()
			return v.moved(was)
		}).When(shown)
	}
	toFile := func(by int) func() {
		return func() { v.GoFile((v.at.File + by + len(v.files)) % len(v.files)) }
	}
	many := func() bool { return len(v.files) > 1 }
	folds := func() bool { return shown() && (v.at.Hunk < 0 && v.headed() || v.at.Hunk >= 0 && !v.noHeaders) }
	whole := func() bool { return slices.ContainsFunc(v.files, func(f file) bool { return f.text != nil }) }
	hs := []key.Handler{
		scroll(km.Up, func(int) int { return -1 }),
		scroll(km.Down, func(int) int { return 1 }),
		aside(km.Left, -sideways),
		aside(km.Right, sideways),
		scroll(km.PageUp, func(page int) int { return -page }),
		scroll(km.PageDown, func(page int) int { return page }),
		scroll(km.HalfUp, func(page int) int { return -(page + 1) / 2 }),
		scroll(km.HalfDown, func(page int) int { return (page + 1) / 2 }),
		scroll(km.Top, func(int) int { return -v.rows().rows }),
		scroll(km.Bottom, func(int) int { return v.rows().rows }),
		key.Do(km.NextHunk, v.Next).When(shown),
		key.Do(km.PrevHunk, v.Prev).When(shown),
		do(km.NextFile, toFile(1)).When(many),
		do(km.PrevFile, toFile(-1)).When(many),
		do(km.Fold, func() { v.Fold(v.at, !v.Folded(v.at)) }).When(folds),
		do(km.FoldFile, func() { v.FoldFile(v.at.File, !v.foldedFile(v.at.File)) }).When(many),
		do(km.FoldAll, func() { v.FoldAll(true) }),
		do(km.UnfoldAll, func() { v.keep(func() { v.FoldAll(false) }) }),
		do(km.Context, v.toggleContext).When(func() bool { return len(v.gaps(v.at)) > 0 }),
		do(km.AllContext, v.toggleAll).When(whole),
		do(km.Split, v.ToggleSplit),
		do(km.Wrap, func() { v.Wrap(!v.wrap) }),
		key.Do(km.Copy, v.Copy).When(shown),
		key.Do(km.CopyAll, func() tea.Cmd { return v.onCopy(v.Patch()) }).When(shown),
		key.Do(km.Clear, func() tea.Cmd { v.rows().sel = [2]bloom.Range{}; return nil }).
			When(func() bool { t := v.rows(); return !t.sel[before].Empty() || !t.sel[after].Empty() }),
	}
	return append(append(hs, v.actionHandlers()...), v.extra...)
}

// ToggleSplit switches between [Split] and [Unified], as the v key does.
func (v *View) ToggleSplit() {
	if v.IsSplit() {
		v.mode = Unified
	} else {
		v.mode = Split
	}
}

// Patch returns the patch of all files. See [File.Patch] for that of some hunks.
func (v *View) Patch() string {
	var b strings.Builder
	for i := range v.files {
		b.WriteString(v.files[i].File.Patch())
	}
	return b.String()
}

// Copy copies what's selected, or without a selection, the current hunk as a patch.
func (v *View) Copy() tea.Cmd {
	t := v.rows()
	for side := range t.sel {
		if sel := t.sel[side]; !sel.Empty() {
			return v.onCopy(t.textIn(side, sel.From(), sel.To()))
		}
	}
	f, _, ok := v.Hunk(v.at)
	switch {
	case !ok:
		return nil
	case v.at.Hunk < 0:
		return v.onCopy(f.Patch())
	}
	return v.onCopy(f.Patch(v.at.Hunk))
}

// textIn returns the text in a part of a side.
func (t *table) textIn(side int, from, to bloom.Pos) string {
	col := t.col(side)
	if last := len(col.of) - 1; to.Line > last {
		to = bloom.Pos{Line: last, Col: math.MaxInt} // the line after it is hidden
	}
	return col.buf.TextIn(from, to)
}

// Init returns the command that starts a [syntax.Whole] highlighter. Return it from the
// model's Init. It's nil without one.
func (v *View) Init() tea.Cmd { return v.read() }

// read has the next text read by a [syntax.Whole], one at a time. The files around the
// current one are first.
func (v *View) read() tea.Cmd {
	if v.reading != nil || !v.unread {
		return nil
	}
	n := len(v.files)
	for k := range n {
		f := &v.files[(v.at.File+k)%n]
		if _, ok := v.language(f.Name()).(syntax.Whole); !ok {
			continue
		}
		for i := range f.sources {
			for side := range 2 {
				src := v.sourceOf(f, i, side)
				if cmd := src.Read(); cmd != nil {
					v.reading = src
					return cmd
				}
			}
		}
	}
	v.unread = false
	return nil
}

// Update handles a message, and reports whether it was for the view. Give it every message.
// It takes what a [syntax.Whole] highlighter found. It ignores keys, which reach the view's
// node through [bloom.Root.Update].
func (v *View) Update(msg tea.Msg) (tea.Cmd, bool) {
	if m, ok := msg.(lexed.Msg); ok && v.reading != nil && v.reading.Took(m) {
		v.reading = nil
		return v.read(), true
	}
	return v.read(), false
}

// HandleKey handles key press k while the view has focus, and reports whether it used the
// key. Use it only in a program that routes keys itself instead of with [bloom.Root.Update].
func (v *View) HandleKey(k tea.KeyPressMsg) (tea.Cmd, bool) {
	if !v.Focused() {
		return nil, false
	}
	return key.Run(k, v.handlers()...)
}

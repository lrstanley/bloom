// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package diff

import (
	"slices"

	tea "charm.land/bubbletea/v2"
)

// Current returns the hunk that the user is at, which the keys of the actions are for. Hunk
// is -1 if it's a file that's folded, or has no hunks.
func (v *View) Current() At { return v.at }

// Go goes to a hunk, and scrolls to it if it isn't all in sight. It opens its file. A place
// that doesn't exist does nothing.
func (v *View) Go(at At) *View {
	if _, _, ok := v.Hunk(at); !ok {
		return v
	}
	if at.Hunk >= 0 && v.foldedFile(at.File) {
		v.FoldFile(at.File, false)
	}
	v.at = v.near(at)
	v.reveal(v.at)
	return v
}

// GoFile goes to the first hunk of file i.
func (v *View) GoFile(i int) *View {
	f := v.file(i)
	if f == nil {
		return v
	}
	v.at = v.near(At{File: i})
	t := v.rows()
	v.top, v.x = t.place(t.rowOf(t.search(i, -1))), 0
	return v
}

// near returns the place itself, or the nearest one that exists.
func (v *View) near(at At) At {
	at.File = min(max(at.File, 0), max(len(v.files)-1, 0))
	f := v.file(at.File)
	if f == nil || len(f.Hunks) == 0 || v.foldedFile(at.File) {
		at.Hunk = -1
		return at
	}
	at.Hunk = min(max(at.Hunk, 0), len(f.Hunks)-1)
	return at
}

// start returns the first place.
func (v *View) start() At { return v.near(At{}) }

// step returns the place after or before at, around the ends.
func (v *View) step(at At, next bool) At {
	n := len(v.files)
	if n == 0 {
		return at
	}
	if next {
		at.Hunk++
		if f := &v.files[at.File]; at.Hunk >= len(f.Hunks) || v.foldedFile(at.File) {
			return v.near(At{File: (at.File + 1) % n})
		}
		return at
	}
	if at.Hunk > 0 {
		at.Hunk--
		return at
	}
	return v.near(At{File: (at.File + n - 1) % n, Hunk: len(v.files[(at.File+n-1)%n].Hunks) - 1})
}

// Next goes to the next hunk, and after the last one to the first. A file that's folded
// counts as one.
func (v *View) Next() tea.Cmd { return v.move(v.step(v.at, true)) }

// Prev goes to the hunk before.
func (v *View) Prev() tea.Cmd { return v.move(v.step(v.at, false)) }

// move is [View.Go] for the user, whom the program hears about.
func (v *View) move(at At) tea.Cmd {
	was := v.at
	v.Go(at)
	return v.moved(was)
}

// moved tells the program if the place isn't was anymore.
func (v *View) moved(was At) tea.Cmd {
	switch {
	case v.at == was:
		return nil
	case v.onMove != nil:
		return v.onMove(v.at)
	}
	msg := MoveMsg{ID: v.id, At: v.at}
	return func() tea.Msg { return msg }
}

// reveal scrolls to a hunk, unless all of it is in sight.
func (v *View) reveal(at At) {
	t := v.rows()
	from, to := t.spanOf(at)
	over := 0 // the header of the file is above it
	if v.sticks(t) && v.headed() && at.Hunk >= 0 {
		over = 1
	}
	top := v.row(t)
	if h := t.size.H; h > 0 && from >= top+over && to <= top+h {
		return
	}
	v.top = t.place(max(from-over, 0))
}

// row returns the first row that's in sight.
func (v *View) row(t *table) int {
	row := t.find(v.top)
	if h := t.size.H; h > 0 {
		row = min(row, t.rows-h)
	}
	return max(row, 0)
}

// scroll puts row row at the top, and column x at the left. The current hunk is then one
// that's in sight.
func (v *View) scroll(row, x int) tea.Cmd {
	t := v.rows()
	was := v.row(t)
	v.top, v.x = t.place(min(max(row, 0), t.rows-1)), 0
	if !v.wrap {
		v.x = min(max(x, 0), max(t.widest-t.columns, 0))
	}
	row = v.row(t)
	v.top = t.place(row) // that of a row past the end would have to be scrolled back from
	if row == was || t.size.H == 0 {
		return nil
	}
	from, to := t.spanOf(v.at)
	if from < row+t.size.H && to > row {
		return nil
	}
	at := v.at
	n := min(t.size.H, t.rows-row)
	for i := range n {
		if row < was {
			i = n - 1 - i // the last one
		}
		if p, ok := v.placeOf(&t.items[t.at(row+i)]); ok {
			v.at = p
			break
		}
	}
	return v.moved(at)
}

// placeOf returns the hunk that an item is in, or its file if that's a place of its own.
func (v *View) placeOf(it *item) (At, bool) {
	at := At{File: it.file, Hunk: it.hunk()}
	return at, at.Hunk >= 0 || v.near(at).Hunk < 0
}

func (v *View) foldedFile(i int) bool {
	_, ok := v.foldedFiles[v.files[i].Name()]
	return ok && v.headed()
}

func (v *View) foldedHunk(file, i int) bool {
	_, ok := v.foldedHunks[v.files[file].keys[i]]
	return ok && !v.noHeaders
}

// Folded reports whether a hunk is folded, or for Hunk -1, whether its file is.
func (v *View) Folded(at At) bool {
	switch _, _, ok := v.Hunk(at); {
	case !ok:
		return false
	case at.Hunk < 0:
		return v.foldedFile(at.File)
	}
	return v.foldedHunk(at.File, at.Hunk)
}

// Fold folds a hunk so that only its header shows, or with on unset, opens it. For Hunk -1,
// it's [View.FoldFile]. A hunk stays folded if the files are replaced with others that have
// it too.
func (v *View) Fold(at At, on bool) *View {
	switch _, _, ok := v.Hunk(at); {
	case !ok:
		return v
	case at.Hunk < 0:
		return v.FoldFile(at.File, on)
	}
	set(v.foldedHunks, v.files[at.File].keys[at.Hunk], on)
	v.changed()
	return v
}

// FoldFile folds a file so that only its name shows, or with on unset, opens it. It needs
// more than one file, since there's no header for a file alone.
func (v *View) FoldFile(i int, on bool) *View {
	if f := v.file(i); f != nil {
		set(v.foldedFiles, f.Name(), on)
		v.changed()
		v.at = v.near(v.at)
	}
	return v
}

// FoldAll folds every file, or if there's only one, all of its hunks. With on unset, it
// opens every file and hunk.
func (v *View) FoldAll(on bool) *View {
	for i := range v.files {
		if v.headed() || !on {
			set(v.foldedFiles, v.files[i].Name(), on)
		}
		if !v.headed() || !on {
			for _, k := range v.files[i].keys {
				set(v.foldedHunks, k, on)
			}
		}
	}
	v.changed()
	v.at = v.near(v.at)
	return v
}

func set[K comparable](m map[K]struct{}, k K, on bool) {
	if on {
		m[k] = struct{}{}
	} else {
		delete(m, k)
	}
}

// gapOf returns what tells what's before hunk i of a file apart.
func (v *View) gapOf(file, i int) gap {
	f := &v.files[file]
	from, _, _, _ := f.gap(i)
	return gap{f.Name(), from}
}

func (v *View) openGap(file, i int) bool {
	_, ok := v.open[v.gapOf(file, i)]
	return ok
}

// gaps returns those around a place that have lines to show, by the hunk they're before.
func (v *View) gaps(at At) (out []int) {
	f := v.file(at.File)
	if f == nil || at.Hunk < 0 {
		return nil
	}
	for _, i := range []int{at.Hunk, at.Hunk + 1} {
		if _, _, n, known := f.gap(i); known && n > 0 {
			out = append(out, i)
		}
	}
	return out
}

// Context shows the unchanged lines before and after a hunk too, up to the next ones, or
// with on unset, hides them. It needs a file with all of its text (see [File.Text]).
func (v *View) Context(at At, on bool) *View {
	for _, i := range v.gaps(at) {
		set(v.open, v.gapOf(at.File, i), on)
	}
	v.changed()
	return v
}

// AllContext shows all unchanged lines, or with on unset, only those around the changes.
func (v *View) AllContext(on bool) *View {
	clear(v.open)
	for i := range v.files {
		for h := range len(v.files[i].Hunks) + 1 {
			if on {
				set(v.open, v.gapOf(i, h), true)
			}
		}
	}
	v.changed()
	return v
}

// toggleContext opens the gaps around the current hunk, or closes them if they're open.
func (v *View) toggleContext() {
	open := slices.ContainsFunc(v.gaps(v.at), func(i int) bool { return !v.openGap(v.at.File, i) })
	v.keep(func() { v.Context(v.at, open) })
}

// toggleAll opens every gap, or closes them if one is open.
func (v *View) toggleAll() { v.keep(func() { v.AllContext(len(v.open) == 0) }) }

// keep runs fn, which shows more or fewer rows, and keeps the current hunk where it is on
// screen.
func (v *View) keep(fn func()) {
	t := v.rows()
	row := v.row(t)
	from, _ := t.spanOf(v.at)
	seen := from >= row && from < row+max(t.size.H, 1)
	fn()
	if !seen {
		return
	}
	t = v.rows()
	now, _ := t.spanOf(v.at)
	v.top = t.place(max(now-(from-row), 0))
}

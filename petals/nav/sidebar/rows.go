// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package sidebar

import (
	"math"
	"slices"
	"strconv"

	"bloomfx.dev/bloom"
	"github.com/charmbracelet/x/ansi"
)

// rowKind is what a row of a sidebar shows.
type rowKind uint8

const (
	gapRow    rowKind = iota // the space before a section
	headerRow                // the title of a section
	itemRow
	customRow // what a [Draw] returned
	noteRow
	moreRow // what shows the rest of a section
	lessRow // what shows only the first few again
)

// row is one row of a sidebar. Only an item that the program draws, and a custom row, can
// be taller than one line.
type row[T comparable] struct {
	kind   rowKind
	sec    *Section[T] // what it's in
	item   *Item[T]
	icons  int   // the cells for the icons of the item and those beside it
	indent []int // the cells before it for each branch it's in
	draw   bloom.Child
	text   string
	hidden []*Item[T] // for a moreRow, what it shows
	find   bool       // for a headerRow, whether it has the button of the filter
	folds  bool       // for a headerRow, whether a click opens or closes the section
}

// at is a row that the keys can be on: an item by its value, or the header of a section, or
// the row that shows the rest of it, by its section.
type at[T comparable] struct {
	value T
	sec   string
	more  bool
}

// onItem returns where the keys are if they're on the item with value v.
func onItem[T comparable](v T) at[T] { return at[T]{value: v} }

// at returns where the keys are if they're on the row.
func (r *row[T]) at() at[T] {
	if r.item != nil {
		return onItem(r.item.Value)
	}
	return at[T]{sec: r.sec.key, more: r.kind == moreRow || r.kind == lessRow}
}

// stop reports whether the keys can be on the row. They can be on the header of a section
// without items to be on for its actions, such as the one that makes its first item.
func (r *row[T]) stop() bool {
	if r.item != nil {
		return r.item.stop()
	}
	return r.kind == moreRow || r.kind == lessRow || r.folds ||
		r.kind == headerRow && len(r.sec.Actions) > 0 &&
			!slices.ContainsFunc(r.sec.Items, func(it Item[T]) bool { return it.stop() })
}

// shape is how the rows are laid out: as the rail or not, and how much shows of each branch
// and each section, from 0 to 1. Without draw, the program's own content is left out. icons
// is the cells for the icons outside a branch, for rows that are drawn.
type shape[T comparable] struct {
	rail    bool
	icons   int
	branch  func(v T) float64
	section func(key string) float64
	draw    func(Draw) bloom.Child
}

// settled returns the shape that the sidebar has once it's at rest.
func (s *Sidebar[T]) settled(rail bool) shape[T] {
	shown := func(on bool) float64 {
		if on {
			return 1
		}
		return 0
	}
	return shape[T]{
		rail:    rail,
		branch:  func(v T) float64 { return shown(s.IsOpen(v)) },
		section: func(key string) float64 { return shown(s.parts[key].fold.Shown()) },
	}
}

// moving returns the shape that the sidebar has now, as it folds.
func (s *Sidebar[T]) moving(rail bool, st *Styles) shape[T] {
	sh, now := s.settled(rail), s.now()
	if st.Fold.Move {
		sh.branch = func(v T) float64 { p := s.folds[v].At(st.Fold, now); return p.Progress() }
		sh.section = func(key string) float64 { p := s.parts[key].fold.At(st.Fold, now); return p.Progress() }
	}
	return sh
}

// iconsWidth returns how many cells the icons of items need.
func iconsWidth[T comparable](items []Item[T], method ansi.Method) int {
	w := 0
	for i := range items {
		w = max(w, method.StringWidth(items[i].Icon))
	}
	return w
}

// refs returns items by reference.
func refs[T comparable](items []Item[T]) []*Item[T] {
	out := make([]*Item[T], len(items))
	for i := range items {
		out[i] = &items[i]
	}
	return out
}

// part returns as many of rows as show.
func part[E any](rows []E, shown float64) []E {
	return rows[:min(max(int(math.Ceil(float64(len(rows))*shown)), 0), len(rows))]
}

// rows returns the rows of the sections that are at the bottom, or of those that aren't.
func (s *Sidebar[T]) rows(bottom bool, sh shape[T]) []row[T] {
	var rows []row[T]
	for i := range s.sections {
		sec := &s.sections[i]
		if sec.Bottom != bottom {
			continue
		}
		in := s.sectionRows(sec, sh)
		if len(rows) > 0 && len(in) > 0 {
			rows = append(rows, row[T]{sec: sec})
		}
		rows = append(rows, in...)
	}
	return rows
}

func (s *Sidebar[T]) sectionRows(sec *Section[T], sh shape[T]) []row[T] {
	custom := func(draw Draw) []row[T] {
		if draw == nil || sh.draw == nil || s.Filtered() {
			return nil
		}
		if c := sh.draw(draw); c != nil {
			return []row[T]{{kind: customRow, sec: sec, draw: c}}
		}
		return nil
	}
	rows := custom(sec.Above)
	if sh.rail && sec.Foldable && !s.IsSectionOpen(sec.Title) && len(sec.Items) > 0 {
		// The rail has no header to open it with.
		return append(rows, row[T]{kind: moreRow, sec: sec, hidden: refs(sec.Items)})
	}

	items, hidden, all := s.cut(sec, sh.rail)
	in := s.itemRows(sec, items, sh.icons, nil, sh)
	switch {
	case len(hidden) > 0:
		in = append(in, row[T]{kind: moreRow, sec: sec, hidden: hidden})
	case all:
		in = append(in, row[T]{kind: lessRow, sec: sec})
	}
	in = append(in, custom(sec.Below)...)
	if len(in) == 0 && (len(sec.Actions) == 0 || s.Filtered()) {
		return rows
	}
	folds := sec.Foldable && !s.Filtered()
	if sec.Title != "" && !sh.rail {
		rows = append(rows, row[T]{kind: headerRow, sec: sec, folds: folds})
	}
	if folds && !sh.rail {
		in = part(in, sh.section(sec.key))
	}
	return append(rows, in...)
}

// cut returns the items of sec that show, and those that it has more of than
// [Section.Peek]. The current page always shows. all is whether the user has all of them
// shown.
func (s *Sidebar[T]) cut(sec *Section[T], rail bool) (shown, hidden []*Item[T], all bool) {
	items := refs(sec.Items)
	if sec.Peek <= 0 || len(items) <= sec.Peek+1 || s.Filtered() {
		return items, nil, false // a row for a single one would take as much room as it
	}
	if s.parts[sec.key].all && !rail {
		return items, nil, true
	}
	shown, hidden = items[:sec.Peek:sec.Peek], items[sec.Peek:]
	if i := slices.IndexFunc(hidden, func(it *Item[T]) bool {
		return s.chosen && it.has(s.value)
	}); i >= 0 {
		shown = append(shown, hidden[i])
		hidden = slices.Delete(slices.Clone(hidden), i, i+1)
	}
	return shown, hidden, false
}

func (s *Sidebar[T]) itemRows(sec *Section[T], items []*Item[T], icons int, indent []int, sh shape[T]) []row[T] {
	rows := make([]row[T], 0, len(items))
	for _, it := range items {
		r := row[T]{kind: itemRow, sec: sec, item: it, icons: icons, indent: indent}
		switch {
		case it.still && s.Filtered():
			continue
		case it.block != nil:
			if sh.draw == nil {
				continue
			}
			if r.draw = sh.draw(it.block); r.draw == nil {
				continue
			}
			r.kind, r.item = customRow, nil
		case it.still:
			if sh.rail {
				continue
			}
			r.kind, r.item, r.text = noteRow, nil, it.Label
		case s.Filtered() && !s.filter.shows(it.Value):
			continue
		}
		rows = append(rows, r)
		if sh.rail || r.item == nil || !it.branch() {
			continue
		}
		shown := 1.0
		if !s.Filtered() {
			shown = sh.branch(it.Value)
		}
		if shown <= 0 {
			continue
		}
		// The items under it start below its label.
		step := 2
		if icons > 0 {
			step = icons + 1
		}
		in := s.itemRows(sec, refs(it.Items), iconsWidth(it.Items, s.method), slices.Concat(indent, []int{step}), sh)
		rows = append(rows, part(in, shown)...)
	}
	return rows
}

// stops returns the rows that the arrows move between, from the top.
func (s *Sidebar[T]) stops() []row[T] {
	sh := s.settled(s.folded())
	return slices.DeleteFunc(slices.Concat(s.rows(false, sh), s.rows(true, sh)), func(r row[T]) bool { return !r.stop() })
}

// folded reports whether the sidebar is the rail on screen.
func (s *Sidebar[T]) folded() bool {
	if s.peek.on {
		return false
	}
	if total, ok := s.total(); ok && !s.fits(total) {
		return true
	}
	return s.size.at.rail || s.size.narrow
}

// shownAt returns which of rows shows what the keys are on at a. If nothing shows that
// itself, it's the branch, the header or the row for more that it's under, or -1.
func (s *Sidebar[T]) shownAt(rows []row[T], a at[T]) int {
	if a.sec != "" {
		return slices.IndexFunc(rows, func(r row[T]) bool { return r.kind != gapRow && r.stop() && r.at() == a })
	}
	it, in := s.find(a.value)
	if it == nil {
		return -1
	}
	under := slices.Concat(in, []*Item[T]{it})
	best := -1
	for i, r := range rows {
		switch {
		case r.item == it:
			return i
		case r.item != nil && slices.Contains(in, r.item):
			best = i // the deepest comes last
		case best >= 0:
		case r.kind == moreRow && slices.Contains(r.hidden, under[0]),
			r.folds && !s.IsSectionOpen(r.sec.Title) && slices.Contains(refs(r.sec.Items), under[0]):
			best = i
		}
	}
	return best
}

// current returns the row that the keys are on: where they were moved to, or the current
// page, or the first row that they can be on. It reports false if there is none.
func (s *Sidebar[T]) current() (row[T], bool) {
	stops := s.stops()
	if s.moved {
		if i := s.shownAt(stops, s.cursor); i >= 0 {
			return stops[i], true
		}
	}
	if s.chosen {
		if i := s.shownAt(stops, onItem(s.value)); i >= 0 {
			return stops[i], true
		}
	}
	for _, r := range stops {
		if r.kind == itemRow {
			return r, true
		}
	}
	if len(stops) > 0 {
		return stops[0], true
	}
	return row[T]{}, false
}

// rowID returns the ID of the node of the row.
func (s *Sidebar[T]) rowID(r *row[T]) bloom.ID {
	if r.item != nil {
		return s.ItemID(r.item.Value)
	}
	if r.kind == moreRow || r.kind == lessRow {
		return s.id.Sub("more").Sub(r.sec.key)
	}
	return s.id.Sub("section").Sub(r.sec.key)
}

// sectionKey returns what tells section i apart from the others.
func sectionKey(title string, i int) string {
	if title == "" {
		return "#" + strconv.Itoa(i)
	}
	return title
}

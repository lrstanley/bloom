// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package sidebar

import (
	"slices"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/unfold"
	tea "charm.land/bubbletea/v2"
)

// fold is what the user has chosen for a section.
type fold struct {
	fold unfold.Fold
	all  bool // all of it shows, rather than the first few
}

// Single sets whether opening a branch closes the others beside it, and opening a section
// that folds closes the others that do. It keeps a sidebar with a lot in it short.
func (s *Sidebar[T]) Single(on bool) *Sidebar[T] { s.single = on; return s }

// Sticky sets whether the header of a section stays at the top while the section's items
// scroll under it. It's on by default.
func (s *Sidebar[T]) Sticky(on bool) *Sidebar[T] { s.loose = !on; return s }

// section returns the section with the title, or nil.
func (s *Sidebar[T]) section(title string) *Section[T] {
	for i := range s.sections {
		if s.sections[i].Title == title {
			return &s.sections[i]
		}
	}
	return nil
}

// IsSectionOpen reports whether the items of the section with the title show. Only one
// that's [Section.Foldable] can be closed.
func (s *Sidebar[T]) IsSectionOpen(title string) bool {
	sec := s.section(title)
	return sec != nil && (!sec.Foldable || s.parts[sec.key].fold.Shown())
}

// OpenSection opens the section with the title, or closes it, if it's
// [Section.Foldable]. It returns the command that draws its animation.
func (s *Sidebar[T]) OpenSection(title string, open bool) tea.Cmd {
	return s.openSection(s.section(title), open, s.styles.Get().Fold)
}

func (s *Sidebar[T]) openSection(sec *Section[T], open bool, tr style.Transition) tea.Cmd {
	if sec == nil || !sec.Foldable || s.parts[sec.key].fold.Shown() == open {
		return nil
	}
	now := s.now()
	cmd := s.parts[sec.key].fold.Set(open, tr, now)
	if open && s.single {
		for i := range s.sections {
			if other := &s.sections[i]; other.Foldable && other.key != sec.key {
				cmd = tea.Batch(cmd, s.parts[other.key].fold.Set(false, tr, now))
			}
		}
	}
	return cmd
}

// ShowAll shows all the items of the section with the title, or only the first few of
// [Section.Peek].
func (s *Sidebar[T]) ShowAll(title string, all bool) *Sidebar[T] {
	if sec := s.section(title); sec != nil {
		s.parts[sec.key].all = all
	}
	return s
}

// pressMore shows the rest of a section, or hides it again. The rail opens a menu of it.
func (s *Sidebar[T]) pressMore(r *row[T]) tea.Cmd {
	p := s.parts[r.sec.key]
	if p == nil {
		return nil // the section went after the frame that was clicked
	}
	switch {
	case r.kind == lessRow:
		p.all = false
		return nil
	case s.folded():
		return s.flyout(r)
	}
	p.all = true
	for _, it := range r.hidden {
		if it.stop() {
			s.moveTo(onItem(it.Value)) // where the row was
			break
		}
	}
	return nil
}

// siblings returns the branches beside the one with value v.
func (s *Sidebar[T]) siblings(v T) []T {
	_, in := s.find(v)
	var beside []T
	add := func(items []Item[T]) {
		for i := range items {
			if items[i].branch() && items[i].Value != v {
				beside = append(beside, items[i].Value)
			}
		}
	}
	if len(in) > 0 {
		add(in[len(in)-1].Items)
		return beside
	}
	for i := range s.sections {
		add(s.sections[i].Items)
	}
	return beside
}

// loud is how much a badge in a tone asks to be seen. A neutral one, such as a count, and
// one that says all is well don't.
func loud(t style.Tone) int {
	switch t {
	case style.Danger:
		return 5
	case style.Warning:
		return 4
	case style.Info:
		return 2
	case style.Primary, style.Secondary:
		return 1
	case style.Neutral, style.Success:
	}
	return 0
}

// loudest returns the item with the badge that asks the most to be seen, of items and those
// under them, or nil if none does.
func loudest[T comparable](items []*Item[T]) *Item[T] {
	var best *Item[T]
	for _, it := range items {
		for _, c := range []*Item[T]{it, loudest(refs(it.Items))} {
			if c != nil && c.Badge != "" && loud(c.Tone) > 0 && (best == nil || loud(c.Tone) > loud(best.Tone)) {
				best = c
			}
		}
	}
	return best
}

// behind returns the items that the row hides: those in a closed branch or section, and the
// rest of a section.
func (p *painter[T]) behind(r *row[T]) []*Item[T] {
	switch {
	case r.kind == moreRow:
		return r.hidden
	case r.folds && !p.IsSectionOpen(r.sec.Title):
		return refs(r.sec.Items)
	case r.kind == itemRow && r.item.branch() && !p.unfolded(r.item):
		return refs(r.item.Items)
	}
	return nil
}

// unfolded reports whether what's under branch it shows.
func (p *painter[T]) unfolded(it *Item[T]) bool {
	return !p.rail && (p.Filtered() || p.IsOpen(it.Value))
}

// window is which rows of a list are in sight.
type window struct {
	first, end int // end is after the last that's whole
	covered    int // how many from first are under a header that stays at the top
}

// look returns what's in sight of rows with the given heights in h lines, scrolled from
// first as little as it takes to show row keep, or as it is if keep is -1. head returns the
// header that stays at the top over a row, or -1. It's as [bloom.List] has it.
func look(heights []int, h, first, keep int, head func(i int) int) window {
	count := len(heights)
	// The list leaves no space under its last row.
	last, sum := count, 0
	for last > 0 && sum+heights[last-1] <= h {
		last--
		sum += heights[last]
	}
	last = min(last, max(count-1, 0))

	// header returns how many rows from first the header covers, and where first starts. That's
	// under the header if the one before is so tall that what's covered couldn't be seen.
	header := func(first int) (covered, top int) {
		if h < 2 || first >= count {
			return 0, 0
		}
		if at := head(first); at < 0 || at >= first {
			return 0, 0
		}
		if heights[first-1] >= h {
			return 0, 1
		}
		return 1, 0
	}
	// fits reports whether the rows from first to before end do.
	fits := func(first, end int) bool {
		_, top := header(first)
		return top+total(heights[first:end]) <= h
	}

	want := max(min(first, count-1), 0)
	first = min(want, last)
	for first < want && !fits(first, count) {
		first++
	}
	if keep >= 0 {
		for ; first > 0; first-- {
			if covered, _ := header(first); keep >= first+covered {
				break
			}
		}
		for first < keep && !fits(first, keep+1) {
			first++
		}
	}
	w := window{first: first, end: first}
	w.covered, sum = header(first)
	for w.end < count && sum+heights[w.end] <= h {
		sum += heights[w.end]
		w.end++
	}
	return w
}

// far returns the row out of sight that asks the most to be seen, above the window or below
// it, or -1. That's one with a loud badge, or the current page.
func (p *painter[T]) far(rows []row[T], w window, below bool) (best int, tone style.Tone) {
	from, to := 0, min(w.first+w.covered, len(rows))
	if below {
		from, to = w.end, len(rows)
	}
	best, most := -1, 0
	for i := from; i < to; i++ {
		r := &rows[i]
		how, t := 0, p.tone
		if r.item != nil {
			if p.active(r.item) {
				how = 3
			}
			if r.item.Badge != "" && loud(r.item.Tone) > how {
				how, t = loud(r.item.Tone), r.item.Tone
			}
		}
		if it := loudest(p.behind(r)); it != nil && loud(it.Tone) > how {
			how, t = loud(it.Tone), it.Tone
		}
		// The nearest of those that are as loud.
		if how > most || how == most && how > 0 && !below {
			best, most, tone = i, how, t
		}
	}
	return best, tone
}

// walkable returns the items that aren't a block or a note.
func walkable[T comparable](items []Item[T]) []*Item[T] {
	return slices.DeleteFunc(refs(items), func(it *Item[T]) bool { return it.still })
}

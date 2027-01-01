// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package markdown

import (
	"regexp"
	"sort"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/content/code"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/findbar"
	tea "charm.land/bubbletea/v2"
)

// maxMatches is how many matches a search finds at most.
const maxMatches = 10_000

// search is what [View.Search] looks for, and where it is.
type search struct {
	re    *regexp.Regexp
	found []match // in order
	at    int     // the match that was gone to, or -1
	rev   int     // goes up with each search
}

// match is where in the text of a block a match is.
type match struct{ block, from, to int }

// again looks for the matches anew, since the document changed. The one that was gone to
// keeps its number.
func (s *search) again(bs []*block) {
	s.rev++
	at := s.at
	s.found, s.at = s.found[:0], -1
	if s.re == nil {
		return
	}
	for i, b := range bs {
		if b.Kind == Divider {
			continue
		}
		for _, m := range s.re.FindAllStringIndex(b.Text, maxMatches-len(s.found)) {
			if m[1] > m[0] { // an empty match can't be seen
				s.found = append(s.found, match{i, m[0], m[1]})
			}
		}
		if len(s.found) >= maxMatches {
			break
		}
	}
	if at < len(s.found) {
		s.at = at
	}
}

// in returns the matches in block i, and the index of the first of them.
func (s *search) in(i int) (found []match, first int) {
	first = sort.Search(len(s.found), func(j int) bool { return s.found[j].block >= i })
	end := first
	for end < len(s.found) && s.found[end].block == i {
		end++
	}
	return s.found[first:end], first
}

// Search marks every match of re in the document. nil ends the search. [View.Next] and
// [View.Prev] go to them, and so do the n and N keys. A match is within a paragraph, a
// heading, a cell of a table or a block of code, and doesn't see the markup.
func (v *View) Search(re *regexp.Regexp) *View {
	v.search.re, v.search.at = re, -1
	v.search.again(v.blocks)
	return v
}

// Matches returns the number of the match that was gone to, from 1, or 0 if none was, and
// how many there are.
func (v *View) Matches() (at, total int) { return v.search.at + 1, len(v.search.found) }

// Next goes to the next match, around the end of the document, and reports whether there is
// one.
func (v *View) Next() bool { return v.step(true) }

// Prev goes to the match before, around the start of the document, and reports whether
// there is one.
func (v *View) Prev() bool { return v.step(false) }

// step goes to the match after or before the last one, or else the first from the top of
// what's in sight.
func (v *View) step(next bool) bool {
	s := &v.search
	n := len(s.found)
	if n == 0 {
		return false
	}
	switch {
	case s.at >= 0 && next:
		s.at = (s.at + 1) % n
	case s.at >= 0:
		s.at = (s.at + n - 1) % n
	default:
		s.at = v.firstFrom(v.top())
		if !next {
			s.at = (s.at + n - 1) % n
		}
	}
	v.showMatch()
	return true
}

// firstFrom returns the first match in a block that's at line or below it.
func (v *View) firstFrom(line int) int {
	i := v.posAt(line).block
	at := sort.Search(len(v.search.found), func(j int) bool { return v.search.found[j].block >= i })
	if at == len(v.search.found) {
		return 0
	}
	return at
}

// showMatch scrolls to the match that was gone to.
func (v *View) showMatch() {
	m := v.search.found[v.search.at]
	v.reveal(m.block, v.rowOf(m))
}

// Query returns what the find bar looks for.
func (v *View) Query() code.Query { return v.find.q }

// Find looks for q, and goes to the first match in or below what's in sight. It returns an
// error if q is a regular expression that isn't valid.
func (v *View) Find(q code.Query) error {
	v.find.q = q
	v.find.text.SetValue(q.Text)
	v.find.from = v.top()
	v.seek()
	return v.find.err
}

// FindKeyMap sets the keys of the find bar. Those for replacing do nothing.
func (v *View) FindKeyMap(km code.FindKeyMap) *View { v.find.keys.Set(km); return v }

// finder is the find bar.
type finder struct {
	keys  key.Keys[code.FindKeyMap]
	text  *input.Text
	q     code.Query
	err   error
	shown bool // the bar is there
	typed bool // and keys go to it
	from  int  // the line at the top when it was opened
}

func newFinder(v *View) finder {
	return finder{
		keys: key.NewKeys(code.DefaultFindKeyMap()),
		text: findbar.NewField("find").OnChange(func(m input.ChangeMsg) tea.Cmd {
			v.find.q.Text = m.Value
			v.seek()
			return nil
		}),
	}
}

// OpenFind opens the find bar under the text, with the last query, and puts the typing
// there. The / key does the same.
func (v *View) OpenFind() *View {
	fd := &v.find
	fd.from, fd.shown, fd.typed = v.top(), true, true
	fd.text.SetValue(fd.q.Text)
	if v.focus != nil {
		v.focus.Set(v.id)
	}
	v.focused = true
	v.focusFind()
	fd.text.Editor().SelectAll() // so that typing starts over
	v.seek()
	return v
}

// CloseFind closes the find bar and ends the search.
func (v *View) CloseFind() *View {
	v.find.shown, v.find.typed = false, false
	v.focusFind()
	return v.Search(nil)
}

// FindOpen reports whether the find bar is shown. After enter, it's still shown, but the
// keys go to the text again.
func (v *View) FindOpen() bool { return v.find.shown }

// Finding reports whether what's typed goes to the find bar.
func (v *View) Finding() bool { return v.find.typed }

// focusFind has the find bar take the keys while it's typed in.
func (v *View) focusFind() {
	if v.find.typed {
		v.find.text.Focus()
	} else {
		v.find.text.Blur()
	}
}

// seek looks for the query, and goes to the first match from where the bar was opened.
func (v *View) seek() {
	re, err := v.find.q.Compile()
	v.find.err = err
	v.Search(re)
	if len(v.search.found) > 0 {
		v.search.at = v.firstFrom(v.find.from)
		v.showMatch()
	}
}

// findHandlers returns the keys of the bar, which go before those of its field.
func (v *View) findHandlers() []key.Handler {
	fd := &v.find
	km := fd.keys.Get()
	option := func(b key.Binding, set *bool) key.Handler {
		return key.Do(b, func() tea.Cmd { *set = !*set; v.seek(); return nil })
	}
	return []key.Handler{
		key.Do(km.Next, func() tea.Cmd { v.Next(); return nil }),
		key.Do(km.Prev, func() tea.Cmd { v.Prev(); return nil }),
		key.Do(km.Done, func() tea.Cmd {
			fd.typed = false
			v.focusFind()
			if fd.q.Text == "" {
				v.CloseFind()
			}
			return nil
		}),
		option(km.Case, &fd.q.Case),
		option(km.Word, &fd.q.Word),
		option(km.Regexp, &fd.q.Regexp),
		key.Do(km.Close, func() tea.Cmd { v.CloseFind(); return nil }),
	}
}

func (v *View) findBar(st *Styles) bloom.Child {
	fd := &v.find
	fd.text.Intercept(v.findHandlers()...)
	at, n := v.Matches()
	bar := findbar.Bar{
		ID: v.id, Field: fd.text,
		OnField: func() { fd.typed = true; v.focusFind() },
		Look: findbar.Look{
			Sign: st.FindSign, Label: st.FindLabel, Option: st.FindOption, OptionOn: st.FindOptionOn,
			Count: st.FindCount, Error: st.FindError,
		},
		Err: fd.err, At: at, Total: n, Max: maxMatches,
		Case: &fd.q.Case, Word: &fd.q.Word, Regexp: &fd.q.Regexp,
		Changed: func() tea.Cmd { v.seek(); return nil },
		Move:    func(next bool) tea.Cmd { v.step(next); return nil },
		Close:   func() { v.CloseFind() },
	}
	return bar.Row()
}

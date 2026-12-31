// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package code

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/petals/input"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Query is what the find bar looks for.
type Query struct {
	Text string
	// Case makes it matter whether letters are upper case. Without it, that matters
	// only if Text has upper-case letters itself.
	Case bool
	// Word finds only whole words, and Regexp takes Text as a regular expression (see
	// [regexp/syntax]).
	Word, Regexp bool
}

// Compile returns the regular expression for q, or nil if its text is empty.
func (q Query) Compile() (*regexp.Regexp, error) {
	if q.Text == "" {
		return nil, nil //nolint:nilnil // There's nothing to look for.
	}
	s := q.Text
	if !q.Regexp {
		s = regexp.QuoteMeta(s)
	}
	if q.Word {
		s = `\b(?:` + s + `)\b`
	}
	if !q.exact() {
		s = "(?i)" + s
	}
	return regexp.Compile(s)
}

// exact reports whether it matters which letters are upper case.
func (q Query) exact() bool { return q.Case || strings.ContainsFunc(q.Text, unicode.IsUpper) }

// needle returns text that every match has.
func (q Query) needle() needle {
	n := needle{text: q.Text, fold: !q.exact()}
	if q.Regexp || n.fold && strings.ContainsFunc(q.Text, func(r rune) bool { return r >= utf8.RuneSelf }) {
		return needle{}
	}
	return n
}

// FindKeyMap holds the keys of the find bar while it's typed in.
type FindKeyMap struct {
	// Done gives the keys back to the text, at the match. With [View.KeepFind], it
	// goes to the next match instead.
	Done key.Binding
	// Next and Prev go from match to match.
	Next, Prev key.Binding
	// Field moves between what to find and what to replace it with. In the latter,
	// Replace replaces the match. ReplaceAll replaces them all.
	Field, Replace, ReplaceAll key.Binding
	// Case, Word and Regexp switch the options of [Query].
	Case, Word, Regexp key.Binding
	Close              key.Binding
}

// DefaultFindKeyMap returns the default keys of the find bar.
func DefaultFindKeyMap() FindKeyMap {
	return FindKeyMap{
		Done:       key.New("find.done", "done", "enter"),
		Next:       key.New("find.next", "next", "down").WithGroup("matches"),
		Prev:       key.New("find.prev", "previous", "up", "shift+enter").WithHelp("up").WithGroup("matches"),
		Field:      key.New("find.field", "find or replace", "tab", "shift+tab").WithHelp("tab"),
		Replace:    key.New("find.replace", "replace", "enter"),
		ReplaceAll: key.New("find.replace-all", "replace all", "alt+enter", "ctrl+enter"),
		Case:       key.New("find.case", "match case", "alt+c").WithSecondary(),
		Word:       key.New("find.word", "whole words", "alt+w").WithSecondary(),
		Regexp:     key.New("find.regexp", "regexp", "alt+r").WithSecondary(),
		Close:      key.New("find.close", "close", "esc"),
	}
}

var _ = key.Register(DefaultFindKeyMap())

// finder is the find bar.
type finder struct {
	keys  key.Keys[FindKeyMap]
	text  *input.Text
	with  *input.Text
	q     Query
	err   error
	shown bool // the bar is there
	typed bool // and keys go to it
	stay  bool // the next key leaves it open

	replacing bool // the second row is there
	inWith    bool // and keys go to that
	from      bloom.Pos

	onReplace func(all bool, with string) tea.Cmd
	onFind    func(m bloom.Match) tea.Cmd
}

func newFinder(v *View) finder {
	fd := finder{keys: key.NewKeys(DefaultFindKeyMap())}
	km := input.DefaultTextKeyMap()
	for _, b := range []*key.Binding{&km.Accept, &km.Submit, &km.Clear, &km.Older, &km.Newer} {
		*b = b.WithDisabled(true) // the bar has its own
	}
	field := func(hint string) *input.Text {
		in := input.NewText().KeyMap(km).Look(input.Inline).Placeholder(hint)
		in.Blur()
		return in
	}
	fd.text = field("find").OnChange(func(m input.ChangeMsg) tea.Cmd {
		v.find.q.Text = m.Value
		return v.seek()
	})
	fd.with = field("replace with").OnChange(func(input.ChangeMsg) tea.Cmd { return nil })
	return fd
}

// OpenFind opens the find bar under the text and puts the typing there, with the last
// query, or what's selected if that's on one line. It looks from the caret on. The /
// key does the same.
func (v *View) OpenFind() *View {
	fd := &v.find
	fd.from = bloom.Pos{Line: v.pos.Line}
	if v.caret {
		fd.from = v.sel.From()
	}
	if s := *v.sel; !s.Empty() && s.From().Line == s.To().Line {
		fd.q.Text, fd.q.Regexp = v.buf.TextIn(s.From(), s.To()), false
	}
	fd.text.SetValue(fd.q.Text)
	fd.shown, fd.typed, fd.inWith, fd.replacing = true, true, false, false
	v.focusFind()
	fd.text.Editor().SelectAll() // so that typing starts over
	v.look()
	if !v.sel.Empty() {
		v.search.step(fd.from, true) // it's likely the one that's selected
	}
	return v
}

// OpenReplace opens the find bar with the row for replacing. There's no such row
// unless [View.OnReplace] is set.
func (v *View) OpenReplace() *View {
	v.OpenFind()
	v.find.replacing = v.find.onReplace != nil
	return v
}

// CloseFind closes the find bar and ends the search.
func (v *View) CloseFind() *View {
	v.find.shown, v.find.typed = false, false
	v.focusFind()
	v.Search(nil)
	return v
}

// Finding reports whether what's typed goes to the find bar.
func (v *View) Finding() bool { return v.find.typed }

// FindOpen reports whether the find bar is shown. After enter, it's still shown, but
// the keys go to the view again.
func (v *View) FindOpen() bool { return v.find.shown }

// KeepFind sets whether enter leaves the typing in the find bar, as in most
// editors, so that pressing it again goes on to the next match. Otherwise, the keys go
// back to the view, as in a pager, and n and N go through the matches.
func (v *View) KeepFind(keep bool) *View { v.find.stay = keep; return v }

// Query returns what the find bar looks for.
func (v *View) Query() Query { return v.find.q }

// Find looks for q, and goes to the first match in or below what's in sight. It
// returns an error if q is a regular expression that isn't valid.
func (v *View) Find(q Query, f *bloom.Frame) error {
	v.find.q = q
	v.find.text.SetValue(q.Text)
	v.find.from = v.here(true)
	v.look()
	if v.find.err == nil && len(v.search.found) > 0 {
		v.goTo(v.find.from, true, f)
	}
	return v.find.err
}

// OnReplace sets what replaces a match in the text with what the user typed, or all of
// them with all set, for a view whose text can be edited. [View.Match] is the one to
// replace.
func (v *View) OnReplace(fn func(all bool, with string) tea.Cmd) *View {
	v.find.onReplace = fn
	return v
}

// OnFind sets fn to run when the find bar goes to a match, for example to put a caret
// there.
func (v *View) OnFind(fn func(m bloom.Match) tea.Cmd) *View { v.find.onFind = fn; return v }

// FindKeyMap sets the keys of the find bar.
func (v *View) FindKeyMap(km FindKeyMap) *View { v.find.keys.Set(km); return v }

// focusFind has the field that's typed in take the keys.
func (v *View) focusFind() {
	fd := &v.find
	fd.text.Blur()
	fd.with.Blur()
	if !fd.typed || v.focus == nil && !v.focused {
		return
	}
	if fd.inWith && fd.replacing {
		fd.with.Focus()
	} else {
		fd.text.Focus()
	}
}

// look finds the matches of the query.
func (v *View) look() {
	re, err := v.find.q.Compile()
	v.find.err = err
	v.searchFor(re, v.find.q.needle())
}

// seek looks for the query as it's typed, and goes to the first match from where the
// bar was opened.
func (v *View) seek() tea.Cmd {
	v.look()
	return v.gone(v.goTo(v.find.from, true, v.frame()))
}

// toMatch goes to the match after or before the last.
func (v *View) toMatch(next bool) tea.Cmd { return v.gone(v.goTo(v.here(next), next, v.frame())) }

func (v *View) gone(ok bool) tea.Cmd {
	if m, there := v.Match(); ok && there && v.find.onFind != nil {
		return v.find.onFind(m)
	}
	return nil
}

func (v *View) frame() *bloom.Frame {
	if v.drawn.view == nil {
		return nil
	}
	return v.drawn.view()
}

func (v *View) replace(all bool) tea.Cmd {
	if v.find.onReplace == nil || len(v.search.found) == 0 {
		return nil
	}
	if _, there := v.Match(); !there && !all {
		return v.toMatch(true)
	}
	return v.find.onReplace(all, v.find.with.Value())
}

func (v *View) option(set *bool) func() tea.Cmd {
	return func() tea.Cmd { *set = !*set; return v.seek() }
}

// findHandlers returns the keys of the bar, which go before those of its fields.
func (v *View) findHandlers() []key.Handler {
	fd := &v.find
	km := fd.keys.Get()
	replacing := func() bool { return fd.replacing }
	return []key.Handler{
		key.Do(km.Replace, func() tea.Cmd { return v.replace(false) }).When(func() bool { return fd.replacing && fd.inWith }),
		key.Do(km.ReplaceAll, func() tea.Cmd { return v.replace(true) }).When(replacing),
		key.Do(km.Next, func() tea.Cmd { return v.toMatch(true) }),
		key.Do(km.Done, func() tea.Cmd {
			if fd.stay {
				return v.toMatch(true)
			}
			fd.typed = false
			v.focusFind()
			if fd.q.Text == "" {
				v.CloseFind()
			}
			return nil
		}),
		key.Do(km.Prev, func() tea.Cmd { return v.toMatch(false) }),
		key.Do(km.Field, func() tea.Cmd {
			fd.inWith = !fd.inWith && fd.replacing
			v.focusFind()
			return nil
		}),
		key.Do(km.Case, v.option(&fd.q.Case)),
		key.Do(km.Word, v.option(&fd.q.Word)),
		key.Do(km.Regexp, v.option(&fd.q.Regexp)),
		key.Do(km.Close, func() tea.Cmd { v.CloseFind(); return nil }),
	}
}

// findBar returns the rows of the bar, or nil if it's closed.
func (v *View) findBar(st *Styles) bloom.Child {
	fd := &v.find
	if !fd.shown {
		return nil
	}
	hs := v.findHandlers()
	fd.text.Intercept(hs...)
	fd.with.Intercept(hs...)
	text := func(s string, look lipgloss.Style) bloom.TextNode { return bloom.Text(s).Style(look).NoWrap() }
	button := func(id, s, tip string, look lipgloss.Style, fn func() tea.Cmd) bloom.Child {
		return bloom.Auto(bloom.Box(lipgloss.NewStyle(), text(s, look)).ID(v.id.Sub(id)).On(on.Down(fn)).Tooltip(tip))
	}
	toggle := func(id, s, tip string, set *bool) bloom.Child {
		look := st.FindOption
		if *set {
			look = st.FindOptionOn
		}
		return button(id, s, tip, look, v.option(set))
	}
	field := func(in *input.Text, with bool) bloom.Child {
		return bloom.Fill(bloom.Box(lipgloss.NewStyle(), in).On(on.Down(func() tea.Cmd {
			fd.typed, fd.inWith = true, with
			v.focusFind()
			return on.Pass
		})))
	}

	count, look := "", st.FindCount
	at, n := v.Matches()
	switch {
	case fd.err != nil:
		count, look = "invalid", st.FindError
	case fd.q.Text == "":
	case n == 0:
		count, look = "no matches", st.FindError
	default:
		total := strconv.Itoa(n)
		if n >= maxMatches {
			total += "+"
		}
		if count = total; at > 0 {
			count = strconv.Itoa(at) + " of " + total
		}
	}
	row := bloom.Row(
		bloom.Fixed(1, text(st.FindSign, st.FindLabel)),
		field(fd.text, false),
		bloom.Auto(text(count, look)),
		toggle("case", "Aa", "Match case", &fd.q.Case),
		toggle("word", "W", "Whole words", &fd.q.Word),
		toggle("regexp", ".*", "Regular expression", &fd.q.Regexp),
		button("prev-match", "↑", "Previous match", st.FindOption, func() tea.Cmd { return v.toMatch(false) }),
		button("next-match", "↓", "Next match", st.FindOption, func() tea.Cmd { return v.toMatch(true) }),
		button("close-find", "×", "Close", st.FindOption, func() tea.Cmd { v.CloseFind(); return nil }),
	).Gap(1)
	if !fd.replacing {
		return bloom.Fixed(1, bloom.Box(st.Find, row))
	}
	return bloom.Fixed(2, bloom.Box(st.Find, bloom.Column(
		bloom.Fixed(1, row),
		bloom.Fixed(1, bloom.Row(
			bloom.Fixed(1, text(st.ReplaceSign, st.FindLabel)),
			field(fd.with, true),
			button("replace-one", "Replace", "", st.FindOption, func() tea.Cmd { return v.replace(false) }),
			button("replace-all", "All", "", st.FindOption, func() tea.Cmd { return v.replace(true) }),
		).Gap(1)),
	)))
}

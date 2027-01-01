// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package key

import (
	"maps"
	"strings"
	"sync/atomic"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
)

// Stroke is one key press, split into the modifiers held and the key
// pressed. For example, "ctrl+shift+p" is [tea.ModCtrl] and [tea.ModShift]
// with "p".
type Stroke struct {
	// Mod holds the modifiers that are held down.
	Mod tea.KeyMod
	// Key is the key pressed. It is a single character or a key's name, such
	// as "p", "G", "enter" or "space".
	Key string
}

// String writes s in the form that [Valid] accepts, such as "ctrl+shift+p".
func (s Stroke) String() string {
	var sb strings.Builder
	for _, m := range modifiers {
		if s.Mod.Contains(m.mod) {
			sb.WriteString(m.prefix)
		}
	}
	sb.WriteString(s.Key)
	return sb.String()
}

// Msg returns s as the key press message that a terminal would send. Use it,
// for example, to press a key in response to a click. The message's String
// is the same as s's, and [Binding.Matches] treats it as a press of s.
func (s Stroke) Msg() tea.KeyPressMsg {
	k := tea.KeyPressMsg{Mod: s.Mod}
	text := s.Mod&^tea.ModShift == 0
	if s.Key == spaceKey {
		k.Code = tea.KeySpace
		if s.Mod == 0 {
			k.Text = " "
		}
		return k
	}
	r, n := utf8.DecodeRuneInString(s.Key)
	switch {
	case n == len(s.Key) && n > 0:
		k.Code = r
		if text && unicode.IsPrint(r) {
			k.Text = s.Key
		}
	case codes()[s.Key] != 0:
		k.Code = codes()[s.Key]
	case n > 0:
		k.Code, k.Text = tea.KeyExtended, s.Key
	}
	return k
}

// Parse splits the key or sequence k into its key presses, in the order they
// are pressed. "ctrl+shift+p" is one key press, and "g g" is two. It returns
// an error if k isn't [Valid].
func Parse(k string) ([]Stroke, error) {
	if err := Valid(k); err != nil {
		return nil, err
	}
	out := make([]Stroke, 0, strings.Count(k, " ")+1)
	for s := range strings.FieldsSeq(k) {
		out = append(out, parseStroke(s))
	}
	return out, nil
}

// parseStroke splits one key press into its modifiers and key. It accepts
// modifiers in any order, so it can also read a key that isn't [Valid].
func parseStroke(s string) Stroke {
	var st Stroke
	for {
		j := modifierOf(s)
		if j < 0 {
			break
		}
		st.Mod |= modifiers[j].mod
		s = s[len(modifiers[j].prefix):]
	}
	st.Key = s
	return st
}

// GlyphSet sets how keys are written for people to read. Modifiers and named
// keys can be words, symbols, or caret notation. The package provides
// [Text], [Symbols] and [Compact]. An app can also make its own set, for
// example to write "cmd" for super on macOS.
//
// The program writes all keys in one set, chosen with [SetGlyphs], so every
// widget that shows a key changes with it.
type GlyphSet struct {
	// Ctrl, Alt, Shift, Meta, Hyper and Super are the text for each
	// modifier, such as "ctrl+" or "⌃". The modifiers that are held are
	// written before the key, in that order.
	Ctrl, Alt, Shift, Meta, Hyper, Super string
	// Names holds other ways to write keys, by the name that [Valid]
	// accepts, such as "enter": "↵". Any other key is written as is.
	Names map[string]string
	// Upper is the set of modifiers that cause a single letter to be written
	// in upper case, as in ⌃S and ^S.
	Upper tea.KeyMod
}

//nolint:gochecknoglobals,goconst // the sets are values to pick from; keys are named as tea names them, once per set.
var (
	// Text writes keys as bindings do: "ctrl+s", "shift+tab", "enter". It
	// works with any terminal font, and is the default.
	Text = GlyphSet{
		Ctrl: "ctrl+", Alt: "alt+", Shift: "shift+",
		Meta: "meta+", Hyper: "hyper+", Super: "super+",
	}

	// Symbols writes keys with the symbols printed on keyboards and in macOS
	// menus: "⌃S", "⇧⇥", "↵". A key is written as a word if common fonts
	// have no symbol for it, such as home and end. So are the meta and hyper
	// modifiers, because keyboards don't agree on a symbol for them.
	//
	// The app has to choose this set, because a terminal can't be asked what
	// its font has. Most monospace fonts have these symbols, and most
	// terminals borrow missing ones from another font.
	//
	// The width of ⇧ and the arrows is ambiguous. A terminal set to draw
	// them two cells wide, as for CJK text, draws them wider than bloom lays
	// them out. The text after them is then misaligned.
	Symbols = GlyphSet{
		Ctrl: "⌃", Alt: "⌥", Shift: "⇧", Meta: Text.Meta, Hyper: Text.Hyper, Super: "⌘",
		Names: map[string]string{
			"enter": "↵", "tab": "⇥", "esc": "⎋", "backspace": "⌫", "delete": "⌦",
			"up": "↑", "down": "↓", "left": "←", "right": "→",
			"pgup": "⇞", "pgdown": "⇟", "space": "␣",
		},
		Upper: tea.ModCtrl | tea.ModAlt | tea.ModShift | tea.ModSuper,
	}

	// Compact writes keys in short forms, in the caret notation of emacs and
	// nano: "^S", "M-x", "S-tab", "ret".
	Compact = GlyphSet{
		Ctrl: "^", Alt: "M-", Shift: "S-", Meta: "m-", Hyper: "H-", Super: "s-",
		Names: map[string]string{
			"enter": "ret", "esc": "esc", "backspace": "bs", "delete": "del",
			"up": "↑", "down": "↓", "left": "←", "right": "→",
			"pgup": "pgup", "pgdown": "pgdn", "space": "spc", "insert": "ins",
		},
		Upper: tea.ModCtrl,
	}
)

var (
	current atomic.Pointer[GlyphSet]
	// textGlyphs is the set the program uses until [SetGlyphs] is called. It
	// is a copy of [Text], so assigning to the exported variable doesn't
	// change it.
	textGlyphs = Text
)

// SetGlyphs sets the glyphs that the whole program writes keys in. Every
// widget that shows a key follows from its next frame. The default is
// [Text]. Choose a set that suits the app and the terminal: [Symbols] needs
// a font that has them.
func SetGlyphs(g GlyphSet) {
	g.Names = maps.Clone(g.Names)
	current.Store(&g)
}

// Glyphs returns the glyphs that the program writes keys in, set
// by [SetGlyphs].
func Glyphs() GlyphSet {
	g := *glyphs()
	g.Names = maps.Clone(g.Names)
	return g
}

// glyphs returns the program's glyphs for writing keys. Unlike [Glyphs], it
// doesn't copy the Names map, which must not be changed.
func glyphs() *GlyphSet {
	if g := current.Load(); g != nil {
		return g
	}
	return &textGlyphs
}

// Format writes the key or sequence k in the program's glyphs. k is in the
// form that [Valid] accepts. See [GlyphSet.Format].
func Format(k string) string { return glyphs().Format(k) }

// Format writes the key or sequence k in the glyphs of s. k is in the form
// that [Valid] accepts. The keys of a sequence are separated by spaces. To
// draw keys as keycaps or in brackets, use [Kbd].
func (s GlyphSet) Format(k string) string {
	var sb strings.Builder
	first := true
	for st := range strings.FieldsSeq(k) {
		if !first {
			sb.WriteByte(' ')
		}
		first = false
		s.stroke(&sb, parseStroke(st))
	}
	return sb.String()
}

// Stroke writes the key press st in the glyphs of s.
func (s GlyphSet) Stroke(st Stroke) string {
	var sb strings.Builder
	s.stroke(&sb, st)
	return sb.String()
}

func (s GlyphSet) stroke(sb *strings.Builder, st Stroke) {
	mods := [len(modifiers)]string{s.Ctrl, s.Alt, s.Shift, s.Meta, s.Hyper, s.Super}
	for i, m := range modifiers {
		if st.Mod.Contains(m.mod) {
			sb.WriteString(mods[i])
		}
	}
	if name, ok := s.Names[st.Key]; ok {
		sb.WriteString(name)
		return
	}
	if r, n := utf8.DecodeRuneInString(st.Key); st.Mod&s.Upper != 0 && n == len(st.Key) {
		sb.WriteRune(unicode.ToUpper(r))
		return
	}
	sb.WriteString(st.Key)
}

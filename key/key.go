// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package key

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
)

// Binding is an action and the keys that run it.
type Binding struct {
	// ID names the action for rebinding. It has the form
	// "<widget>.<action>", such as "listbox.up". Bindings that mean the same
	// thing share an ID, so rebinding it once changes all of them.
	ID string
	// Label says what the action does, such as "page up".
	Label string
	// Keys are the keys or sequences that press the binding, such as
	// "ctrl+r", "G" or "g g" (see [Valid]). With no keys, the binding is
	// turned off.
	Keys []string
	// Help is the text that help shows for the binding's keys, such as
	// "↑/k". It replaces the first of Keys, which is shown by default. It is
	// shown exactly as written, whatever [Glyphs] the program uses.
	Help string
	// Disabled turns the binding off but keeps its keys. A disabled binding
	// takes no keys, and bloom's Root.Bindings leaves it out, so help,
	// which-key and the palette don't list it. For a binding that only works
	// some of the time, and is listed as inactive otherwise,
	// use [Handler.When].
	Disabled bool
	// Hidden leaves the binding out of help, although it still works. Use
	// it, for example, for a second way to press something already shown.
	Hidden bool
	// Secondary leaves the binding out of short help, such as a footer,
	// which only has room for the keys that matter most. Full help, such as
	// a list of every key, still lists it. Undo in a text input is
	// an example.
	Secondary bool
	// Group names a set of bindings that short help shows as one hint. The
	// hint shows the key of each binding, labeled with Group. For example,
	// up and down in the group "move" are shown as "↑↓ move". Full help
	// lists each binding on its own.
	Group string
	// Order sets the binding's position in help, lowest first. Bindings with
	// the same Order are listed in the order that keys reach them. The
	// default is zero. For example, use -1 for the keys that move, to put
	// them first in a footer, or 1 for quit, to put it last.
	Order int
	// Weight is how important the binding is to short help. When a footer or
	// other short help is too narrow for all bindings, those with the lowest
	// Weight are left out first. The default is zero. Quit might have 1, so
	// that it is kept the longest.
	Weight int
	// Priority lets the binding take its keys before the focused node does.
	// Use it, for example, for ctrl+s to save from inside a text input. A
	// priority binding also works past a modal layer, as ctrl+c to
	// quit should.
	//
	// Two kinds of node still take keys before it. A text input takes plain
	// text first (see [CaptureText]), and an open popup takes every key
	// first (see [CaptureAll]).
	Priority bool
}

// New returns a binding with the given ID, label and keys. label says what
// the binding does.
func New(id, label string, keys ...string) Binding {
	return Binding{ID: id, Label: label, Keys: keys}
}

// WithHelp returns b with k as its [Binding.Help].
func (b Binding) WithHelp(k string) Binding {
	b.Help = k
	return b
}

// WithKeys returns b with keys in place of its own. Use it where you want
// defaults other than the widget's.
func (b Binding) WithKeys(keys ...string) Binding {
	b.Keys = keys
	return b
}

// WithPriority returns b as a [Binding.Priority] binding.
func (b Binding) WithPriority() Binding {
	b.Priority = true
	return b
}

// WithHidden returns b as a [Binding.Hidden] binding, left out of help.
func (b Binding) WithHidden() Binding {
	b.Hidden = true
	return b
}

// WithSecondary returns b as a [Binding.Secondary] binding, which only full
// help lists.
func (b Binding) WithSecondary() Binding {
	b.Secondary = true
	return b
}

// WithGroup returns b in the [Binding.Group] named group. Short help shows
// the group as one hint, labeled with that name.
func (b Binding) WithGroup(group string) Binding {
	b.Group = group
	return b
}

// WithOrder returns b with [Binding.Order] n. Help lists the lowest first.
func (b Binding) WithOrder(n int) Binding {
	b.Order = n
	return b
}

// WithWeight returns b with [Binding.Weight] n. Short help keeps it over
// bindings of lower weight.
func (b Binding) WithWeight(n int) Binding {
	b.Weight = n
	return b
}

// WithDisabled returns b with [Binding.Disabled] set to disabled.
func (b Binding) WithDisabled(disabled bool) Binding {
	b.Disabled = disabled
	return b
}

// Enabled reports whether b has keys and isn't disabled.
func (b Binding) Enabled() bool { return !b.Disabled && len(b.Keys) > 0 }

// HelpKey returns the text that help shows for b's key. It is
// [Binding.Help], or else the first of b's keys as written, or "" if b has
// neither. Use [Binding.Glyph] to get the key in the program's glyphs.
func (b Binding) HelpKey() string {
	if b.Help != "" || len(b.Keys) == 0 {
		return b.Help
	}
	return b.Keys[0]
}

// Glyph returns the text that help shows for b's key, in the program's
// glyphs (see [SetGlyphs]). It is [Binding.Help] as written, or else the
// first of b's keys, or "" if b has neither. To draw the key as a keycap or
// in brackets, use [Kbd.Binding].
func (b Binding) Glyph() string {
	if b.Help != "" || len(b.Keys) == 0 {
		return b.Help
	}
	return Format(b.Keys[0])
}

// Matches reports whether msg presses b. It does if b is enabled and msg is
// one of its keys. Use it to match keys in an Update. It never matches a
// sequence, which needs [Binding.Match].
func (b Binding) Matches(msg tea.KeyPressMsg) bool {
	if !b.Enabled() {
		return false
	}
	for _, k := range b.Keys {
		if is(msg, k) {
			return true
		}
	}
	return false
}

// Matches reports whether msg presses any of bs.
func Matches(msg tea.KeyPressMsg, bs ...Binding) bool {
	for i := range bs {
		if bs[i].Matches(msg) {
			return true
		}
	}
	return false
}

// Match is how far a series of key presses goes toward pressing a binding.
type Match uint8

const (
	// NoMatch means that the keys press none of the binding's keys.
	NoMatch Match = iota
	// Partial means that the keys start one of the binding's sequences,
	// which more keys may finish.
	Partial
	// Full means that the keys are one of the binding's keys or sequences.
	Full
)

var matchNames = [...]string{"none", "partial", "full"}

// String returns the match's name, such as "partial".
func (m Match) String() string {
	if int(m) < len(matchNames) {
		return matchNames[m]
	}
	return "match(" + strconv.Itoa(int(m)) + ")"
}

// Match reports how far pressed, the key presses in the order they came,
// goes toward b. It returns [Full] if they are one of b's keys or sequences,
// and [Partial] if they start one of its sequences. A full match wins over a
// partial one. Otherwise, or if b isn't enabled, it returns [NoMatch].
func (b Binding) Match(pressed ...tea.KeyPressMsg) Match {
	if !b.Enabled() || len(pressed) == 0 {
		return NoMatch
	}
	best := NoMatch
	for _, k := range b.Keys {
		switch matchSeq(k, pressed) {
		case Full:
			return Full
		case Partial:
			best = Partial
		case NoMatch:
		}
	}
	return best
}

// matchSeq reports how far pressed goes toward k, a key or a sequence.
func matchSeq(k string, pressed []tea.KeyPressMsg) Match {
	i := 0
	for stroke := range strings.FieldsSeq(k) {
		if i == len(pressed) {
			return Partial
		}
		if !is(pressed[i], stroke) {
			return NoMatch
		}
		i++
	}
	if i == len(pressed) && i > 0 {
		return Full
	}
	return NoMatch
}

// HasPrefix reports whether the key or sequence k starts with the keys of
// prefix. Use it, for example, to list the sequences that continue the keys
// pressed so far. Both are written in the form that [Valid] accepts.
func HasPrefix(k, prefix string) bool {
	ks, ps := strings.Fields(k), strings.Fields(prefix)
	if len(ps) > len(ks) {
		return false
	}
	for i := range ps {
		if ks[i] != ps[i] {
			return false
		}
	}
	return true
}

// Valid returns an error unless k is a key or sequence that a binding can
// use. A sequence is several keys separated by spaces.
//
// Each key is a single character or a key's name, such as "enter" or "f5".
// It may follow modifiers in the order ctrl, alt, shift, meta, hyper, super,
// as [tea.KeyPressMsg.String] writes them. Space is written "space". An
// uppercase letter is written as itself: "G", not "shift+g".
func Valid(k string) error {
	strokes := strings.Fields(k)
	if len(strokes) == 0 {
		return errors.New("key: no key")
	}
	for _, s := range strokes {
		if err := validStroke(s); err != nil {
			if len(strokes) > 1 {
				err = fmt.Errorf("%q: %w", s, err)
			}
			return fmt.Errorf("key %q: %w", k, err)
		}
	}
	return nil
}

func validStroke(s string) error {
	rest, last, shiftOnly := s, -1, false
	for {
		j := modifierOf(rest)
		if j < 0 {
			break
		}
		if j <= last {
			return errors.New("modifiers go once each, in the order ctrl, alt, shift, meta, hyper, super")
		}
		shiftOnly = last < 0 && modifiers[j].mod == tea.ModShift
		last = j
		rest = rest[len(modifiers[j].prefix):]
	}
	if utf8.RuneCountInString(rest) == 1 {
		r, _ := utf8.DecodeRuneInString(rest)
		switch {
		case r == ' ':
			return errors.New("write space as \"space\"")
		case !unicode.IsPrint(r):
			return fmt.Errorf("unknown key %q", rest)
		case shiftOnly && last == modifierIndex(tea.ModShift) && unicode.IsLower(r):
			// Shift with a lowercase letter types an uppercase one, and that
			// is the character the terminal reports.
			return errors.New("write the character shift types, such as \"G\" for shift+g")
		}
		return nil
	}
	if _, ok := codes()[rest]; ok || rest == spaceKey {
		return nil
	}
	if last < 0 && isGrapheme(rest) {
		return nil
	}
	return fmt.Errorf("unknown key %q", rest)
}

// isGrapheme reports whether s could be the text of a single key press that
// has several runes, such as an emoji with a skin tone. That is the case if
// none of its runes are ASCII, spaces or controls, which rules out names
// of keys.
func isGrapheme(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool {
		return r <= unicode.MaxASCII || unicode.IsSpace(r) || unicode.IsControl(r)
	})
}

// modifierOf returns the index in modifiers of the modifier that s starts
// with, or -1. A modifier only counts if a key follows it.
func modifierOf(s string) int {
	for i, m := range modifiers {
		if len(s) > len(m.prefix) && strings.HasPrefix(s, m.prefix) {
			return i
		}
	}
	return -1
}

// modifierIndex returns the index in modifiers of mod.
func modifierIndex(mod tea.KeyMod) int {
	for i, m := range modifiers {
		if m.mod == mod {
			return i
		}
	}
	return -1
}

// spaceKey is how the space bar is written. It is the same as
// in [tea.Key.Keystroke].
const spaceKey = "space"

// modifiers lists the modifiers in the order that [tea.Key.Keystroke] writes
// them. left and right are the keys for the modifier itself. When one of
// them is pressed, the modifier isn't written as a prefix too.
var modifiers = [...]struct {
	mod         tea.KeyMod
	prefix      string
	left, right rune
}{
	{tea.ModCtrl, "ctrl+", tea.KeyLeftCtrl, tea.KeyRightCtrl},
	{tea.ModAlt, "alt+", tea.KeyLeftAlt, tea.KeyRightAlt},
	{tea.ModShift, "shift+", tea.KeyLeftShift, tea.KeyRightShift},
	{tea.ModMeta, "meta+", tea.KeyLeftMeta, tea.KeyRightMeta},
	{tea.ModHyper, "hyper+", tea.KeyLeftHyper, tea.KeyRightHyper},
	{tea.ModSuper, "super+", tea.KeyLeftSuper, tea.KeyRightSuper},
}

// names maps key codes to the names that [tea.Key.Keystroke] writes, such as
// "enter". It is built from Keystroke once, so the two can't differ.
var names = sync.OnceValue(func() map[rune]string {
	out := map[rune]string{}
	add := func(c rune) {
		if s := (tea.Key{Code: c}).Keystroke(); s != string(c) && s != string(utf8.RuneError) {
			out[c] = s
		}
	}
	for c := range rune(unicode.MaxASCII + 1) {
		add(c)
	}
	for c := tea.KeyExtended + 1; c < tea.KeyExtended+1024; c++ {
		add(c)
	}
	return out
})

// codes maps the names in [names] to key codes. A key of the main part of the keyboard goes
// before one of the keypad, and a left one before a right one, where both have the name.
var codes = sync.OnceValue(func() map[string]rune {
	out := map[string]rune{}
	for c, n := range names() {
		if was, ok := out[n]; !ok || c < was {
			out[n] = c
		}
	}
	return out
})

// is reports whether msg.String() == s without building the string. It
// avoids the allocation because it runs for every binding that a key
// press reaches.
func is(msg tea.KeyPressMsg, s string) bool {
	if msg.Text != "" && msg.Text != " " {
		return s == msg.Text
	}
	for _, m := range modifiers {
		if msg.Mod.Contains(m.mod) && msg.Code != m.left && msg.Code != m.right {
			if !strings.HasPrefix(s, m.prefix) {
				return false
			}
			s = s[len(m.prefix):]
		}
	}
	if name, ok := names()[msg.Code]; ok {
		return s == name
	}
	code := msg.Code
	if msg.BaseCode != 0 && (code > unicode.MaxASCII || !unicode.IsPrint(code)) {
		code = msg.BaseCode
	}
	switch code {
	case tea.KeySpace:
		return s == spaceKey
	case tea.KeyExtended:
		return s == msg.Text
	}
	if !utf8.ValidRune(code) {
		code = utf8.RuneError
	}
	r, n := utf8.DecodeRuneInString(s)
	return n == len(s) && r == code && (r != utf8.RuneError || n == 3)
}

// IsText reports whether msg types text, such as "a", "G" or a space. A
// chord such as ctrl+a and a key such as enter don't. A node that captures
// text (see [CaptureText]) takes text before priority bindings.
func IsText(msg tea.KeyPressMsg) bool {
	return msg.Text != "" && msg.Mod&^(tea.ModShift|tea.ModCapsLock|tea.ModNumLock) == 0
}

// TypesText reports whether k, a key or sequence of a binding, starts with a
// key that types text. Examples are "q", "G", "space" and "space f".
//
// A node that captures text takes such a key, so a sequence that starts with
// it never runs there. Use TypesText in a widget that text is typed into,
// such as a filter, to drop those keys from the bindings that work alongside
// the typing.
func TypesText(k string) bool {
	strokes, err := Parse(k)
	if err != nil || len(strokes) == 0 {
		return false
	}
	s := strokes[0]
	return s.Mod&^tea.ModShift == 0 && (s.Key == spaceKey || utf8.RuneCountInString(s.Key) == 1)
}

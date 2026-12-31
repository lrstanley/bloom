// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package glyphs

import (
	_ "embed"
	"strings"
	"sync"
)

// emoji are the emoji, as package internal/gen writes them. Like names, the linker
// leaves them out of a program that doesn't call [Emoji].
//
//go:embed data/emoji.bz2
var emoji string

// Tone is a skin tone for the emoji that come in them (see [Model.SetTone]).
type Tone uint8

const (
	// ToneNone is the yellow that emoji have without a skin tone.
	ToneNone Tone = iota
	ToneLight
	ToneMediumLight
	ToneMedium
	ToneMediumDark
	ToneDark
)

// tones are the names of the skin tones, and the characters that ask for them.
var tones = [...]struct{ name, text string }{
	{"no skin tone", ""},
	{"light skin tone", "\U0001f3fb"},
	{"medium-light skin tone", "\U0001f3fc"},
	{"medium skin tone", "\U0001f3fd"},
	{"medium-dark skin tone", "\U0001f3fe"},
	{"dark skin tone", "\U0001f3ff"},
}

// Tones returns every tone, from [ToneNone] to [ToneDark].
func Tones() []Tone {
	return []Tone{ToneNone, ToneLight, ToneMediumLight, ToneMedium, ToneMediumDark, ToneDark}
}

// String returns the tone's name, such as "medium-dark skin tone".
func (t Tone) String() string { return tones[t.valid()].name }

func (t Tone) valid() Tone {
	if int(t) < len(tones) {
		return t
	}
	return ToneNone
}

// groups are the short names of the groups of emoji, for their tabs.
var groups = map[string]string{
	"Smileys & Emotion": "Smileys", "People & Body": "People", "Animals & Nature": "Nature",
	"Food & Drink": "Food", "Travel & Places": "Travel",
}

var (
	readingEmoji sync.Once
	knownEmoji   []Set
)

// Emoji returns the emoji of Unicode in their groups, in the order that keyboards show
// them in. They're found by keywords too, such as "lol". Those that come in skin tones
// have them (see [Glyph] Toned). Where an emoji of several people can mix tones, only
// those with the same one for all are there.
//
// Terminals draw emoji in their own colors, which can't be dimmed, so use
// [Model.OnlyMatches] with them. Many terminals draw emoji made of several characters,
// such as families and flags, as more than one, or in another width than programs
// expect. The emoji are shared between all that ask for them. Don't change them.
func Emoji() []Set {
	readingEmoji.Do(func() { knownEmoji = parseEmoji(unpack(emoji)) })
	return append([]Set(nil), knownEmoji...)
}

// parseEmoji returns the groups in text, whose format is that of package internal/gen.
func parseEmoji(text string) []Set {
	var out []Set
	for line := range strings.Lines(text) {
		line = strings.TrimSuffix(line, "\n")
		if name, ok := strings.CutPrefix(line, "="); ok {
			out = append(out, Set{Name: name, Label: groups[name]})
			continue
		}
		marked, rest, ok := strings.Cut(line, "\t")
		if !ok || len(out) == 0 {
			return nil
		}
		name, words, _ := strings.Cut(rest, ";")
		g := Glyph{Text: marked, Name: name, Keywords: words}
		if strings.ContainsAny(marked, "~^") {
			g.Text = strings.NewReplacer("~", "", "^", "\ufe0f").Replace(marked)
			g.Toned = func(t Tone) string {
				if t = t.valid(); t == ToneNone {
					return g.Text
				}
				return strings.ReplaceAll(strings.ReplaceAll(marked, "~", tones[t].text), "^", tones[t].text)
			}
		}
		s := &out[len(out)-1]
		s.Glyphs = append(s.Glyphs, g)
	}
	return out
}

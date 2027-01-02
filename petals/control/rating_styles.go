// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package control

import (
	"strconv"

	"bloomfx.dev/bloom/style"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// RatingLook is which symbols a [Rating] is drawn with.
type RatingLook uint8

const (
	// RatingStars are "★★★½☆".
	RatingStars RatingLook = iota
	// RatingHearts are "♥♥♥½♡".
	RatingHearts
	// RatingDots are "●●●◐○".
	RatingDots
)

var ratingLookNames = [...]string{"stars", "hearts", "dots"}

// String returns the look's name, such as "stars".
func (l RatingLook) String() string {
	if int(l) < len(ratingLookNames) {
		return ratingLookNames[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// RatingLooks returns every look, from [RatingStars] to [RatingDots].
func RatingLooks() []RatingLook { return []RatingLook{RatingStars, RatingHearts, RatingDots} }

// Tone returns the tone that suits the look: [style.Warning], which is
// yellow in most themes, for stars, [style.Danger] for hearts, and
// [style.Primary] for dots.
func (l RatingLook) Tone() style.Tone {
	switch l {
	case RatingStars:
		return style.Warning
	case RatingHearts:
		return style.Danger
	case RatingDots:
	}
	return style.Primary
}

// RatingGlyphs holds the symbols of a [Rating]. They can be more than one
// cell wide, and the narrower ones are padded to the width of the widest.
type RatingGlyphs struct {
	// Full is a symbol that the score covers, Half one that it covers half
	// of, and Empty one that it doesn't reach. If Half is empty, scores are
	// drawn to the nearest whole symbol, which is only for a rating without
	// [Rating.Half] steps.
	Full, Half, Empty string
}

// width returns how many cells wide each symbol is.
func (g RatingGlyphs) width(method ansi.Method) int {
	return max(method.StringWidth(g.Full), method.StringWidth(g.Half), method.StringWidth(g.Empty), 1)
}

// RatingStyles holds how a [Rating] looks. Make one for a look and a tone
// with [RatingStylesFor].
type RatingStyles struct {
	// Glyphs holds the symbols.
	Glyphs RatingGlyphs

	// Full styles the symbols that the score covers, all or half of, and
	// Empty the rest.
	Full, Empty lipgloss.Style
	// Preview styles what a click would add to the score, while the pointer
	// is over the symbols, and the score it would give.
	Preview lipgloss.Style
	// Disabled styles the symbols and the text while the rating is disabled.
	Disabled lipgloss.Style
	// Value styles the score after the symbols, and Count the number of
	// scores after that.
	Value, Count lipgloss.Style

	// Space is how many cells there are between the symbols. With
	// [Rating.Half] steps, there's at least one between symbols that are one
	// cell wide.
	Space int
	// Gap is how many cells there are between the symbols, the score and the
	// count.
	Gap int
}

// DefaultRatingStyles returns the styles of [RatingStars] in their own tone, on
// sc.
func DefaultRatingStyles(sc style.Scope) RatingStyles {
	return RatingStylesFor(sc, RatingStars, RatingStars.Tone())
}

// RatingStylesFor returns the styles of a rating drawn as look, on sc, with
// the filled symbols in tone. [RatingLook.Tone] is the one that suits the
// look.
//
// The symbols are hollow where the score doesn't reach, so that it can be
// read where no colors show. The keyboard's focus underlines them.
func RatingStylesFor(sc style.Scope, look RatingLook, tone style.Tone) RatingStyles {
	s := RatingStyles{
		Glyphs:   RatingGlyphs{Full: "★", Half: "½", Empty: "☆"},
		Full:     sc.ToneText(tone),
		Empty:    sc.Subtle(),
		Preview:  sc.Text().Bold(true),
		Disabled: sc.Subtle(),
		Value:    sc.Text(),
		Count:    sc.Muted(),
		Gap:      1,
	}
	switch look {
	case RatingHearts:
		s.Glyphs = RatingGlyphs{Full: "♥", Half: "½", Empty: "♡"}
	case RatingDots:
		s.Glyphs = RatingGlyphs{Full: "●", Half: "◐", Empty: "○"}
	case RatingStars:
	}
	return s
}

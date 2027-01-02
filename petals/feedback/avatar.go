// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package feedback

import (
	"hash/fnv"
	"iter"
	"strconv"
	"strings"
	"unicode"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/fit"
	"bloomfx.dev/petals/internal/styled"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Presence is whether someone is around, which a dot after their [Avatar]
// shows.
type Presence uint8

const (
	// NoPresence shows no dot, for when it isn't known.
	NoPresence Presence = iota
	// Online is someone who is around: ●.
	Online
	// Away is someone who is online but hasn't done anything for a while: ◐.
	Away
	// Busy is someone who doesn't want to be disturbed: ⊖.
	Busy
	// Offline is someone who isn't around: ○.
	Offline
)

var presenceNames = [...]string{"none", "online", "away", "busy", "offline"}

// String returns the presence's name, such as "online".
func (p Presence) String() string {
	if int(p) < len(presenceNames) {
		return presenceNames[p]
	}
	return "presence(" + strconv.Itoa(int(p)) + ")"
}

// Avatar stands for a person by their initials, with an optional dot for
// their [Presence]. Its tooltip has their name. Make one with [NewAvatar].
//
// An avatar takes no keys, focus or messages, so a program can make one each
// time it's drawn, or keep it in the model.
type Avatar struct {
	name     string
	initials string
	presence Presence
	tone     style.Tone
	variant  style.Variant
	styles   styled.Styles[AvatarStyles]
}

// NewAvatar returns the avatar of the person called name, such as "LS" for
// "Liam Stanley" (see [Initials]). It's solid, in a tone picked from the name,
// so that a person has the same one everywhere.
func NewAvatar(name string) *Avatar {
	a := &Avatar{name: name, tone: AvatarTone(name)}
	a.styles = styled.New(func(sc style.Scope) AvatarStyles { return AvatarStylesFor(sc, a.tone, a.variant) })
	return a
}

// Initials sets the initials, for when those that [Initials] takes from the
// name aren't right.
func (a *Avatar) Initials(s string) *Avatar { a.initials = s; return a }

// Presence sets the dot after the initials. The default is [NoPresence],
// which shows none.
func (a *Avatar) Presence(p Presence) *Avatar { a.presence = p; return a }

// Tone sets the tone, in place of the one picked from the name.
func (a *Avatar) Tone(t style.Tone) *Avatar { a.tone = t; return a.restyle() }

// Variant sets how much the avatar stands out. The default is [style.Solid].
func (a *Avatar) Variant(v style.Variant) *Avatar { a.variant = v; return a.restyle() }

func (a *Avatar) restyle() *Avatar { a.styles.Reset(); return a }

// Styles sets how the avatar looks, whatever the theme. It replaces the
// styles of its tone and its [Avatar.Variant].
func (a *Avatar) Styles(s AvatarStyles) *Avatar { a.styles.Set(s); return a }

// StylesFunc sets fn to return the avatar's styles, in place of those of its
// tone and its [Avatar.Variant]. fn runs each time the avatar is drawn, with
// the scope of the theme and layer it's drawn on (see [bloom.Context.Theme]).
func (a *Avatar) StylesFunc(fn func(sc style.Scope) AvatarStyles) *Avatar {
	a.styles.Func(fn)
	return a
}

// avatarTones are the tones that [AvatarTone] picks from. Neutral would look like
// nobody's, and danger like something is wrong.
var avatarTones = [...]style.Tone{style.Primary, style.Secondary, style.Info, style.Success, style.Warning}

// AvatarTone returns a tone for name, which is always the same for the same name.
// An [Avatar] is in it by default. Use it to give something else of the same
// person that tone, such as their name in a chat.
func AvatarTone(name string) style.Tone {
	h := fnv.New32a()
	_, _ = h.Write([]byte(name)) // never fails
	return avatarTones[h.Sum32()%uint32(len(avatarTones))]
}

// Initials returns the initials of name, at most two cells wide, as measured
// with [ansi.GraphemeWidth]. They are the first letters of its first and last
// words, in upper case, or the first two letters of a single word. An address
// counts up to its "@", a handle such as "@mika" counts after it, and a single
// word is split at dots, dashes and underscores. If name has no letters or
// digits, Initials returns "?".
func Initials(name string) string { return initials(name, ansi.GraphemeWidth) }

func initials(name string, method ansi.Method) string {
	name, _, _ = strings.Cut(strings.TrimPrefix(ansi.Strip(name), "@"), "@")
	first := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
	other := func(r rune) bool { return !first(r) && !unicode.IsMark(r) }
	// A mark at the start of a word is what's left of an emoji before it.
	wordsOf := func(parts iter.Seq[string]) (words []string) {
		for w := range parts {
			if i := strings.IndexFunc(w, first); i >= 0 {
				words = append(words, strings.TrimRightFunc(w[i:], other))
			}
		}
		return words
	}
	words := wordsOf(strings.FieldsSeq(name))
	if len(words) == 1 {
		words = wordsOf(strings.FieldsFuncSeq(words[0], other))
	}
	if len(words) == 0 {
		return "?"
	}
	letters := func(s string, n int) string {
		var sb strings.Builder
		for g := range graphemes(s, method) {
			if n == 0 {
				break
			}
			n--
			sb.WriteString(g)
		}
		return strings.ToUpper(sb.String())
	}
	out := letters(words[0], 2)
	if len(words) > 1 {
		out = letters(words[0], 1) + letters(words[len(words)-1], 1)
	}
	return fit.Clip(out, 2, "", method)
}

// Layout implements [bloom.Child]. The avatar is one line at its natural size.
func (a *Avatar) Layout(ctx bloom.Context) bloom.Child {
	st, method := a.styles.Ref(ctx), ctx.WidthMethod()
	text := a.initials
	if text == "" {
		text = initials(a.name, method)
	}
	parts := []bloom.Child{fixed(st.before()+st.ink().Render(text)+st.after(), method)}
	tip := a.name
	if a.presence != NoPresence {
		m := st.mark(a.presence)
		parts = append(parts, fixed(strings.Repeat(" ", max(st.Gap, 0))+m.Style.Render(m.Glyph), method))
		tip = strings.TrimPrefix(tip+", "+a.presence.String(), ", ")
	}
	row := bloom.Row(parts...)
	if tip != "" {
		row = row.Tooltip(tip).NoTooltip()
	}
	return natural(row)
}

// PresenceMark is the dot that shows a [Presence].
type PresenceMark struct {
	// Glyph is the dot, such as "●". Style draws it.
	Glyph string
	Style lipgloss.Style
}

// AvatarStyles is how an [Avatar] looks. Make them with [AvatarStylesFor].
type AvatarStyles struct {
	BadgeStyles // of the initials

	// Online, Away, Busy and Offline are the dots after the initials.
	Online, Away, Busy, Offline PresenceMark
	// Gap is the number of cells between the initials and the dot.
	Gap int
}

// DefaultAvatarStyles returns the styles of a [style.Primary] [style.Solid]
// avatar, for drawing on sc.
func DefaultAvatarStyles(sc style.Scope) AvatarStyles {
	return AvatarStylesFor(sc, style.Primary, style.Solid)
}

// AvatarStylesFor returns the styles of an avatar in tone t and variant v, for
// drawing on sc. The initials are drawn as a badge is (see [BadgeStylesFor]).
// Each presence has a dot of its own shape, so it isn't shown by color alone:
//
//	online    LS ●
//	away      LS ◐
//	busy      LS ⊖
//	offline   LS ○
func AvatarStylesFor(sc style.Scope, t style.Tone, v style.Variant) AvatarStyles {
	return AvatarStyles{
		BadgeStyles: BadgeStylesFor(sc, t, v),
		Online:      PresenceMark{Glyph: "●", Style: sc.ToneText(style.Success)},
		Away:        PresenceMark{Glyph: "◐", Style: sc.ToneText(style.Warning)},
		Busy:        PresenceMark{Glyph: "⊖", Style: sc.ToneText(style.Danger)},
		Offline:     PresenceMark{Glyph: "○", Style: sc.Muted()},
		Gap:         1,
	}
}

// mark returns the dot of p, or an empty one for [NoPresence].
func (s *AvatarStyles) mark(p Presence) PresenceMark {
	switch p {
	case Online:
		return s.Online
	case Away:
		return s.Away
	case Busy:
		return s.Busy
	case Offline:
		return s.Offline
	case NoPresence:
	}
	return PresenceMark{}
}

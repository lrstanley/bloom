// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package input

import (
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Slot is a kind of character that a [Segment] holds.
type Slot uint8

const (
	// SlotDigit takes the digits 0 to 9.
	SlotDigit Slot = iota
	// SlotHex takes hexadecimal digits, in either case.
	SlotHex
	// SlotLetter takes letters.
	SlotLetter
	// SlotAlnum takes letters and digits.
	SlotAlnum
)

var slotNames = [...]string{"digit", "hex", "letter", "alnum"}

// String returns the slot's name, such as "digit".
func (s Slot) String() string {
	if int(s) < len(slotNames) {
		return slotNames[s]
	}
	return "slot(" + strconv.Itoa(int(s)) + ")"
}

// takes reports whether the slot takes r.
func (s Slot) takes(r rune) bool {
	digit := IsDigit(r)
	switch s {
	case SlotHex:
		return digit || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F'
	case SlotLetter:
		return unicode.IsLetter(r)
	case SlotAlnum:
		return digit || unicode.IsLetter(r)
	case SlotDigit:
	}
	return digit
}

// base returns the base of the numbers the slot can write, or 0 if it can't
// write numbers.
func (s Slot) base() int {
	switch s {
	case SlotDigit:
		return 10
	case SlotHex:
		return 16
	case SlotLetter, SlotAlnum:
	}
	return 0
}

// Mask is the template of a [Masked] input: segments to fill in, and the
// literal text around them.
//
// [DateMask], [TimeMask], [DurationMask], [IPv4Mask], [IPv4PortMask],
// [CIDRMask], [MACMask] and [HexColorMask] make the common ones, and
// [Template] makes one from a string. For anything else, fill in the struct.
type Mask struct {
	// Prefix is the literal text before the first segment.
	Prefix string
	// Segments are the parts to fill in. There must be at least one.
	Segments []Segment
	// Parse, if it's set, reads text in a format that the segments can't be
	// filled from in order, such as "90m" for a duration. It returns the text
	// of each segment. If ok is false, the text is read the usual way (see
	// [Masked.SetValue]). It gets text that's pasted or set, not typed keys.
	Parse func(s string) (values []string, ok bool)

	// strict has text that Parse doesn't read be refused if only a part of it
	// fits. Otherwise the start of the date 2026-11-28 would be the time 20:26.
	strict bool
}

// Segment is a part of a [Mask] to fill in, such as the month of a date.
//
// A segment with a range, from Low and High or from Range, is a number.
// Up and down step it, a value outside the range is an error, and zeros at
// its start are dropped or added to fit its width.
//
// A segment with Choices holds one of them, such as AM or PM. Up and down
// step through them. Typing the start of one picks it, as soon as no other
// starts the same way.
type Segment struct {
	// Name says what the segment is, for its error, for example "month".
	Name string
	// Choices, if it's set, lists the texts it can hold. They're typed in either
	// case. If it's left with only the start of one, the first that starts so is
	// put in. Slots, Width, MinWidth, Low, High, Range, Pad and Map don't apply.
	Choices []string
	// Slots is the kind of character it holds.
	Slots Slot
	// Width is the most characters it holds. MinWidth is the fewest that fill
	// it in, or 0 if it must be full.
	Width, MinWidth int
	// After is the literal text after the segment, such as "-".
	After string

	// Placeholder is shown while the segment is empty. What's left of it also
	// shows after the characters typed so far, up to MinWidth. The default is
	// a "_" for each character.
	Placeholder string
	// Default is the segment's value while it's empty, so that it can be left
	// out. It's shown as the placeholder.
	Default string

	// Low and High are the least and greatest values of a number. If both are
	// 0, the segment has no range.
	Low, High int
	// Range, if it's set, returns the range instead, given the text of every
	// segment. For example, the last day depends on the month.
	Range func(values []string) (low, high int)
	// Start is the number that stepping an empty segment gives, as near as the
	// range allows. For Choices, it's the index of one.
	Start int
	// Wrap has a step past either end of the range go on from the other end.
	Wrap bool
	// Pad puts zeros before a number that's shorter than MinWidth once it's
	// left, so "3" can be typed for "03". The caret also moves on as soon as
	// another digit would take the number past its range.
	Pad bool

	// Map, if it's set, changes each character as it's put in, for example
	// [unicode.ToUpper].
	Map func(r rune) rune
}

// IPv4Mask returns the mask of an IPv4 address such as 10.0.4.12.
func IPv4Mask() Mask {
	segs := make([]Segment, 4)
	for i := range segs {
		segs[i] = Segment{Name: "octet", Width: 3, MinWidth: 1, After: ".", High: 255}
	}
	segs[3].After = ""
	return Mask{Segments: segs}
}

// IPv4PortMask returns the mask of an IPv4 address and a port such as
// 10.0.4.12:8080. The value can be read with [net/netip.ParseAddrPort].
func IPv4PortMask() Mask {
	m := IPv4Mask()
	m.Segments[3].After = ":"
	m.Segments = append(m.Segments, Segment{Name: "port", Width: 5, MinWidth: 1, Low: 1, High: 65535})
	return m
}

// CIDRMask returns the mask of a block of IPv4 addresses such as
// 10.0.0.0/24.
func CIDRMask() Mask {
	m := IPv4Mask()
	m.Segments[3].After = "/"
	m.Segments = append(m.Segments, Segment{Name: "prefix", Width: 2, MinWidth: 1, High: 32})
	return m
}

// MACMask returns the mask of a MAC address such as 3c:22:fb:00:1a:2b, in
// lowercase. Text pasted in the forms 3C-22-FB-00-1A-2B and 3c22.fb00.1a2b is
// rewritten to match.
func MACMask() Mask {
	segs := make([]Segment, 6)
	for i := range segs {
		segs[i] = Segment{Name: "byte", Slots: SlotHex, Width: 2, After: ":", High: 0xff, Wrap: true, Pad: true, Map: unicode.ToLower}
	}
	segs[5].After = ""
	return Mask{Segments: segs}
}

// HexColorMask returns the mask of a color such as #ff6f91, in lowercase.
// Each of red, green and blue is a segment. The short form is rewritten to
// match when it's pasted, so #f69 is put in as #ff6699.
func HexColorMask() Mask {
	channel := func(name, placeholder string) Segment {
		return Segment{Name: name, Slots: SlotHex, Width: 2, Placeholder: placeholder, High: 0xff, Pad: true, Map: unicode.ToLower}
	}
	return Mask{
		Prefix:   "#",
		Segments: []Segment{channel("red", "rr"), channel("green", "gg"), channel("blue", "bb")},
		Parse: func(s string) ([]string, bool) {
			s = strings.TrimPrefix(s, "#")
			if len(s) != 3 {
				return nil, false
			}
			return []string{s[:1] + s[:1], s[1:2] + s[1:2], s[2:] + s[2:]}, true
		},
	}
}

// Template returns the mask written as s. In it, each run of one of these
// characters is a segment, and everything else is literal text:
//
//	9  a digit
//	H  a hexadecimal digit
//	A  a letter
//	*  a letter or a digit
//
// A backslash makes the character after it literal. For example, a phone
// number is "(999) 999-9999". Others that fit are:
//
//	9999 9999 9999 9999        a card number
//	99/99                      a card's expiry date
//	*****-*****-*****-*****    a license key
//	\S\N-AA999999              a serial number
//	A9A 9A9                    a Canadian postal code
//
// The segments must be full, and have no range. To change that, change the
// mask's Segments, for example to check that the month of an expiry date is
// 1 to 12, or to put letters in uppercase. To check the value as a whole, such
// as the last digit of a card number, use [Masked.Validate].
func Template(s string) Mask {
	var m Mask
	literal := func(r rune) {
		if n := len(m.Segments); n > 0 {
			m.Segments[n-1].After += string(r)
		} else {
			m.Prefix += string(r)
		}
	}
	escaped := false
	var last rune // the slot that the run being read is of, or 0 after a literal
	for _, r := range s {
		at := strings.IndexRune("9HA*", r) // in the order of the Slots
		switch {
		case escaped, at < 0 && r != '\\':
			literal(r)
			escaped, last = false, 0
		case r == '\\':
			escaped = true
		case r == last:
			m.Segments[len(m.Segments)-1].Width++
		default:
			m.Segments = append(m.Segments, Segment{Slots: Slot(at), Width: 1}) //nolint:gosec // at is under 4
			last = r
		}
	}
	return m
}

// ready returns the mask with the defaults of its segments filled in, and
// without sharing its Segments with the program.
func (m *Mask) ready() Mask {
	if len(m.Segments) == 0 {
		panic("input: a mask must have a segment")
	}
	out := *m
	out.Segments = slices.Clone(m.Segments)
	for i := range out.Segments {
		s := &out.Segments[i]
		if len(s.Choices) > 0 {
			s.Choices = slices.Clone(s.Choices)
			s.Width, s.MinWidth = 0, utf8.RuneCountInString(s.Choices[0])
			for _, c := range s.Choices {
				n := utf8.RuneCountInString(c)
				s.Width, s.MinWidth = max(s.Width, n), min(s.MinWidth, n)
			}
		}
		s.Width = max(s.Width, 1)
		if s.MinWidth <= 0 || s.MinWidth > s.Width {
			s.MinWidth = s.Width
		}
		switch {
		case s.Default != "":
			s.Placeholder = s.Default
		case s.Placeholder == "":
			s.Placeholder = strings.Repeat("_", s.Width)
		}
	}
	return out
}

// take returns text with r typed after it. ok is false if the segment
// doesn't hold such characters, or if no choice starts that way.
func (s *Segment) take(text string, r rune) (next string, ok bool) {
	if len(s.Choices) > 0 {
		next = text + string(r)
		i := s.match(next)
		if i < 0 {
			return text, false
		}
		// Write it as the choice does.
		return string([]rune(s.Choices[i])[:utf8.RuneCountInString(next)]), true
	}
	if !s.Slots.takes(r) {
		return text, false
	}
	if s.Map != nil {
		r = s.Map(r)
	}
	return text + string(r), true
}

// match returns the index of the choice that's text, or else of the first that
// starts with it, in either case. It's -1 if there's none.
func (s *Segment) match(text string) int {
	if i := slices.IndexFunc(s.Choices, func(c string) bool { return strings.EqualFold(c, text) }); i >= 0 {
		return i
	}
	return slices.IndexFunc(s.Choices, func(c string) bool { return startsWith(c, text) })
}

// startsWith reports whether s starts with prefix, in either case.
func startsWith(s, prefix string) bool {
	rs, n := []rune(s), utf8.RuneCountInString(prefix)
	return len(rs) >= n && strings.EqualFold(string(rs[:n]), prefix)
}

// whole reports whether text is all that the segment can hold.
func (s *Segment) whole(text string) bool {
	if len(s.Choices) > 0 {
		return slices.Contains(s.Choices, text)
	}
	return utf8.RuneCountInString(text) >= s.Width
}

// ranged reports whether the segment can be stepped: it's a number with
// a range, or it has choices, whose number is their index.
func (s *Segment) ranged() bool {
	return len(s.Choices) > 0 || s.Slots.base() > 0 && (s.Range != nil || s.Low != 0 || s.High != 0)
}

// bounds returns the segment's range, given the text of every segment.
func (s *Segment) bounds(values []string) (low, high int) {
	if n := len(s.Choices); n > 0 {
		return 0, n - 1
	}
	low, high = s.Low, s.High
	if s.Range != nil {
		low, high = s.Range(values)
	}
	return low, max(low, high)
}

// number returns the number that text is.
func (s *Segment) number(text string) int {
	if len(s.Choices) > 0 {
		return s.match(text)
	}
	n, _ := strconv.ParseInt(text, s.Slots.base(), 0)
	return int(n)
}

// format returns the text of the number n.
func (s *Segment) format(n int) string {
	if len(s.Choices) > 0 {
		return s.Choices[n]
	}
	text := s.padded(strconv.FormatInt(int64(n), s.Slots.base()))
	if s.Map != nil {
		text = strings.Map(s.Map, text)
	}
	return text
}

// padded returns text with zeros before it, up to MinWidth.
func (s *Segment) padded(text string) string {
	return strings.Repeat("0", max(s.MinWidth-len(text), 0)) + text
}

// tidy returns text as it's written once the segment is left: a number
// without zeros it doesn't need, or with those it does, or the whole of
// a choice.
func (s *Segment) tidy(text string) string {
	if text == "" || !s.ranged() {
		return text
	}
	if len(s.Choices) > 0 {
		return s.Choices[max(s.match(text), 0)]
	}
	for len(text) > s.MinWidth && text[0] == '0' {
		text = text[1:]
	}
	if s.Pad {
		text = s.padded(text)
	}
	return text
}

// full reports whether nothing more can be typed after text. That's so once
// it's as wide as the segment, and for a padded number, once another digit
// would take it past the range. For example, no month starts with 4. For
// a choice, it's once no other starts with text.
func (s *Segment) full(text string, values []string) bool {
	if len(s.Choices) > 0 {
		n := 0
		for _, c := range s.Choices {
			if startsWith(c, text) {
				n++
			}
		}
		return n == 1
	}
	if utf8.RuneCountInString(text) >= s.Width {
		return true
	}
	if !s.Pad || !s.ranged() || text == "" {
		return false
	}
	_, high := s.bounds(values)
	return s.number(text)*s.Slots.base() > high
}

// separates reports whether r ends a segment when it's typed or pasted,
// even if it isn't the mask's own literal. A date can thus be typed with
// slashes.
func separates(r rune) bool { return unicode.IsPunct(r) || unicode.IsSymbol(r) || unicode.IsSpace(r) }

// follows reports whether r ends the segment when it's typed: it's in the
// literal text after the segment, in either case, or it's a separator.
func (s *Segment) follows(r rune) bool {
	return separates(r) || strings.ContainsRune(strings.ToLower(s.After), unicode.ToLower(r))
}

// parse reads s as a whole value and returns the text of each segment. ok is
// false unless s fills in every segment.
func (m *Mask) parse(s string) (values []string, ok bool) {
	values, ok = m.read(s)
	if m.Parse == nil || ok && m.format(values) == s {
		return values, ok // a value of the mask is always read back as itself
	}
	if parsed, is := m.Parse(s); is {
		if parsed, is = m.fit(parsed); is {
			return m.tidied(parsed), true
		}
	}
	return values, ok
}

// read is parse without the mask's Parse.
func (m *Mask) read(s string) (values []string, ok bool) {
	// Text without the mask's prefix can still start like it, as a phone number
	// can start with the digits of "+1 (". Read it that way if the first way
	// doesn't give a whole value.
	for _, from := range []string{m.cutPrefix(s), s} {
		values = make([]string, len(m.Segments))
		if _, ok = m.fillFrom(values, 0, from); ok {
			if values = m.tidied(values); m.complete(values) {
				return values, true
			}
		}
	}
	return nil, false
}

// cutPrefix returns s without the mask's Prefix, if it has it.
func (m *Mask) cutPrefix(s string) string {
	if rest, ok := cutLiteral(s, m.Prefix); ok {
		return rest
	}
	return s
}

// cutLiteral returns s without the literal text at its start, and reports
// whether it was there. The letters and digits of literal must be, in either
// case. The spaces and punctuation around them can differ, or be missing. ok
// is false for a literal without letters and digits.
func cutLiteral(s, literal string) (rest string, ok bool) {
	rest = s
	for _, want := range literal {
		if separates(want) {
			continue
		}
		rest = strings.TrimLeftFunc(rest, separates)
		r, size := utf8.DecodeRuneInString(rest)
		if size == 0 || unicode.ToLower(r) != unicode.ToLower(want) {
			return s, false
		}
		rest, ok = rest[size:], true
	}
	return rest, ok
}

// fit returns the text that putting each of values in its segment gives. ok
// is false if one doesn't fit, or if there isn't one for each segment.
func (m *Mask) fit(values []string) (out []string, ok bool) {
	if len(values) != len(m.Segments) {
		return nil, false
	}
	out = make([]string, len(values))
	for i, v := range values {
		s := &m.Segments[i]
		if utf8.RuneCountInString(v) > s.Width {
			return nil, false
		}
		for _, r := range v {
			if out[i], ok = s.take(out[i], r); !ok {
				return nil, false
			}
		}
	}
	return out, true
}

// tidied returns the text of each segment as [Segment.tidy] writes it.
func (m *Mask) tidied(values []string) []string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = m.Segments[i].tidy(v)
	}
	return out
}

// complete reports whether every segment is filled in or has a default.
func (m *Mask) complete(values []string) bool {
	for i, v := range values {
		if s := &m.Segments[i]; v == "" && s.Default == "" || v != "" && utf8.RuneCountInString(v) < s.MinWidth {
			return false
		}
	}
	return true
}

// format returns the whole value, with the literal text and the defaults.
func (m *Mask) format(values []string) string {
	var b strings.Builder
	b.WriteString(m.Prefix)
	for i, v := range values {
		if v == "" {
			v = m.Segments[i].Default
		}
		b.WriteString(v)
		b.WriteString(m.Segments[i].After)
	}
	return b.String()
}

// fill puts the characters of s in values, from segment i on, and returns the
// last segment it put any in. A segment ends once it's full, or at a literal
// or a separator. What follows the last segment is left out, such as the time
// after a date.
//
// ok is false if s doesn't fit: it has a character that belongs nowhere, more
// characters for the last segment than it holds, or a minus sign at its start.
// If the mask is strict, it's also false if more text follows the last segment,
// or if a number goes on past the end of a segment. Digits without anything
// between them can still fill several, as in 20261128.
func (m *Mask) fill(values []string, i int, s string) (last int, ok bool) {
	if i == 0 {
		s = m.cutPrefix(s)
	}
	return m.fillFrom(values, i, s)
}

// fillFrom is fill for text without the mask's Prefix.
func (m *Mask) fillFrom(values []string, i int, s string) (last int, ok bool) {
	last = -1
	if i == 0 && strings.HasPrefix(s, "-") && !strings.Contains(m.Prefix, "-") {
		if _, ok = m.Segments[0].take("", '-'); !ok {
			return last, false
		}
	}
	text := "" // what segment i got
	separated := m.strict && strings.ContainsFunc(s, func(r rune) bool { return !IsDigit(r) })
	for s != "" {
		seg := &m.Segments[i]
		r, size := utf8.DecodeRuneInString(s)
		next, takes := seg.take(text, r)
		if takes && (len(seg.Choices) > 0 || !seg.whole(text)) {
			text = next
			values[i], last = text, i
			s = s[size:]
			continue
		}
		if text != "" && i == len(m.Segments)-1 {
			rest := strings.TrimLeftFunc(s, separates)
			return last, !takes && (!m.strict || rest == "" || strings.HasPrefix(seg.After, s))
		}
		if text == "" && (seg.Default == "" || i == len(m.Segments)-1) {
			// The segment has nothing yet, so skip what's before it.
			if !separates(r) {
				return last, false
			}
			s = s[size:]
			continue
		}
		rest, literal := cutLiteral(s, seg.After)
		switch {
		case literal:
			s = rest
		case m.begins(i+1, r):
			// It's the start of the next segment, such as the "-" of an offset.
		case separates(r):
			s = s[size:]
		case !seg.whole(text), separated && seg.After != "":
			return last, false
		}
		i, text = i+1, ""
	}
	return last, last >= 0
}

// begins reports whether r starts one of the choices of segment i, and isn't
// in the literal text before it.
func (m *Mask) begins(i int, r rune) bool {
	s := &m.Segments[i]
	if len(s.Choices) == 0 || strings.ContainsRune(m.Segments[i-1].After, r) {
		return false
	}
	_, ok := s.take("", r)
	return ok
}

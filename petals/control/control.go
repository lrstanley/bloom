// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package control

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"bloomfx.dev/petals/internal/fit"

	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// This file holds what the controls share: drawing a label in parts, with
// the letter of its key marked, and padding text to a width.

// part is a run of a label's text. It is drawn in the label's style, with
// over drawn onto that style if it's set, for example for the letter of the
// label's key.
//
// pad marks the run as padding, which is never underlined. A focus or hover
// that underlines the label then underlines only its text, not the whole
// width of the control.
type part struct {
	s    string
	over *lipgloss.Style
	pad  bool
}

// render writes p to sb in base, with p's over style drawn onto it if set.
func render(sb *strings.Builder, p part, base lipgloss.Style) {
	if p.over != nil {
		base = style.Onto(*p.over, base)
	}
	if p.pad {
		base = base.Underline(false).Strikethrough(false)
	}
	sb.WriteString(base.Render(p.s))
}

// padTo returns s with spaces after it, to a width of w cells.
func padTo(s string, w int, method ansi.Method) string {
	if n := w - method.StringWidth(s); n > 0 {
		return s + strings.Repeat(" ", n)
	}
	return s
}

// center returns s centered in w cells, padded with spaces on both sides.
func center(s string, w int, method ansi.Method) string {
	n := w - method.StringWidth(s)
	if n <= 0 {
		return s
	}
	return strings.Repeat(" ", n/2) + s + strings.Repeat(" ", n-n/2)
}

// cut returns the cells [a, b) of s.
func cut(s string, a, b int, method ansi.Method) string {
	return method.TruncateLeft(fit.Clip(s, b, "", method), a, "")
}

// mnemonic is the position in a label of its key's letter, for a button's
// key or an option's. The letter is label[at:end]. It is only valid when ok
// is set.
type mnemonic struct {
	at, end int
	ok      bool
}

// mnemonicIn finds key k in label. It matches only if k is a single letter
// or digit, with or without modifiers. It returns the first occurrence in
// label, ignoring case.
func mnemonicIn(label, k string) mnemonic {
	strokes, err := key.Parse(k)
	if err != nil || len(strokes) != 1 {
		return mnemonic{}
	}
	r, n := utf8.DecodeRuneInString(strokes[0].Key)
	if n != len(strokes[0].Key) || !unicode.IsLetter(r) && !unicode.IsDigit(r) {
		return mnemonic{}
	}
	for i, c := range label {
		if unicode.ToLower(c) == unicode.ToLower(r) {
			return mnemonic{at: i, end: i + utf8.RuneLen(c), ok: true}
		}
	}
	return mnemonic{}
}

// ignored is the handler of a disabled control. Pressing the control does
// nothing, to the nodes around it either.
var ignored = on.Drag(func(on.Event) tea.Cmd { return nil })

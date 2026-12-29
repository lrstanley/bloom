// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package control

import (
	"math"
	"strings"
	"time"

	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/drawfocus"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/on"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Layout implements [bloom.Child]. It draws the button's face between its
// brackets, then its key, inside a box. The button is one line tall
// unless the box has a frame, and it keeps its own size however much room
// it's given.
//
// Layout doesn't change the button. The handlers it makes do, when they run.
func (b *Button) Layout(ctx bloom.Context) bloom.Child {
	st := b.styles.Ref(ctx)
	sk := b.shortcut.Get()
	m := b.mnemonicAt(sk)
	k := ""
	if sk.Enabled() && !m.ok {
		k = plainKeys.Binding(*sk)
	}
	focused := drawfocus.Visible(ctx, b.Focused(), b.focus)
	dim := b.dimmed(st)
	lk := st.look(dim, b.pressing(), focused, b.hovered)

	var sb strings.Builder
	if st.Open != "" {
		sb.WriteString(lk.Bracket.Render(st.Open))
	}
	b.face(&sb, st, lk, m, k)
	if st.Close != "" {
		sb.WriteString(lk.Bracket.Render(st.Close))
	}
	if k != "" && st.KeyFilled {
		// The key is joined to the face, on a fill of its own. The status's
		// suffix, for example unknown's "?", is on the key's fill too.
		ink := lk.Key.UnsetPadding()
		sb.WriteString(ink.Render(strings.Repeat(" ", lk.Key.GetPaddingLeft()) + k))
		if mk := st.Marks.Mark(b.status); mk.Suffix != "" {
			sb.WriteString(style.Onto(mk.SuffixStyle, ink).Render(mk.Suffix))
		}
		sb.WriteString(ink.Render(strings.Repeat(" ", lk.Key.GetPaddingRight())))
	}

	tip := b.tip
	if b.status != feedback.Allowed {
		tip = feedback.Tip(b.status, b.why)
	}
	// The drag below presses. This keeps the click from the nodes around, such as an
	// accordion's header, also while the button is disabled.
	node := bloom.Box(lk.Box, bloom.Text(sb.String()).NoWrap()).ID(b.id).Tooltip(tip, b.tipOpts...).
		On(on.Click(func() tea.Cmd { return nil }))
	if b.disabled {
		return bloom.Row(bloom.Auto(node))
	}
	node = node.TooltipOpen((b.tipOpen || b.pinned()) && tip != "").On(
		on.Hover(func(over bool) tea.Cmd {
			b.hovered = over
			if !over {
				b.pinTo = time.Time{}
			}
			return nil
		}),
		on.Drag(b.drag),
	)
	press := b.pressKey()
	switch {
	case b.focus != nil:
		// With the model's focus, the Root moves the focus to this node when
		// the mouse button goes down on it, and gives it keys while it has
		// the focus.
		node = node.Keys(press).Focusable()
	case b.focused:
		// Without the model's focus, the node can't take focus, so it would
		// get keys wherever the focus is. It's given keys only while the
		// button is focused.
		node = node.Keys(press)
	}
	// Auto keeps the button at its own size, however much room it's given.
	// The button's own key works wherever the focus is, so it goes on this
	// slot around the button, which can't take focus.
	slot := bloom.Auto(node)
	if b.bindKey && sk.Enabled() {
		slot = slot.Keys(b.ownKey(*sk))
	}
	return bloom.Row(slot)
}

// drag handles the mouse button going down on the button, moving, and coming
// up. The button is drawn pressed while the mouse button is down over it,
// and pressed when it comes up over it. A hold button is held instead, while
// the mouse button is down over it.
func (b *Button) drag(e on.Event) tea.Cmd {
	holds := b.holdFor > 0 && b.runs()
	if !b.active() || holds && (e.Done || !e.Inside) {
		b.down = false
		if b.hold == holdMouse {
			b.endHold()
		}
		return nil
	}
	if holds {
		if b.down {
			// Start one hold each time the mouse button goes down. If
			// it's still down after the hold pressed the button, don't
			// start another.
			return nil
		}
		b.down = true
		return b.startHold(holdMouse)
	}
	if !e.Done {
		b.down = e.Inside
		return nil
	}
	b.down = false
	if !e.Inside {
		return nil
	}
	return b.Press()
}

// face draws the button's face into sb: its padding, status mark, glyph and
// label, and the fill of a hold growing across it. m is where the key's
// letter is in the label, and k is the key as text, to draw after the label.
// k is empty if there is no key to draw there.
func (b *Button) face(sb *strings.Builder, st *ButtonStyles, lk *ButtonLook, m mnemonic, k string) {
	faceStyle := lk.Face
	padL, padR := faceStyle.GetPaddingLeft(), faceStyle.GetPaddingRight()
	faceStyle = faceStyle.UnsetPadding()

	parts := make([]part, 0, 8)
	add := func(s string, over *lipgloss.Style) {
		if s != "" {
			parts = append(parts, part{s: s, over: over})
		}
	}
	pad := func(n int) {
		if n > 0 {
			parts = append(parts, part{s: strings.Repeat(" ", n), pad: true})
		}
	}
	pad(padL)
	add(st.Marks.Mark(b.status).Prefix, nil)

	label := b.label
	spinner := ""
	if b.loading && st.Spinner.Len() > 0 {
		spinner = st.Spinner.Text(st.Spinner.Index(b.spin.Elapsed()))
	}
	// A space separates the glyph from the label, if there is a label.
	gap := " "
	if label == "" {
		gap = ""
	}
	switch {
	case b.glyph != "" && spinner != "":
		add(padTo(spinner, ansi.StringWidth(b.glyph))+gap, nil)
	case b.glyph != "":
		add(b.glyph+gap, nil)
	case spinner != "":
		// There's no glyph to replace, so the spinner is drawn in the middle
		// of the label's cells, in place of its text.
		label = center(spinner, ansi.StringWidth(label))
	}

	if m.ok && label == b.label {
		add(label[:m.at], nil)
		add(label[m.at:m.end], &st.Mnemonic)
		add(label[m.end:], nil)
	} else {
		add(label, nil)
	}
	// The key goes in the face after the label, unless it has a fill of its
	// own. The status's suffix follows it, for example unknown's "?".
	if k != "" && !st.KeyFilled {
		if label != "" || b.glyph != "" {
			pad(1) // as padding, so that a link's underline skips it
		}
		add(k, &lk.Key)
		if mk := st.Marks.Mark(b.status); mk.Suffix != "" {
			suffix := mk.SuffixStyle.Underline(false)
			add(mk.Suffix, &suffix)
		}
	}
	pad(padR)

	// While the button is held, a fill grows across the face from the left,
	// over the hold's track. Both keep the face's attributes, for example
	// bold, but not its colors.
	fill, rest := faceStyle, faceStyle
	cut := -1
	if b.held() {
		ink := faceStyle.UnsetForeground().UnsetBackground().UnsetReverse()
		fill, rest = style.Onto(st.HoldFill, ink), style.Onto(st.HoldTrack, ink)
		w := 0
		for _, p := range parts {
			w += ansi.StringWidth(p.s)
		}
		cut = int(math.Round(b.Holding() * float64(w)))
	}

	x := 0
	for _, p := range parts {
		pw := ansi.StringWidth(p.s)
		switch {
		case cut < 0 || x+pw <= cut:
			render(sb, p, fill)
		case x >= cut:
			render(sb, p, rest)
		default:
			n := cut - x
			render(sb, part{ansi.Cut(p.s, 0, n), p.over, p.pad}, fill)
			render(sb, part{ansi.Cut(p.s, n, pw), p.over, p.pad}, rest)
		}
		x += pw
	}
}

// plainKeys writes keys with the program's glyphs but without styles,
// because the button styles the key itself.
var plainKeys = key.Kbd{Then: " ", Or: "/"}

// mnemonicAt finds the letter of sk in the label, for a [Button.Mnemonic]
// button. It matches only if the key is a single letter or digit, with or
// without modifiers. It returns the first occurrence in the label,
// ignoring case.
func (b *Button) mnemonicAt(sk *key.Binding) mnemonic {
	if !b.mnemonic || !sk.Enabled() {
		return mnemonic{}
	}
	return mnemonicIn(b.label, sk.Keys[0])
}

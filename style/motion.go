// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package style

import (
	"strconv"
	"time"

	"bloomfx.dev/bloom/anim"
)

// Motion is part of the style. A widget never decides on its own how it
// moves. It asks the theme for the motion of a [Kind], in the same way that
// it asks for a color, and keeps the answer in its styles. One setting can
// therefore reduce all motion to fades, or turn it off.

// Kind is the kind of thing that moves. It decides how long the motion
// takes, and whether the thing may move or only fade.
type Kind uint8

// Kinds.
const (
	// MotionDialog is a dialog opening over the page.
	MotionDialog Kind = iota
	// MotionMenu is something attached to whatever opened it, such as a
	// command palette or a submenu.
	MotionMenu
	// MotionPopup is a context menu, a dropdown's list or a tooltip. It only
	// fades, because it opens right where the user is.
	MotionPopup
	// MotionToast is a toast arriving.
	MotionToast
	// MotionChange is a small change in place, such as the active tab's
	// underline or a switch flipping.
	MotionChange
	// MotionFeedback is a response to something the user did, such as a
	// shake for a key that can't run.
	MotionFeedback
	// MotionTheme is the whole screen changing its colors, from one theme to
	// another. It only fades.
	MotionTheme
	// MotionClose is anything leaving. It is quick and only fades, because
	// the user has no need to follow what is gone.
	MotionClose
)

const numKinds = int(MotionClose) + 1

var kindNames = [numKinds]string{"dialog", "menu", "popup", "toast", "change", "feedback", "theme", "close"}

// String returns the kind's name, such as "dialog".
func (k Kind) String() string {
	if int(k) < numKinds {
		return kindNames[k]
	}
	return "kind(" + strconv.Itoa(int(k)) + ")"
}

// kindMotion holds how long each kind takes, whether it may move, and its
// easing. Menus, popups and anything leaving are quick, because they appear
// between key presses and are there to be used rather than watched. Things
// that are watched, such as a toast, take longer.
var kindMotion = [numKinds]struct {
	d    time.Duration
	move bool
	ease anim.Easing
}{
	MotionDialog:   {182 * time.Millisecond, true, anim.OutCubic},
	MotionMenu:     {126 * time.Millisecond, true, anim.OutCubic},
	MotionPopup:    {84 * time.Millisecond, false, anim.OutQuad},
	MotionToast:    {180 * time.Millisecond, true, anim.OutCubic},
	MotionChange:   {120 * time.Millisecond, true, anim.InOutQuad},
	MotionFeedback: {260 * time.Millisecond, true, anim.Linear},
	MotionTheme:    {240 * time.Millisecond, false, anim.OutCubic},
	MotionClose:    {84 * time.Millisecond, false, anim.InQuad},
}

// Transition is how something moves: how long it takes, how it eases, and
// whether it may move cells or only fade. The zero value is no transition,
// so the change happens at once.
type Transition struct {
	Duration time.Duration
	Ease     anim.Easing
	// Move is whether the transition may move cells, for example to fly or
	// slide in. If it is false, the transition only fades.
	Move bool
}

// Enabled reports whether the transition animates at all.
func (tr Transition) Enabled() bool { return tr.Duration > 0 }

// Options returns the transition as animation options, for [anim.NewValue]
// and similar functions.
func (tr Transition) Options() []anim.Option {
	opts := []anim.Option{anim.Duration(tr.Duration)}
	if tr.Ease != nil {
		opts = append(opts, anim.Ease(tr.Ease))
	}
	return opts
}

// MotionLevel returns how much the theme's transitions move. It is the
// theme's level from [WithMotion] or the program's level from
// [anim.SetMotion], whichever allows less motion.
func (t *Theme) MotionLevel() anim.MotionLevel { return max(t.set.motion, anim.Motion()) }

// Motion returns how something of kind k moves. An unknown kind moves as
// [MotionChange]. With [anim.Reduced], the transition only fades and is a
// little quicker. With [anim.Off], it is the zero [Transition], so the
// change happens at once.
func (t *Theme) Motion(k Kind) Transition {
	if int(k) >= numKinds {
		k = MotionChange
	}
	km := kindMotion[k]
	tr := Transition{Duration: km.d, Ease: km.ease, Move: km.move}
	switch t.MotionLevel() {
	case anim.Off:
		return Transition{}
	case anim.Reduced:
		tr.Duration, tr.Move = tr.Duration*7/10, false
	case anim.Full:
	}
	return tr
}

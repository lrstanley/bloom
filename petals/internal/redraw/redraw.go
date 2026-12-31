// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package redraw draws a program's frame again after a delay. It is for
// petals whose look changes with time but that have no message of their
// own to cause a redraw, for example to stop showing why they can't do
// what was asked.
package redraw

import (
	"image"
	"math"
	"time"

	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
)

// TipFor is how long a petal shows why it can't do what was asked. For
// example, someone pressed a button whose status keeps it from running, or
// chose an option that can't be chosen.
const TipFor = 2500 * time.Millisecond

// Msg causes the frame to be drawn again, as any message does. It
// carries nothing.
type Msg struct{}

// After returns a command that draws the frame again after d.
func After(d time.Duration) tea.Cmd {
	return tea.Tick(d, func(time.Time) tea.Msg { return Msg{} })
}

// frame is how long a frame of an animation shows.
const frame = time.Second / 60

// Frames returns a command that draws the frames of an animation that ends
// in d. It leaves out those of the first after, for an animation that takes
// over from one whose frames are already on their way. The last frame comes
// once the animation has ended.
//
// The frames come without an Update to ask for each one, so a petal without
// one can animate.
func Frames(after, d time.Duration) tea.Cmd {
	var cmds []tea.Cmd
	for at := max(after, 0) + frame; at < d-frame/2; at += frame { // not right before the last
		cmds = append(cmds, After(at))
	}
	if d > after {
		cmds = append(cmds, After(d))
	}
	return tea.Batch(cmds...)
}

// Progress returns how far along tr is at now, from 0 to 1, if it began at start.
// With a zero start, it's over.
func Progress(tr style.Transition, start, now time.Time) float64 {
	past := now.Sub(start)
	if start.IsZero() || past >= tr.Duration {
		return 1
	}
	t := float64(max(past, 0)) / float64(tr.Duration)
	if tr.Ease != nil {
		t = tr.Ease(t)
	}
	return t
}

// Between returns the rectangle that's t of the way from a to b, for what moves
// with [Progress].
func Between(a, b image.Rectangle, t float64) image.Rectangle {
	at := func(a, b int) int { return int(math.Round(float64(a) + float64(b-a)*t)) }
	return image.Rect(at(a.Min.X, b.Min.X), at(a.Min.Y, b.Min.Y), at(a.Max.X, b.Max.X), at(a.Max.Y, b.Max.Y))
}

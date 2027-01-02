// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ambient

import (
	"time"

	"bloomfx.dev/bloom/anim"
	tea "charm.land/bubbletea/v2"
)

const (
	// hiddenFor is the longest that a frame waits for the backdrop to be in sight. It then comes
	// anyway, so that one that's gone for good doesn't hold it forever.
	hiddenFor = 5 * time.Second
	// unfocused is the time between frames while the terminal doesn't have focus.
	unfocused = time.Second / 10
	// longest is the most that the scene moves on by for one frame, so that it doesn't jump after
	// the program was suspended.
	longest = 250 * time.Millisecond
)

// clock is the time of a scene. It stands still while the scene can't be seen.
//
// A frame that's asked for comes once the last one was laid out. Without that, as in a tab
// that's hidden, nothing is drawn again, but for a frame that comes each [hiddenFor] to ask
// again.
type clock struct {
	every    time.Duration // between frames
	speed    float64
	patience time.Duration // how long it runs without focus, or forever if negative

	at      time.Duration // how long the scene has run
	last    time.Time     // when it was moved on
	running bool
	paused  bool      // it's running, but the terminal has been without focus for long
	blurred time.Time // since when it's without focus, or zero
	gen     int       // the number of the last frame asked for

	shown chan struct{} // tells the frame that's asked for that the last one was laid out
}

// frameMsg is frame number gen of a clock.
type frameMsg struct {
	c    *clock
	gen  int
	seen bool // the last one was laid out
}

func newClock() clock {
	return clock{
		every: time.Second / 24, speed: 1, patience: 30 * time.Second,
		shown: make(chan struct{}, 1),
	}
}

// laidOut notes that the scene is in sight.
func (c *clock) laidOut() {
	select {
	case c.shown <- struct{}{}:
	default:
	}
}

// next returns the command for the next frame.
func (c *clock) next() tea.Cmd {
	c.gen++
	select {
	case <-c.shown:
	default:
	}
	every := c.every
	if !c.blurred.IsZero() {
		every = max(every, unfocused)
	}
	msg, shown := frameMsg{c: c, gen: c.gen}, c.shown
	return func() tea.Msg {
		time.Sleep(every)
		gone := time.NewTimer(hiddenFor)
		defer gone.Stop()
		select {
		case <-shown:
			msg.seen = true
		case <-gone.C:
		}
		return msg
	}
}

// update handles msg, and reports whether it was a frame of the clock.
func (c *clock) update(msg tea.Msg, level anim.MotionLevel) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tea.BlurMsg:
		if c.blurred.IsZero() {
			c.blurred = time.Now()
		}
	case tea.FocusMsg:
		c.blurred = time.Time{}
		if c.paused {
			c.paused, c.last = false, time.Now()
			return c.next(), false
		}
	case frameMsg:
		if msg.c != c {
			return nil, false
		}
		if msg.gen != c.gen || !c.running {
			return nil, true
		}
		return c.frame(level, msg.seen), true
	}
	return nil, false
}

// frame moves the scene on if it was seen, and asks for the next frame.
func (c *clock) frame(level anim.MotionLevel, seen bool) tea.Cmd {
	now := time.Now()
	if seen {
		c.at += time.Duration(float64(min(max(now.Sub(c.last), 0), longest)) * c.speed)
	}
	c.last = now
	switch {
	case level != anim.Full:
		c.running = false
		return nil
	case !c.blurred.IsZero() && c.patience >= 0 && now.Sub(c.blurred) >= c.patience:
		c.paused = true
		return nil
	}
	return c.next()
}

// Start moves the scene, from where it stopped. Return the command, which draws the frames.
//
// It returns nil if the scene already moves, or if the theme or the program allows less than
// [anim.Full] motion. If one of them comes to allow less later, the scene shows its still
// frame, and stays there until it's started again.
func (b *Backdrop) Start() tea.Cmd {
	c := &b.clock
	if c.running || b.level() != anim.Full {
		return nil
	}
	c.running, c.paused, c.last = true, false, time.Now()
	return c.next()
}

// Stop stops the scene where it is.
func (b *Backdrop) Stop() { b.clock.running, b.clock.paused = false, false }

// Started reports whether the scene was started, and hasn't been stopped. It may not move at
// the moment, because it's out of sight or the terminal is without focus.
func (b *Backdrop) Started() bool { return b.clock.running }

// Update handles the backdrop's frames, and reports whether msg was one. Pass it every message.
func (b *Backdrop) Update(msg tea.Msg) (tea.Cmd, bool) { return b.clock.update(msg, b.level()) }

// level returns how much the scene may move now.
func (b *Backdrop) level() anim.MotionLevel { return max(b.styles.Get().Motion, anim.Motion()) }

// time returns how many seconds in the scene is drawn. One that may not move, or hasn't yet,
// shows a moment that says the most.
func (b *Backdrop) time(level anim.MotionLevel) float64 {
	s := b.scene.spec()
	if level != anim.Full || b.clock.at == 0 && !b.clock.running {
		return s.still
	}
	if b.field != nil {
		return b.clock.at.Seconds() // it may have a beginning
	}
	return s.from + b.clock.at.Seconds()
}

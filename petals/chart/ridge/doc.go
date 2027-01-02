// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package ridge shows how values are spread, such as how long requests take, with a ridge
// for each moment or for each of some things to compare. The ridges are one behind the other,
// and each hides what's behind it, so that many fit and their shapes can be compared.
//
//	h := chart.NewHistogram(chart.Log().Range(1, 2000), 60, latencies...)
//
//	m.latency = ridge.New(ridge.Ridge{Label: "14:32", Values: h.Smooth(1)}).
//		Axis(h.Scale()).FocusFrom(&m.focus)
//
// A [Ridge] has the heights along the axis. Make them from raw values with a
// [chart.Histogram], with the same scale and as many bins for all ridges. The first one is at
// the back. The chart fills the room it has:
//
//	                      ⡠⠊⠑⢄
//	                     ⡜    ⢣
//	                    ⡜ ⡠⠊⠉⠑⡄⠱⡀
//	                   ⡜ ⢠⠃   ⠘⡄⠘⡄
//	                 ⢀⠜ ⢠⠃     ⠘⡄⠈⠢⡀
//	-2s ⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⠤⠤⠒⠁ ⡠⠃       ⠱⡀ ⠈⠒⠤⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀
//	                 ⡠⠔⠁  ⢀⠤⠔⠢⢄  ⠑⡄
//	-1s ⣀⣀⣀⣀⣀⣀⣀⣀⣀⠤⠤⠔⠉   ⢀⠔⠁    ⠑⡄ ⠈⠒⠤⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⡰⠉⠉⠑⢄⣀⣀⣀⣀⣀⣀⣀
//	                  ⢀⠔⠁       ⠈⠢⡀                 ⢀⠜    ⠈⠢⡀
//	-0s ⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⡠⠤⠒⠁           ⠈⠑⠢⠤⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⣀⠤⠔⠁       ⠈⠒⠤⢄⣀⣀
//	   1ms              10ms             100ms            1000ms
//
// # Live
//
// [Model.Push] adds a ridge at the front. The others move back, and with [Model.Keep], the
// oldest one leaves. Run the command that it returns, which draws the frames of that:
//
//	m.latency.Keep(30)
//
//	// In Update, each second:
//	r := ridge.Ridge{Label: now.Format(time.TimeOnly), Values: m.hist.Smooth(1)}
//	m.hist.Reset()
//	return m, m.latency.Push(r)
//
// Each new one takes a quick step. [Model.Pace] has them move at an even speed instead, like
// a landscape passing by.
//
// # Still
//
// Without Keep, all ridges matter as much, such as one for each month or each service.
// [Model.To] changes them, and they glide to their new shapes. It tells them apart by
// [Ridge.Key], or by their labels, so that it can also put them in another order.
//
// # Looks
//
// [Model.Look] sets what the ridges are drawn with:
//
//	lines   the crest of each ridge as a line of dots
//	filled  the same, with a glow under it that fades out
//	solid   mountains of blocks, ▂▃▅▇, without lines
//
// [Model.Marker] sets the dots of the lines. [chart.Octant] has the finest lines, in
// terminals that draw it. [Model.Overlap] says how high the peaks are, and so how much they
// hide.
//
// [Model.Perspective] makes the ridges narrower towards the back. That looks its best with
// live ones, but they're easier to compare without it. [Model.TiltTo] tilts the view from one
// to the other, and [Model.Rise] has the ridges come up as they first show.
//
// # Colors
//
// [Model.Color] sets what the colors say:
//
//	depth   the ridges fade to the back
//	height  the peaks stand out
//	value   from one end of the axis to the other, such as from fast to slow
//	ridge   each has its own
//
// [Model.Tone] is the color of the first, and [Model.Ramp] has those of the second and the
// third. [Model.Highlight] has a part of the axis stand out on every ridge, such as what's
// slower than a limit. A [Ridge.Tone] does so for a whole ridge.
//
// Where colors can't be mixed, as with 16 colors or none, there are only lines, and what's
// highlighted is filled with ░.
//
// # Pointing at ridges
//
// The ridge under the pointer comes to the front, and the others fade. A box beside it has its
// label, the place on the axis, how high the ridge is there, and how much of it is
// highlighted. [Model.Format] writes the height, [Model.Tip] has something else in the box,
// and [Model.Pointed] returns the place to show it elsewhere. While the ridges move back, the
// box goes with the one it's for.
//
// A click or enter opens the ridge. The chart sends an [ActivateMsg], or runs
// [Model.OnActivate]. As a key or a click moves to another value, it sends a [MoveMsg], or runs
// [Model.OnMove]. The wheel goes through the ridges once one is pointed at.
//
// # Motion
//
// The ridges follow the program's setting for motion (see
// [bloomfx.dev/bloom/anim.SetMotion]). If it's reduced, they're where they go at once, a step
// at a time.
//
// # Keys
//
// While it has focus, the chart handles these keys (see [KeyMap]). The first one points at the
// peak of the ridge at the front:
//
//	ridge.back        up           go to the ridge behind (also k)
//	ridge.front       down         go to the ridge in front (also j)
//	ridge.left        left         go along the axis (also h)
//	ridge.right       right        (also l)
//	ridge.left-fast   shift+left   go along it in large steps (also H)
//	ridge.right-fast  shift+right  (also L)
//	ridge.peak        .            go to the peak of the ridge
//	ridge.oldest      home         go to the ridge at the back
//	ridge.newest      end          go to the ridge at the front
//	ridge.open        enter        open the ridge (also space)
//	ridge.clear       esc          point at nothing
package ridge

// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package gauge

import (
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/limit"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Level is how a gauge with thresholds looks at one level of them.
type Level struct {
	// Fill has the color of what's filled, and of the value.
	Fill lipgloss.Style
	// Mark goes after the value, such as "!". It's for where there are no
	// colors. If it's "", there's no mark.
	Mark string
}

// Levels are how a gauge with thresholds looks: Calm before the first of them,
// then Warn, then Danger. See [Meters.Thresholds].
type Levels struct{ Calm, Warn, Danger Level }

// levelsFor returns the levels for drawing on sc.
func levelsFor(sc style.Scope) Levels {
	l := Levels{
		Calm:   Level{Fill: sc.ToneText(style.Success)},
		Warn:   Level{Fill: sc.ToneText(style.Warning)},
		Danger: Level{Fill: sc.ToneText(style.Danger)},
	}
	if sc.Theme().Depth() == style.DepthNone {
		l.Warn.Mark, l.Danger.Mark = "!", "!!"
	}
	return l
}

// at returns the level of the fraction f with limits, or nil if there are none.
func (l *Levels) at(lim limit.Limits, f float64) *Level {
	if lim == (limit.Limits{}) {
		return nil
	}
	return [...]*Level{&l.Calm, &l.Warn, &l.Danger}[lim.Of(f)]
}

// markWidth returns the cells to keep for the marks, so that the bars don't
// change their width when a value passes a threshold.
func (l *Levels) markWidth(method ansi.Method) int {
	return max(method.StringWidth(l.Calm.Mark), method.StringWidth(l.Warn.Mark), method.StringWidth(l.Danger.Mark))
}

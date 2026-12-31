// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"strconv"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/styled"
	"bloomfx.dev/petals/media/fig"
	tea "charm.land/bubbletea/v2"
)

// StatLook is how large a [Stat] is.
type StatLook uint8

const (
	// StatCompact is a small tile, with the value and its change on one row, over the
	// trend. It's the default.
	StatCompact StatLook = iota
	// StatLarge is a tile with the value in digits three rows tall.
	StatLarge
	// StatInline is one row without a frame, for a status bar or a list.
	StatInline
)

var statLookNames = [...]string{"compact", "large", "inline"}

// String returns the look's name, such as "large".
func (l StatLook) String() string {
	if int(l) < len(statLookNames) {
		return statLookNames[l]
	}
	return "look(" + strconv.Itoa(int(l)) + ")"
}

// StatLooks returns every look, for example for a picker.
func StatLooks() []StatLook { return []StatLook{StatCompact, StatLarge, StatInline} }

// StatFrame is what's around a [Stat].
type StatFrame uint8

const (
	// StatOutlined is a border with the label on it. It's the default.
	StatOutlined StatFrame = iota
	// StatFilled is a fill of another shade. Where shades can't show, such as with 16
	// colors, it's a border.
	StatFilled
	// StatBare is nothing, for a stat in a box of the program's.
	StatBare
)

var statFrameNames = [...]string{"outlined", "filled", "bare"}

// String returns the frame's name, such as "filled".
func (f StatFrame) String() string {
	if int(f) < len(statFrameNames) {
		return statFrameNames[f]
	}
	return "frame(" + strconv.Itoa(int(f)) + ")"
}

// StatFrames returns every frame, for example for a picker.
func StatFrames() []StatFrame { return []StatFrame{StatOutlined, StatFilled, StatBare} }

// Goal says which changes of a [Stat] are good.
type Goal uint8

const (
	// MoreIsBetter is for a value that should rise, such as sales. It's the default.
	MoreIsBetter Goal = iota
	// LessIsBetter is for a value that should fall, such as errors.
	LessIsBetter
	// NeitherIsBetter is for a value whose changes are neither good nor bad.
	NeitherIsBetter
)

var goalNames = [...]string{"more", "less", "neither"}

// String returns the goal's name, such as "less".
func (g Goal) String() string {
	if int(g) < len(goalNames) {
		return goalNames[g]
	}
	return "goal(" + strconv.Itoa(int(g)) + ")"
}

// Stat is a number that matters, with how it changed and how it went. Make one with
// [NewStat]:
//
//	╭─ Latency p95 ────╮
//	│ 142ms ▲ 18%      │
//	│ ▂▄▄▆▆▆▆████▆▆ 7d │
//	╰──────────────────╯
//
//	chart.NewStat("Latency p95", 0.142).Format(chart.Duration().Text).
//		Compare(0.120, "vs last week").Goal(chart.LessIsBetter).
//		Trend(chart.NewSparkline(week...)).Period("7d")
//
// [Stat.Look] makes it large, or puts it on one row. In little room, a large one is
// drawn as a compact one, and that as an inline one. What there's no room for is in
// a tooltip. The value is the last to be cut.
//
// It takes no keys or focus. Only [Stat.To] needs [Stat.Update]. To lay out several, use
// a [StatGrid].
type Stat struct {
	styles styled.Styles[StatStyles]
	look   StatLook
	frame  StatFrame
	tone   style.Tone

	label, period string
	value         float64
	format        func(float64) string
	digits        *fig.Display // the value as text

	before   float64
	against  string // what before is, such as "vs last week"
	compared bool
	change   func(by float64) string // or nil, for a percent
	goal     Goal
	trend    *Sparkline
}

// NewStat returns a compact stat that calls value label.
func NewStat(label string, value float64) *Stat {
	s := &Stat{label: label, format: pieNumber, digits: fig.NewDisplay("")}
	s.styles = styled.New(func(sc style.Scope) StatStyles { return StatStylesFor(sc, s.frame, s.tone) })
	// The styles are made for the theme around the frame, and not for that in it.
	s.digits.StylesFunc(func(style.Scope) fig.Styles { return s.styles.Get().Value })
	return s.Set(value)
}

// Set changes the value at once.
func (s *Stat) Set(v float64) *Stat {
	s.value = v
	s.digits.Set(s.text())
	return s
}

// To changes the value, and rolls over the digits that are different. Return the command,
// which moves them, and pass [Stat.Update] every message.
func (s *Stat) To(v float64) tea.Cmd {
	s.value = v
	return s.digits.To(s.text())
}

// Value returns the value that was set last.
func (s *Stat) Value() float64 { return s.value }

// Update handles the frames of [Stat.To], and reports whether it used msg.
func (s *Stat) Update(msg tea.Msg) (tea.Cmd, bool) { return s.digits.Update(msg) }

// text returns the value as it's written.
func (s *Stat) text() string {
	if !finite(s.value) {
		return "–"
	}
	return s.format(s.value)
}

// Label sets what the value is of.
func (s *Stat) Label(label string) *Stat { s.label = label; return s }

// Period sets the time that the trend is of, such as "7d".
func (s *Stat) Period(p string) *Stat { s.period = p; return s }

// Format sets fn to write the value, for example with a unit. The Text of a [Scale] is
// one, such as chart.Duration().Text for seconds. By default, values have up to four
// digits, such as 318 or 1.24M.
func (s *Stat) Format(fn func(v float64) string) *Stat {
	if fn == nil {
		fn = pieNumber
	}
	s.format = fn
	return s.Set(s.value)
}

// Compare shows how much the value changed from before, in percent. against says what
// before is, such as "vs last week", and can be "". [Stat.Goal] says whether a rise is
// good.
func (s *Stat) Compare(before float64, against string) *Stat {
	s.before, s.against, s.compared = before, against, true
	return s
}

// Change sets fn to write the change in place of a percent. by is the difference, which
// is never less than zero, as the arrow says which way it went:
//
//	uptime.Change(func(by float64) string { return fmt.Sprintf("%.2f pts", by) })
func (s *Stat) Change(fn func(by float64) string) *Stat { s.change = fn; return s }

// Goal sets which changes are good, and so in the success tone rather than the danger
// tone. The default is [MoreIsBetter].
func (s *Stat) Goal(g Goal) *Stat { s.goal = g; return s }

// Trend sets a sparkline that shows how the value went. It keeps its own look, scale and
// height. It has the width of the tile, or on one row, up to 12 cells, unless it has a
// [Sparkline.Width]. nil removes it.
func (s *Stat) Trend(t *Sparkline) *Stat { s.trend = t; return s }

// Look sets how large it is. The default is [StatCompact].
func (s *Stat) Look(l StatLook) *Stat { s.look = l; return s }

// Frame sets what's around it. The default is [StatOutlined]. A [StatInline] has none.
func (s *Stat) Frame(f StatFrame) *Stat { s.frame = f; s.styles.Reset(); return s }

// Tone sets the tone of the value and of an outline, for example for one that needs
// attention. The default is [style.Neutral], which is that of text and lines.
func (s *Stat) Tone(t style.Tone) *Stat { s.tone = t; s.styles.Reset(); return s }

// Styles sets how it looks, whatever the theme. It replaces the styles of [Stat.Frame]
// and [Stat.Tone].
func (s *Stat) Styles(st StatStyles) *Stat { s.styles.Set(st); return s }

// StylesFunc sets fn to return the styles, in place of those of [Stat.Frame] and
// [Stat.Tone]. fn runs each time it's drawn, with the scope of the theme and layer it's
// drawn on (see [bloom.Context.Theme]).
//
// [bloom.Context.Theme]: https://pkg.go.dev/bloomfx.dev/bloom#Context.Theme
func (s *Stat) StylesFunc(fn func(sc style.Scope) StatStyles) *Stat { s.styles.Func(fn); return s }

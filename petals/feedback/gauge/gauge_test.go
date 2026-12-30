// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package gauge

import (
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/chart"
	"bloomfx.dev/petals/feedback"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestPercent(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		value, most float64
		want        string
	}{
		{0, 1, "0%"},
		{0.001, 1, "<1%"},
		{0.29, 1, "29%"},
		{0.999, 1, "99%"},
		{1, 1, "100%"},
		{1.001, 1, "101%"},
		{3, 2, "150%"},
		{-1, 4, "-25%"},
		{math.NaN(), 1, "–"},
		{0, 0, "–"},
	} {
		if got := Percent(tc.value, tc.most); got != tc.want {
			t.Errorf("Percent(%v, %v) = %q, want %q", tc.value, tc.most, got, tc.want)
		}
	}
}

// Without colors, a mark says that a value is past a threshold. It has a column
// of its own, so the bars keep their width. A meter's own thresholds win.
func TestMeterMarks(t *testing.T) {
	t.Parallel()
	m := NewMeters(
		Meter{Label: "a", Value: 0.5}, Meter{Label: "b", Value: 0.75}, Meter{Label: "c", Value: 0.95},
		Meter{Label: "d", Value: 0.95, Warn: 0.9},
	).Thresholds(0.7, 0.9)
	got := plainText(terminals()["nocolor"].render(18, 4, m))
	want(t, got, `
a ████▌░░░░  50%
b ██████▊░░  75%!
c ████████▌  95%!!
d ████████▌  95%!`)
}

// In little room, labels are cut, then the values are left out, and then the
// labels.
func TestMetersNarrow(t *testing.T) {
	t.Parallel()
	m := NewMeters(Meter{Label: "kubernetes", Value: 0.5}, Meter{Label: "db", Value: 0.95})
	for w, lines := range map[int]string{
		24: "kubernetes ████░░░░  50%\ndb         ███████▌  95%",
		15: "kube… ██░░  50%\ndb    ███▊  95%",
		10: "kube… ██░░\ndb    ███▊",
		6:  "███░░░\n█████▋",
	} {
		want(t, plain(m, w, 2), lines)
	}
}

func TestMetersVertical(t *testing.T) {
	t.Parallel()
	m := NewMeters(Meter{Label: "c0", Value: 0.375}, Meter{Label: "c1", Value: 1}).Vertical(true)
	want(t, plain(m, 20, 6), "38%  100%\n ░░   ██\n ░░   ██\n ▄▄   ██\n ██   ██\n c0   c1")
	// The values go first, then the labels, and then the gaps.
	want(t, plain(m, 6, 4), "░░ ██\n▁▁ ██\n██ ██\nc0 c1")
	want(t, plain(m, 3, 2), "░ █\n▆ █")
	want(t, plain(m, 2, 2), "░█\n▆█")
	want(t, plain(m, 20, 1), "▃▃ ██")

	want(t, plain(m.Values(false).Bar(feedback.LineBar), 20, 5), "│   ┃\n│   ┃\n╽   ┃\n┃   ┃\nc0  c1")
	want(t, plain(m.Bar(feedback.SegmentBar).Length(3), 20, 9), "□□ ■■\n□□ ■■\n■■ ■■\nc0 c1")
}

// Where there's no limit on their size, gauges have a natural one.
func TestUnbounded(t *testing.T) {
	t.Parallel()
	upright := NewMeters(Meter{Label: "a", Value: 1}).Vertical(true)
	for name, tc := range map[string]struct {
		c    bloom.Child
		want bloom.Size
	}{
		"upright":       {upright, bloom.Size{W: 4, H: naturalUpright + 2}},
		"with a length": {NewMeters(Meter{Value: 1}).Vertical(true).Values(false).Length(12), bloom.Size{W: 2, H: 12}},
		"split":         {NewSplit(Part{Value: 1}), bloom.Size{W: naturalSplit, H: 1}},
	} {
		got := bloom.Render(0, 0, tc.c)
		if size := (bloom.Size{W: lipgloss.Width(got), H: lipgloss.Height(got)}); size != tc.want {
			t.Errorf("%s: %v, want %v", name, size, tc.want)
		}
	}
	// A length gives way to the labels.
	want(t, plain(upright.Values(false).Length(9), 4, 4), "██\n██\n██\na")
}

func TestMetersLength(t *testing.T) {
	t.Parallel()
	want(t, plain(NewMeters(Meter{Label: "a", Value: 0.5}).Length(6), 40, 1), "a ███░░░  50%")
	want(t, plain(NewMeters(Meter{Value: 0.5}), 9, 1), "██░░  50%") // without a label, there's no gap for it
	if got := plain(NewMeters(), 10, 2); got != "" {
		t.Errorf("no meters drew %q", got)
	}
	want(t, plain(NewMeters(Meter{Value: math.NaN()}, Meter{Value: 9}, Meter{Value: -9}).Values(false), 4, 3), "░░░░\n████\n░░░░")
}

// Values that don't show are in a tooltip.
func TestTooltips(t *testing.T) {
	t.Parallel()
	parts := NewSplit(Part{Label: "used", Value: 3}, Part{Label: "cached", Value: 1}).Total(8).Rest("free").
		Format(Amount(feedback.Bytes)).Legend(LegendNone)
	const rows = 4
	for name, tc := range map[string]struct {
		c    bloom.Child
		x    int
		want string
	}{
		"meter":         {NewMeters(Meter{Label: "disk", Value: 0.72}).Values(false), 10, "disk 72%"},
		"shown already": {NewMeters(Meter{Label: "disk", Value: 0.72}), 10, ""},
		"upright":       {NewMeters(Meter{Label: "c0", Value: 0.2}, Meter{Label: "c1", Value: 0.4}).Vertical(true), 6, "c1 40%"},
		"part":          {parts, 9, "cached 1 B · 13%"},
		"rest":          {parts, 14, "free 4 B · 50%"},
		"arc":           {NewArc("temperature sensor").Width(10), 5, "0% temperature sensor"},
	} {
		ui := bloom.New(bloom.WithTooltips(bloom.Tooltips{Delay: -1, Truncated: bloom.TipSink, Explicit: bloom.TipSink}))
		tree := bloom.Column(bloom.Fixed(1, bloom.TooltipSink()), bloom.Fixed(rows, tc.c))
		ui.Render(24, 1+rows, tree)
		ui.Update(tea.MouseMotionMsg{X: tc.x, Y: 1})
		got, _, _ := strings.Cut(plainText(ui.Render(24, 1+rows, tree)), "\n")
		if got != tc.want {
			t.Errorf("%s: the tooltip says %q, want %q", name, got, tc.want)
		}
	}
}

// Every part that isn't zero has at least a cell, which the largest one gives up,
// and the parts never take more than the bar.
func TestDivide(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		fractions []float64
		w         int
		want      []int
	}{
		{[]float64{0.5, 0.25}, 8, []int{32, 48}},
		{[]float64{0.99, 0.01}, 8, []int{56, 64}},
		{[]float64{0.001, 0.998, 0.001}, 4, []int{8, 24, 32}},
		{[]float64{0, 1}, 4, []int{0, 32}},
		{[]float64{0.4, 0.3, 0.3}, 2, []int{6, 11, 16}}, // no room for all
		{nil, 4, []int{}},
	} {
		if got := divide(tc.fractions, tc.w); !slices.Equal(got, tc.want) {
			t.Errorf("divide(%v, %d) = %v, want %v", tc.fractions, tc.w, got, tc.want)
		}
	}
}

func TestSplit(t *testing.T) {
	t.Parallel()
	none := terminals()["nocolor"]
	s := NewSplit(Part{Label: "used", Value: 5}, Part{Label: "cached", Value: 2}, Part{Value: 1}).Total(16).Rest("free")
	want(t, plainText(none.render(32, 3, s)), "██████████▒▒▒▒▓▓░░░░░░░░░░░░░░░░\n█ used 31%  ▒ cached 13%\n░ free 50%")
	want(t, plainText(none.render(16, 5, s.Legend(LegendList))), "█████▒▒▓░░░░░░░░\n█ used   31%\n▒ cached 13%\n░ free   50%")
	// Parts that add up to more than the total are all of it. What isn't a size
	// counts as nothing.
	s.Set(Part{Label: "a", Value: 30}, Part{Label: "b", Value: 10}, Part{Label: "c", Value: math.NaN()}, Part{Label: "d", Value: -4})
	want(t, plainText(none.render(8, 1, s)), "██████▒▒")
	want(t, plainText(none.render(8, 1, NewSplit().Legend(LegendNone))), "░░░░░░░░")
	want(t, plainText(none.render(8, 1, NewSplit(Part{Label: "a"}))), "░░░░░░░░")

	color := terminals()["truecolor"]
	// A pattern goes after the cell that the part before it ends in.
	small := NewSplit(Part{Value: 9}, Part{Value: 8}, Part{Value: 8}, Part{Value: 1.125}, Part{Value: 0.01}).Total(64)
	if got := plainText(color.render(64, 1, small)); !strings.Contains(got, "▒") {
		t.Errorf("a small part doesn't show: %q", got)
	}
	// A part of zero isn't next to any other.
	a, c := Part{Value: 9, Tone: style.Primary}, Part{Value: 7, Tone: style.Danger}
	with := color.render(8, 1, NewSplit(a, Part{Tone: style.Success}, c).Total(32))
	if without := color.render(8, 1, NewSplit(a, c).Total(32)); with != without {
		t.Errorf("a part of zero shows:\n%q\n%q", with, without)
	}

	// A legend that doesn't fit is cut.
	want(t, plainText(none.render(8, 2, NewSplit(Part{Label: "used", Value: 1}))), "████████\n█ used …")
	if got := Legend(9).String(); got != "legend(9)" || LegendList.String() != "list" {
		t.Errorf("String() = %q and %q", got, LegendList)
	}
}

// Once the colors run out, parts have another shade, so none looks like another.
func TestSplitSwatches(t *testing.T) {
	t.Parallel()
	for name, tm := range terminals() {
		st := SplitStylesFor(tm.theme.Scope)
		seen := map[string]bool{}
		for i := range 4 {
			seen[st.swatch(i, style.Neutral).Style.Render(st.swatch(i, style.Neutral).Glyph)] = true
		}
		for i := range st.Parts {
			seen[st.Parts[i].Style.Render(st.Parts[i].Glyph)] = true
		}
		if len(seen) != len(st.Parts) {
			t.Errorf("%s: %d of %d swatches differ", name, len(seen), len(st.Parts))
		}
	}
}

// The arc is as large as its room allows, and its text goes wherever it fits.
func TestArcFit(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		a    *Arc
		w, h int
		want bloom.Size
	}{
		"by width":     {NewArc("cpu"), 16, 20, bloom.Size{W: 16, H: 5}},
		"by height":    {NewArc("cpu"), 80, 5, bloom.Size{W: 16, H: 5}},
		"limited":      {NewArc("cpu").Width(12), 80, 20, bloom.Size{W: 12, H: 4}},
		"no label":     {NewArc(""), 16, 20, bloom.Size{W: 16, H: 4}},
		"label inside": {NewArc("cpu").Sweep(270), 16, 20, bloom.Size{W: 16, H: 7}},
		"circle":       {NewArc("cpu").Sweep(360), 16, 20, bloom.Size{W: 16, H: 8}},
		"no limits":    {NewArc("cpu"), 0, 0, bloom.Size{W: 16, H: 5}},
		"no room":      {NewArc("cpu").Set(0.5), 40, 1, bloom.Size{W: 7, H: 1}},
	} {
		if got := bloom.Measure(tc.w, tc.h, tc.a); got != tc.want {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
	want(t, plain(NewArc("cpu").Set(0.5), 40, 1), "50% cpu")
	want(t, plain(NewArc("cpu").Set(0.5), 5, 1), "50% …")
	// Text wider than the arc goes under it, with the label after the value.
	wide := NewArc("cpu").Width(12).Format(func(_, _ float64) string { return "123,456,789" })
	if got := strings.Split(plain(wide, 40, 9), "\n"); len(got) != 4 || got[3] != "123,456,789…" {
		t.Errorf("wide text = %q", got)
	}
}

// inked returns how many dots of the arc are filled, and how many are track.
func inked(a *Arc) (fill, track int) {
	plain(a, 20, 10)
	st := a.styles.Get()
	w, h := a.canvas.Size()
	for y := range h {
		for x := range w {
			switch col, ok := a.canvas.At(x, y); {
			case !ok:
			case col == st.Track.GetForeground():
				track++
			default:
				fill++
			}
		}
	}
	return fill, track
}

func TestArcFills(t *testing.T) {
	t.Parallel()
	for _, marker := range chart.Markers() {
		a := NewArc("cpu").Width(16).Marker(marker)
		if fill, track := inked(a); fill != 0 || track == 0 {
			t.Errorf("%s: empty has %d filled and %d of track", marker, fill, track)
		}
		fill, track := inked(a.Set(0.5))
		if fill == 0 || max(fill-track, track-fill) > 4 {
			t.Errorf("%s: half has %d filled and %d of track", marker, fill, track)
		}
		fill, track = inked(a.Set(7))
		if fill == 0 || track != 0 {
			t.Errorf("%s: full has %d filled and %d of track", marker, fill, track)
		}
	}
	a := NewArc("temp").Max(200).Set(50)
	if a.Value() != 50 || a.fraction() != 0.25 {
		t.Errorf("50 of 200 = %v, %v", a.Value(), a.fraction())
	}
	if a.Max(-1).fraction() != 1 {
		t.Error("a max below zero isn't 1")
	}
}

// A gauge springs to each value, by its label, with one command for all of them.
func TestTo(t *testing.T) {
	t.Parallel()
	now := time.Unix(0, 0)
	m := NewMeters(Meter{Label: "a", Value: 0.2}, Meter{Label: "b", Value: 0.4})
	m.glide.now = func() time.Time { return now }
	if cmd := m.To(Meter{Label: "a", Value: 0.2}, Meter{Label: "b", Value: 0.4}); cmd != nil {
		t.Error("the same values move")
	}
	// The order changed, and c is new.
	cmd := m.To(Meter{Label: "c", Value: 0.9}, Meter{Label: "b", Value: 0.8}, Meter{Label: "a", Value: 0})
	if cmd == nil {
		t.Fatal("no command to move the bars")
	}
	for i, at := range []float64{0.9, 0.4, 0.2} {
		if got := m.glide.at(i); got != at {
			t.Errorf("%d starts at %v, want %v", i, got, at)
		}
	}
	now = now.Add(100 * time.Millisecond)
	m.glide.advance(now)
	if got := m.glide.at(1); got <= 0.4 || got >= 0.8 {
		t.Errorf("on its way, b is at %v", got)
	}
	// Turning back starts from where it is.
	was := m.glide.at(1)
	m.To(Meter{Label: "b", Value: 0.1})
	if got := m.glide.at(0); got != was {
		t.Errorf("b turned back from %v, want %v", got, was)
	}
	now = now.Add(10 * time.Second)
	m.glide.advance(now)
	if got := m.glide.at(0); got != 0.1 {
		t.Errorf("b ended at %v", got)
	}

	s := NewSplit(Part{Label: "a", Value: 1})
	if s.To(Part{Label: "a", Value: 1}, Part{Label: "b", Value: 1}) == nil || s.glide.at(1) != 0 {
		t.Error("a new part doesn't grow from nothing")
	}
	s = NewSplit(Part{Value: 1}).Total(4).Legend(LegendNone)
	s.To(Part{Value: 4})
	want(t, plainText(terminals()["nocolor"].render(8, 1, s)), "██░░░░░░") // the track is there until it's full
	a := NewArc("")
	if a.To(0.5) == nil || a.glide.at(0) != 0 || a.Value() != 0.5 {
		t.Error("the arc doesn't spring")
	}
}

// However often a gauge gets a value, it moves with each frame.
func TestToOften(t *testing.T) {
	t.Parallel()
	now := time.Unix(0, 0)
	a := NewArc("")
	a.glide.now = func() time.Time { return now }
	frame := a.To(0.5)
	for i := range 100 {
		now = now.Add(10 * time.Millisecond)
		if cmd := a.To(1 - float64(i%2)/100); cmd != nil {
			t.Fatal("asked for another frame")
		}
	}
	if _, used := a.Update(frame()); !used {
		t.Fatal("the frame wasn't used")
	}
	if got := a.glide.at(0); got < 0.98 {
		t.Errorf("after a second, at %v", got)
	}
}

// Update runs the frames until the gauge is where it should be, and leaves other
// messages to the program.
func TestUpdate(t *testing.T) {
	t.Parallel()
	a := NewArc("")
	cmd := a.To(1)
	if _, used := a.Update(tea.KeyPressMsg{Code: 'a'}); used {
		t.Error("used a key")
	}
	for deadline := time.Now().Add(10 * time.Second); cmd != nil && time.Now().Before(deadline); {
		var used bool
		if cmd, used = a.Update(cmd()); !used {
			t.Fatal("a frame wasn't used")
		}
	}
	if got := a.glide.at(0); got != 1 {
		t.Errorf("ended at %v", got)
	}
}

// With motion reduced, or without a spring, gauges jump.
func TestJump(t *testing.T) {
	t.Parallel()
	sc := style.Default().Scope
	reduced, still := ArcStylesFor(sc), ArcStylesFor(sc)
	reduced.Motion, still.Frequency = anim.Reduced, 0
	for _, st := range []ArcStyles{reduced, still} {
		a := NewArc("").Styles(st)
		if a.To(0.5) != nil || a.glide.at(0) != 0.5 {
			t.Errorf("at %v rather than 0.5", a.glide.at(0))
		}
	}
}

// The colors of a gradient go across the whole bar, so the last only shows in
// a full one. Thresholds win over it.
func TestTones(t *testing.T) {
	t.Parallel()
	tm := terminals()["16"]
	last := ansi.Style{}.ForegroundColor(tm.theme.ToneText(style.Danger).GetForeground().(ansi.BasicColor)).String()
	for name, tc := range map[string]struct {
		c    bloom.Child
		want bool
	}{
		"half":       {NewMeters(Meter{Value: 0.5}).Tone(style.Success, style.Warning, style.Danger), false},
		"full":       {NewMeters(Meter{Value: 1}).Tone(style.Success, style.Warning, style.Danger), true},
		"thresholds": {NewMeters(Meter{Value: 1}).Tone(style.Success, style.Danger).Thresholds(0.7, 0), false},
		"danger":     {NewMeters(Meter{Value: 0.9}).Thresholds(0.7, 0.9), true},
		"half arc":   {NewArc("").Set(0.5).Tone(style.Success, style.Warning, style.Danger), false},
		"full arc":   {NewArc("").Set(1).Tone(style.Success, style.Warning, style.Danger), true},
	} {
		if got := strings.Contains(tm.render(20, 6, tc.c), last); got != tc.want {
			t.Errorf("%s: shows the danger tone: %v, want %v", name, got, tc.want)
		}
	}
}

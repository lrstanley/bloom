// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func percentText(v float64) string { return fmt.Sprintf("%.2f%%", v) }

// uptime is a large stat with all of its parts.
func uptime() *Stat {
	return NewStat("Uptime", 99.98).Look(StatLarge).Format(percentText).Compare(99.96, "vs last 30d").
		Change(func(by float64) string { return fmt.Sprintf("%.2f pts", by) }).Period("30 days").
		Trend(NewSparkline(4, 2, 2, 1, 3, 4, 6, 7, 8, 5, 6).Tone(style.Success))
}

// latency is a compact stat with all of its parts, whose change is bad.
func latency() *Stat {
	return NewStat("Latency p95", 0.142).Format(Duration().Text).Goal(LessIsBetter).Compare(0.12, "vs last week").
		Period("7d").Trend(NewSparkline(1, 3, 5, 5, 7, 7, 5))
}

// tiles are a large stat and four compact ones.
func tiles() []*Stat {
	return []*Stat{
		uptime(),
		NewStat("Requests", 1.24e6).Compare(1.148e6, "vs last week").Period("7d").Trend(NewSparkline(8, 7, 7, 7, 7, 7, 7)),
		NewStat("Errors", 0.31).Format(percentText).Goal(LessIsBetter).Compare(0.352, "vs last week").
			Period("7d").Trend(NewSparkline(5, 4, 5, 4, 2, 2, 1)),
		latency(),
		NewStat("Signups", 318).Compare(306, "vs last week").Period("7d").Trend(NewSparkline(7, 7, 5, 6, 7, 7, 7)),
	}
}

func TestStatNames(t *testing.T) {
	t.Parallel()
	for want, got := range map[string]fmt.Stringer{
		"compact": StatCompact, "large": StatLarge, "inline": StatInline, "look(9)": StatLook(9),
		"outlined": StatOutlined, "filled": StatFilled, "bare": StatBare, "frame(9)": StatFrame(9),
		"more": MoreIsBetter, "less": LessIsBetter, "neither": NeitherIsBetter, "goal(9)": Goal(9),
	} {
		if got.String() != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
	if len(StatLooks()) != len(statLookNames) || len(StatFrames()) != len(statFrameNames) {
		t.Error("a look or a frame is missing")
	}
}

func TestStatChange(t *testing.T) {
	t.Parallel()
	st := StatStylesFor(terminals()["nocolor"].theme.Scope, StatOutlined, style.Neutral)
	for name, tt := range map[string]struct {
		now, before float64
		goal        Goal
		want        string
	}{
		"up":                   {110, 100, MoreIsBetter, "▲ 10%"},
		"down is bad":          {90, 100, MoreIsBetter, "▼ 10%!"},
		"up is bad":            {110, 100, LessIsBetter, "▲ 10%!"},
		"down is good":         {90, 100, LessIsBetter, "▼ 10%"},
		"neither":              {90, 100, NeitherIsBetter, "▼ 10%"},
		"the same":             {100, 100, MoreIsBetter, "→ 0%"},
		"both zero":            {0, 0, MoreIsBetter, "→ 0%"},
		"a decimal":            {104.2, 100, MoreIsBetter, "▲ 4.2%"},
		"rounds to two digits": {109.96, 100, MoreIsBetter, "▲ 10%"},
		"next to nothing":      {100.01, 100, MoreIsBetter, "▲ <0.1%"},
		"many times":           {25_100, 100, MoreIsBetter, "▲ 25k%"},
		"from less than zero":  {-50, -100, MoreIsBetter, "▲ 50%"},
		"from zero":            {12, 0, MoreIsBetter, "▲ 12"},
		"not a number":         {math.NaN(), 100, MoreIsBetter, ""},
		"from no number":       {100, math.Inf(1), MoreIsBetter, ""},
	} {
		c := NewStat("", tt.now).Compare(tt.before, "").Goal(tt.goal).changeText(&st, ansi.GraphemeWidth)
		if c.text != tt.want {
			t.Errorf("%s: got %q, want %q", name, c.text, tt.want)
		}
		if c.w != ansi.StringWidth(tt.want) {
			t.Errorf("%s: width %d of %q", name, c.w, c.text)
		}
	}
}

// The change has the success or the danger tone, by the goal and not by its direction.
func TestStatChangeTone(t *testing.T) {
	t.Parallel()
	sc := terminals()["16"].theme.Scope
	st := StatStylesFor(sc, StatOutlined, style.Neutral)
	for _, tt := range []struct {
		now  float64
		goal Goal
		want lipgloss.Style
	}{
		{2, MoreIsBetter, sc.ToneText(style.Success)},
		{0, MoreIsBetter, sc.ToneText(style.Danger)},
		{2, LessIsBetter, sc.ToneText(style.Danger)},
		{0, LessIsBetter, sc.ToneText(style.Success)},
		{2, NeitherIsBetter, sc.Muted()},
		{1, MoreIsBetter, sc.Muted()},
	} {
		got := NewStat("", tt.now).Compare(1, "").Goal(tt.goal).changeText(&st, ansi.GraphemeWidth)
		if got.style.GetForeground() != tt.want.GetForeground() {
			t.Errorf("1 to %v, %v is better: got %v, want %v", tt.now, tt.goal, got.style.GetForeground(), tt.want.GetForeground())
		}
	}
}

// In less and less room, parts are left out or go on fewer rows, and nothing is cut in half.
func TestStatRoom(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		s    *Stat
		w, h int
		want string
	}{
		"large": {uptime(), 30, 8, `
╭─ Uptime ───────── 30 days ─╮
│ ┌─┐ ┌─┐   ┌─┐ ┌─┐          │
│ └─┤ └─┤   └─┤ ├─┤          │
│ ╶─┘ ╶─┘ . ╶─┘ └─┘ %        │
│                            │
│ ▲ 0.02 pts vs last 30d     │
│ ▅▅▃▃▃▃▃▂▂▄▄▅▅▅▆▆▇▇███▅▅▆▆▆ │
╰────────────────────────────╯`},
		"large without the blank row": {uptime(), 30, 7, `
╭─ Uptime ───────── 30 days ─╮
│ ┌─┐ ┌─┐   ┌─┐ ┌─┐          │
│ └─┤ └─┤   └─┤ ├─┤          │
│ ╶─┘ ╶─┘ . ╶─┘ └─┘ %        │
│ ▲ 0.02 pts vs last 30d     │
│ ▅▅▃▃▃▃▃▂▂▄▄▅▅▅▆▆▇▇███▅▅▆▆▆ │
╰────────────────────────────╯`},
		"large, too narrow for its digits": {uptime(), 20, 4, `
╭─ Uptime ─────────╮
│ 99.98%           │
│ ▅▃▄▅▆█▅▆ 30 days │
╰──────────────────╯`},
		"compact": {latency(), 34, 4, `
╭─ Latency p95 ──────────────────╮
│ 142ms ▲ 18% vs last week       │
│ ▂▂▂▄▄▄▄▆▆▆▆▆▆▆▆████████▆▆▆▆ 7d │
╰────────────────────────────────╯`},
		"compact, one row": {latency(), 22, 3, `
╭─ Latency p95 ──────╮
│ 142ms ▲ 18%        │
╰────────────────────╯`},
		"compact, only the value": {latency(), 12, 4, `
╭─ Laten… ─╮
│ 142ms    │
│ ▄▆██▆ 7d │
╰──────────╯`},
		"compact, no room for a frame": {latency(), 40, 2, `Latency p95 142ms ▲ 18% ▂▄▆▆██▆ 7d`},
		"without a trend": {NewStat("Users", 42).Compare(40, "vs last week").Period("7d"), 26, 4, `
╭─ Users ────────────────╮
│ 42 ▲ 5%                │
│ vs last week · 7d      │
╰────────────────────────╯`},
		"inline":                              {latency().Look(StatInline), 60, 1, `Latency p95 142ms ▲ 18% vs last week ▂▄▆▆██▆ 7d`},
		"inline, without the label":           {latency().Look(StatInline), 22, 1, `142ms ▲ 18% ▂▄▆▆██▆ 7d`},
		"inline, no period without its trend": {latency().Look(StatInline), 16, 1, `142ms ▲ 18%`},
		"inline, only the value":              {latency().Look(StatInline), 5, 1, `142ms`},
		"inline, less than the value":         {latency().Look(StatInline), 4, 1, `142…`},
		"bare": {latency().Frame(StatBare), 20, 3, `
Latency p95
142ms ▲ 18%
▂▂▄▄▆▆▆▆▆█████▆▆▆ 7d`},
		"large, the change cut": {NewStat("Q", 3).Look(StatLarge).Compare(1, ""), 8, 8, `
╭─ Q ──╮
│ ╶─┐  │
│ ╶─┤  │
│ ╶─┘  │
│      │
│      │
│ ▲ 2… │
╰──────╯`},
		"too narrow for the value in a frame": {NewStat("Up", 99999).Format(percentText), 10, 4, `99999.00%`},
		"no number": {NewStat("Users", math.NaN()).Compare(3, "x"), 12, 3, `
╭─ Users ──╮
│ –        │
╰──────────╯`},
	} {
		if got, want := plain(tt.s, tt.w, tt.h), strings.TrimPrefix(tt.want, "\n"); got != want {
			t.Errorf("%s: got\n%s\nwant\n%s", name, got, want)
		}
	}
}

// Where it can choose, a stat is as wide as its label on the border.
func TestStatNaturalSize(t *testing.T) {
	t.Parallel()
	for want, s := range map[bloom.Size]*Stat{
		{W: 23, H: 3}: NewStat("", 4).Label("Open pull request"),
		{W: 26, H: 8}: uptime(),
		{W: 47, H: 1}: latency().Look(StatInline),
		{W: 11, H: 3}: NewStat("Users", math.NaN()).Compare(3, "vs last week"), // no change, so no row for it
	} {
		if got := bloom.Measure(0, 0, s); got != want {
			t.Errorf("got %v, want %v:\n%s", got, want, plain(s, 0, 0))
		}
	}
}

func TestStatInlineTrend(t *testing.T) {
	t.Parallel()
	long := NewStat("", 5).Look(StatInline).Trend(NewSparkline(wave(80, 9, 0).ys...))
	if got := bloom.Measure(0, 1, long).W; got != 1+1+inlineTrend {
		t.Errorf("a long trend makes it %d wide", got)
	}
	long.trend.Labels(SparkHigh)
	mustContain(t, plain(long, 40, 1), "▲ 9")
	long.trend.Labels(0).Width(20)
	if got := bloom.Measure(0, 1, long).W; got != 1+1+20 {
		t.Errorf("a trend with a width of 20 makes it %d wide", got)
	}
}

// What there's no room for is in a tooltip.
func TestStatTooltip(t *testing.T) {
	t.Parallel()
	ui := bloom.New(bloom.WithTooltips(bloom.Tooltips{Delay: -1, Truncated: bloom.TipSink, Explicit: bloom.TipSink}))
	tree := bloom.Column(bloom.Fixed(1, bloom.TooltipSink()), bloom.Fixed(4, bloom.Row(bloom.Fixed(20, latency()))))
	ui.Render(40, 6, tree)
	ui.Update(tea.MouseMotionMsg{X: 14, Y: 2})
	ui.Render(40, 6, tree)
	if got, _ := ui.Tooltip(); got != "vs last week" {
		t.Errorf("the tooltip says %q", got)
	}
}

func TestStatTo(t *testing.T) {
	t.Parallel()
	s := NewStat("Users", 41)
	bloom.Render(20, 3, s)
	if s.To(41) != nil {
		t.Error("the same value moves")
	}
	if s.To(42) == nil {
		t.Error("no command to roll over to the new value")
	}
	if s.Value() != 42 {
		t.Errorf("value %v while it moves", s.Value())
	}
	if _, used := s.Update(tea.KeyPressMsg{Code: 'x'}); used {
		t.Error("used a key")
	}
	mustContain(t, plain(s.Set(43), 20, 3), "43")
	mustContain(t, plain(s.Format(percentText), 20, 3), "43.00%")
	mustContain(t, plain(s.Format(nil), 20, 3), "│ 43 ")
}

// rects returns the places and sizes of the tiles of a grid, as "x,y WxH".
func rects(t *testing.T, g *StatGrid, w, h int) []string {
	t.Helper()
	lines := strings.Split(ansi.Strip(bloom.Render(w, h, g)), "\n")
	var out []string
	for y, line := range lines {
		for x, r := range []rune(line) {
			if r != '╭' {
				continue
			}
			wide, high := 1, 1
			for []rune(line)[x+wide-1] != '╮' {
				wide++
			}
			for []rune(lines[y+high-1])[x] != '╰' {
				high++
			}
			out = append(out, fmt.Sprintf("%d,%d %dx%d", x, y, wide, high))
		}
	}
	return out
}

func TestStatGrid(t *testing.T) {
	t.Parallel()
	small := func(n int) []*Stat {
		out := make([]*Stat, n)
		for i := range out {
			out[i] = NewStat("n", float64(i)).Trend(NewSparkline(1, 2))
		}
		return out
	}
	for name, tt := range map[string]struct {
		g    *StatGrid
		w, h int
		want string
	}{
		"one row":                 {NewStatGrid(small(3)...), 60, 20, "0,0 20x4|20,0 20x4|40,0 20x4"},
		"two and two":             {NewStatGrid(small(4)...), 60, 20, "0,0 30x4|30,0 30x4|0,4 30x4|30,4 30x4"},
		"wide trends":             {NewStatGrid(NewStat("a", 1).Trend(NewSparkline(1, 2).Width(20)), NewStat("b", 1)), 60, 20, "0,0 30x4|30,0 30x4"},
		"trends too wide for two": {NewStatGrid(NewStat("a", 1).Trend(NewSparkline(1, 2).Width(28)), NewStat("b", 1)), 60, 20, "0,0 60x4|0,4 60x3"},
		"cells left over":         {NewStatGrid(small(3)...), 62, 20, "0,0 21x4|21,0 21x4|42,0 20x4"},
		"one column":              {NewStatGrid(small(2)...), 30, 20, "0,0 30x4|0,4 30x4"},
		"gaps":                    {NewStatGrid(small(4)...).Gap(2, 1), 42, 20, "0,0 20x4|22,0 20x4|0,5 20x4|22,5 20x4"},
		"at most two columns":     {NewStatGrid(small(3)...).Columns(2), 90, 20, "0,0 45x4|45,0 45x4|0,4 45x4"},
		"wide columns":            {NewStatGrid(small(2)...).MinWidth(40), 70, 20, "0,0 70x4|0,4 70x4"},
		"large beside four":       {NewStatGrid(append([]*Stat{uptime()}, small(4)...)...), 80, 20, "0,0 40x8|40,0 20x4|60,0 20x4|40,4 20x4|60,4 20x4"},
		"large beside two":        {NewStatGrid(append([]*Stat{uptime()}, small(2)...)...), 80, 20, "0,0 54x8|54,0 26x4|54,4 26x4"},
		"large beside one":        {NewStatGrid(append([]*Stat{uptime()}, small(1)...)...), 80, 20, "0,0 54x8|54,0 26x8"},
		"large on its own row":    {NewStatGrid(append([]*Stat{uptime()}, small(2)...)...), 40, 20, "0,0 40x8|0,8 20x4|20,8 20x4"},
		"two large":               {NewStatGrid(uptime(), uptime()), 80, 20, "0,0 40x8|40,0 40x8"},
		"large after small":       {NewStatGrid(append(small(2), uptime())...), 40, 20, "0,0 20x4|20,0 20x4|0,4 40x8"},
		"too low for large":       {NewStatGrid(uptime(), small(1)[0]), 60, 6, "0,0 30x4|30,0 30x4"},
		"too low for a frame":     {NewStatGrid(small(2)...), 60, 2, ""},
		"beside inline ones":      {NewStatGrid(NewStat("n", 1), NewStat("n", 1), NewStat("n", 1).Look(StatInline)).MinWidth(18), 58, 9, "0,0 18x3|20,0 18x3"},
		"none":                    {NewStatGrid(), 60, 2, ""},
	} {
		if got := strings.Join(rects(t, tt.g, tt.w, tt.h), "|"); got != tt.want {
			t.Errorf("%s: got %s, want %s\n%s", name, got, tt.want, plain(tt.g, tt.w, tt.h))
		}
	}
	mustContain(t, plain(NewStatGrid(small(2)...), 60, 2), "n 0", "n 1")
}

// Where a grid can be as wide as it likes, it's as wide as its columns need.
func TestStatGridNaturalSize(t *testing.T) {
	t.Parallel()
	small := []*Stat{NewStat("a", 1), NewStat("b", 2), NewStat("c", 3)}
	for name, tt := range map[string]struct {
		g    *StatGrid
		want bloom.Size
	}{
		"one row":          {NewStatGrid(small...), bloom.Size{W: 54, H: 3}},
		"two columns":      {NewStatGrid(small...).Columns(2), bloom.Size{W: 36, H: 6}},
		"beside a large":   {NewStatGrid(tiles()...).MinWidth(20), bloom.Size{W: 80, H: 8}},
		"large, by itself": {NewStatGrid(uptime()).MinWidth(20).Columns(1), bloom.Size{W: 40, H: 8}},
	} {
		if got := bloom.Measure(0, 0, tt.g); got != tt.want {
			t.Errorf("%s: got %v, want %v", name, got, tt.want)
		}
	}
}

// The size that a grid reports is what its rows measure.
func TestStatGridMeasure(t *testing.T) {
	t.Parallel()
	for name, g := range map[string]*StatGrid{
		"none apart":  NewStatGrid(tiles()...),
		"apart":       NewStatGrid(tiles()...).Gap(2, 1),
		"some inline": NewStatGrid(append(tiles(), latency().Look(StatInline))...),
		"narrow":      NewStatGrid(tiles()...).MinWidth(5),
	} {
		rows := bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
			r, _ := g.Layout(ctx).(statRows)
			return r.rows
		})
		for w := 1; w <= 130; w++ {
			got, want := bloom.Measure(w, 0, bloom.Column(g)), bloom.Measure(w, 0, bloom.Column(rows))
			if got.H != want.H || got.W < want.W || got.W > w {
				t.Fatalf("%s, %d wide: got %v, want %v", name, w, got, want)
			}
		}
	}
}

// A grid fits every width and height: no line is wider, and every value shows.
func TestStatGridFits(t *testing.T) {
	t.Parallel()
	for w := 1; w <= 130; w++ {
		for _, h := range []int{0, 1, 5, 9, 14} {
			got := plain(NewStatGrid(tiles()...), w, h)
			for line := range strings.Lines(got) {
				if n := ansi.StringWidth(strings.TrimRight(line, "\n")); n > w {
					t.Fatalf("%dx%d: a line is %d wide:\n%s", w, h, n, got)
				}
			}
			if h == 0 && w >= 12 {
				mustContain(t, got, "1.24M", "0.31%", "142ms", "318")
			}
		}
	}
}

func TestStatGridUpdate(t *testing.T) {
	t.Parallel()
	a, b := NewStat("a", 1), NewStat("b", 1)
	g := NewStatGrid(a, b)
	bloom.Render(60, 4, g)
	if _, used := g.Update(tea.KeyPressMsg{Code: 'x'}); used {
		t.Error("used a key")
	}
	cmd := b.To(2)
	if cmd == nil {
		t.Fatal("no command")
	}
	if _, used := g.Update(cmd()); !used {
		t.Error("the frame of a tile isn't used")
	}
}

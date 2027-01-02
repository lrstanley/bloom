// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chart

import (
	"strings"
	"testing"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/blend"
	tea "charm.land/bubbletea/v2"
)

// flat is a plot of 20×8 cells with a line at 0, whose axes go from 0 to 19 and to 7.
func flat(notes ...Note) *Plot {
	return bare(NewSeries("", NewLine(0, 0).At(0, 19))).X(Linear().Range(0, 19)).Y(Linear().Range(0, 7)).Notes(notes...)
}

func TestNotes(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		note Note
		want []string
	}{
		"a limit":             {RuleY(5).Label("max"), []string{"", "", "╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌max╌"}},
		"an event":            {RuleX(5).Label("v2"), []string{"     ╎ v2", "     ╎"}},
		"an event at the end": {RuleX(18).Label("v2"), []string{"               v2 ╎", "                  ╎"}},
		"a span":              {SpanX(4, 12).Label("out"), []string{"    ╎  out  ╎", "    ╎       ╎"}},
		"a span across":       {SpanY(6, 4).Label("ok"), []string{"", "╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌ok╌", "", "╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌", ""}},
		"partly out of sight": {SpanX(15, 90), []string{"               ╎   ╎", "               ╎   ╎"}},
		"out of sight":        {RuleX(20).Label("gone"), []string{"", ""}},
		"out of sight too":    {RuleY(-1).Label("gone"), []string{"", ""}},
		"too long":            {RuleX(9).Label("a long story"), []string{"         ╎ a long s…", "         ╎"}},
		"one cell":            {SpanX(3, 3.2), []string{"   ╎", "   ╎"}},
	} {
		got := strings.Split(plain(flat(tt.note), 20, 8), "\n")
		for i, want := range tt.want {
			if got[i] != want {
				t.Errorf("%s: row %d is %q, want %q\n%s", name, i, got[i], want, strings.Join(got, "\n"))
				break
			}
		}
	}

	// Labels keep out of each other's way, and the marks are over the lines.
	got := strings.Split(plain(flat(RuleX(4).Label("first"), RuleX(6).Label("second"), RuleY(0)), 20, 8), "\n")
	if got[0] != "    ╎ first" || got[1] != "    ╎ ╎ second" && got[1] != "    ╎ second" || strings.Contains(got[7], "╌") {
		t.Errorf("got\n%s", strings.Join(got, "\n"))
	}
	// A limit goes through the bars.
	p := marks(NewSeries("", NewBars(8, 2))).Y(Linear().Range(0, 8)).Notes(RuleY(4))
	if got := plain(p, 10, 4); strings.Count(got, "╌") != 10 {
		t.Errorf("the line is behind the bars:\n%s", got)
	}
	// Names go down a sideways plot, so what's on the x-axis is a line down.
	side := marks(NewSeries("", NewBars(8, 2))).Y(Categories("a", "b")).X(Linear().Range(0, 9)).Notes(RuleX(5), RuleY(1))
	got = strings.Split(plain(side, 10, 4), "\n")
	if !strings.Contains(got[0], "╎") || !strings.Contains(got[2]+got[3], "╌╌╌") {
		t.Errorf("got\n%s", strings.Join(got, "\n"))
	}
	// On a log scale, zero has no place.
	plain(flat(RuleY(0), SpanY(0, 5)).Y(Log()), 20, 8)
	// Nor has anything without data.
	mustContain(t, plain(NewPlot().Notes(RuleY(1).Label("max")), 30, 8), "No data")
}

func TestNoteColors(t *testing.T) {
	t.Parallel()
	tm := terminals()["truecolor"]
	p := flat(SpanX(4, 9).Tone(style.Danger), RuleX(6).Tone(style.Info))
	tm.render(20, 8, p)
	st := p.styles.Get()
	back := st.Notes[style.Danger].Band.GetBackground()
	for x, want := range map[int]bool{3: false, 4: true, 6: true, 9: true, 10: false} {
		if got := p.drawn.cells.CellAt(x, 2).Style.Bg; blend.Same(got, back) != want {
			t.Errorf("at %d, the background is %v", x, got)
		}
	}
	if got := p.drawn.cells.CellAt(6, 2); got.Content != "╎" || !blend.Same(got.Style.Fg, st.Notes[style.Info].Line.GetForeground()) {
		t.Errorf("the line is %q in %v", got.Content, got.Style.Fg)
	}
	// A theme of a program's own can leave them out.
	p.Styles(PlotStyles{})
	tm.render(20, 8, p)
}

func TestNoteTip(t *testing.T) {
	t.Parallel()
	p := NewPlot(NewSeries("a", ramp(1, 2, 3, 4, 5))).Notes(
		RuleX(2).Label("deployed"), SpanX(3, 4).Label("outage"), RuleY(2).Label("limit"), RuleX(4))
	s := newScreen(p, 60, 14)
	for i, want := range []string{"", "", "╎ deployed", "╎ outage", "╎ outage"} {
		s.press(tea.KeyRight)
		if i == 0 {
			s.press(tea.KeyHome)
		}
		if got := strings.Count(s.out, want) > 0; !got {
			t.Errorf("at %d, there's no %q:\n%s", i, want, s.out)
		}
	}
	mustNotContain(t, s.out, "╎ limit", "╎ deployed")
}

// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package diff

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// TestFlow checks that a part of a diff that's in something longer is what the whole has
// there, and that it's the height it says.
func TestFlow(t *testing.T) {
	t.Parallel()
	var a, b strings.Builder
	for i := range 90 {
		fmt.Fprintf(&a, "line %d that is long enough to wrap in a column that has so little room\n", i)
		if i%20 == 3 {
			fmt.Fprintf(&b, "another line %d\n", i)
			continue
		}
		fmt.Fprintf(&b, "line %d that is long enough to wrap in a column that has so little room\n", i)
	}
	for _, mode := range []Mode{Unified, Split} {
		for _, w := range []int{40, 90} {
			t.Run(fmt.Sprintf("%v-%d", mode, w), func(t *testing.T) {
				t.Parallel()
				v := New().Mode(mode).Wrap(true)
				f := v.Flow().SetFiles(Compare("a.go", "a.go", a.String(), b.String()))
				n := f.Rows(w)
				rows := func(from, to int) []string {
					s := ansi.Strip(bloom.Render(w, to-from, f.Part(from, to)))
					return strings.Split(strings.ReplaceAll(s, "\u00a0", " "), "\n")
				}
				all := rows(0, n)
				if strings.TrimSpace(all[n-1]) == "" {
					t.Errorf("the last of %d rows is empty:\n%s", n, strings.Join(all, "\n"))
				}
				for from := 0; from+7 <= n; from += 3 {
					if got := rows(from, from+7); !slices.Equal(got, all[from:from+7]) {
						t.Fatalf("from row %d:\n%s\nwant:\n%s", from, strings.Join(got, "\n"), strings.Join(all[from:from+7], "\n"))
					}
				}
			})
		}
	}
}

// TestFlowStyles checks that those of one view share its styles, until it gets others.
func TestFlowStyles(t *testing.T) {
	t.Parallel()
	v := New()
	a, b := v.Flow(), v.Flow()
	v.Look(Bars)
	c := v.Flow()
	if a.v.shared != b.v.shared || a.v.shared == c.v.shared {
		t.Error("the styles aren't shared as they should be")
	}
}

// TestFlowMark checks that each match of a search is on the row that it's said to be on, and
// that only that one is drawn as the current one.
func TestFlowMark(t *testing.T) {
	t.Parallel()
	was := "one\ntwo words, and so many more of them that it has to wrap before the needle\nthree\n"
	is := "one needle\ntwo words, and so many more of them that it has to wrap before the Needle needle\nthree\n"
	re := regexp.MustCompile("(?i)needle")
	var old, other strings.Builder // in which all lines change, with more of the old ones
	for i := range 20 {
		fmt.Fprintf(&old, "old %d needle\nand one more\n", i)
		fmt.Fprintf(&other, "%d is new, needle\n", i)
	}
	for _, mode := range []Mode{Unified, Split} {
		f := New().Mode(mode).Flow().SetFiles(Compare("a", "a", old.String(), other.String()))
		f.Rows(100)
		f.Mark(re, -1)
		rows := strings.Split(bloom.Render(100, f.Rows(100), f.Part(0, f.Rows(100))), "\n")
		for i := range 40 {
			want := fmt.Sprintf("old %d needle", i)
			if i >= 20 {
				want = fmt.Sprintf(" %d is new, needle", i-20)
			}
			if row := f.RowOf(i); !strings.Contains(ansi.Strip(rows[row]), want) {
				t.Errorf("%v: %q isn't on row %d, which has %q", mode, want, row, ansi.Strip(rows[row]))
			}
		}
		for _, w := range []int{30, 60, 100} {
			st := StylesFor(style.New(style.Derive(style.Colors{}, style.DepthNone)).On(style.Background), Fills)
			st.Match, st.MatchCurrent = lipgloss.NewStyle(), lipgloss.NewStyle().Blink(true)
			f = New().Mode(mode).Wrap(true).Styles(st).Flow().SetFiles(Compare("a", "a", was, is), Compare("b", "b", was, is))
			n := f.Rows(w)
			for i := range 8 {
				f.Mark(re, i)
				var at []int
				for y, row := range strings.Split(bloom.Render(w, n, f.Part(0, n)), "\n") {
					if blinks.MatchString(row) {
						at = append(at, y)
					}
				}
				if len(at) != 1 || at[0] != f.RowOf(i) {
					t.Errorf("%v in %d columns: match %d is on rows %v, and it says %d", mode, w, i, at, f.RowOf(i))
				}
			}
			f.Mark(re, 8)
			if f.RowOf(8) != 0 {
				t.Error("there's another match")
			}
			f.Mark(nil, -1)
			if s := bloom.Render(w, n, f.Part(0, n)); blinks.MatchString(s) {
				t.Error("there's still a match once the search is over")
			}
		}
	}
}

var blinks = regexp.MustCompile(`\x1b\[(\d+;)*5(;\d+)*m`)

// TestFlowHeaders checks that a header in a Flow is the same as any other, and that a click on
// it does nothing. What the Flow is in couldn't tell that it's shorter then.
func TestFlowHeaders(t *testing.T) {
	t.Parallel()
	f := New().Flow().SetFiles(several()...)
	n := f.Rows(80)
	ui := bloom.New()
	draw := func() string { return ui.Render(80, n, f.Part(0, n)) }
	all := draw()
	st := f.v.drawn.st
	if st.Marker == " " || strings.Contains(all, st.Marker) {
		t.Errorf("a header is the current one:\n%s", all)
	}
	for y, row := range strings.Split(ansi.Strip(all), "\n") {
		if !strings.Contains(row, "@@") && !strings.Contains(row, "unchanged") && !strings.Contains(row, ".go") {
			continue
		}
		at := tea.Mouse{X: 6, Y: y, Button: tea.MouseLeft}
		ui.Update(tea.MouseClickMsg(at))
		ui.Update(tea.MouseReleaseMsg(at))
		draw()
		if got := f.Rows(80); got != n {
			t.Fatalf("a click on %q left %d rows of %d", row, got, n)
		}
	}
}

// BenchmarkFlowRows asks for the row of every match, as a search does that goes to the first one
// in sight.
func BenchmarkFlowRows(b *testing.B) {
	for _, n := range []int{1_000, 30_000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			f := New().Flow().SetFiles(Compare("a", "a", "", strings.Repeat("a needle\n", n)))
			f.Rows(100)
			f.Mark(regexp.MustCompile("needle"), -1)
			for b.Loop() {
				for i := range n {
					f.RowOf(i)
				}
			}
			b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*n), "ns/match")
		})
	}
}

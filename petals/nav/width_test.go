// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package nav

import (
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// checkWidth checks what build returns at each of widths.
func checkWidth(t *testing.T, h int, widths []int, build func(heart string) bloom.Child) {
	t.Helper()
	for _, w := range widths {
		widthtest.Check(t, w, h, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
			c := build(heart)
			return func() bloom.Child { return c }, nil
		})
	}
}

func TestTabsWidth(t *testing.T) {
	t.Parallel()
	for _, look := range TabsLooks() {
		for _, glyphs := range []bool{false, true} {
			checkWidth(t, 5, []int{80, 34, 14}, func(heart string) bloom.Child {
				st := TabsStylesFor(style.Default().Scope, look, style.Primary)
				st.Glide = style.Transition{}
				if glyphs {
					st.Close, st.Modified, st.Before, st.After = heart, heart+heart, heart, heart
					st.Separator, st.IndicatorChar, st.Prev, st.Next, st.Gap = heart, heart, heart, heart, 3
				}
				return NewTabs(
					Tab[int]{Value: 1, Label: heart + " one", Badge: heart},
					Tab[int]{Value: 2, Label: heart + " two " + heart, Closable: true},
					Tab[int]{Value: 3, Label: "three", Closable: true, Modified: true},
					Tab[int]{Value: 4, Label: heart, Modified: true},
				).SetID("tabs").Styles(st).Select(1)
			})
		}
	}
}

func TestBreadcrumbsWidth(t *testing.T) {
	t.Parallel()
	for _, look := range BreadcrumbsLooks() {
		for _, glyphs := range []bool{false, true} {
			checkWidth(t, 6, []int{60, 30, 12}, func(heart string) bloom.Child {
				st := BreadcrumbsStylesFor(style.Default().Scope, look, style.Primary)
				if glyphs {
					st.Sep, st.Down, st.More = heart, heart, heart
				}
				siblings := func() []Crumb[int] {
					return []Crumb[int]{{Value: 2, Label: heart + " docs"}, {Value: 9, Label: "other"}}
				}
				b := NewBreadcrumbs(
					Crumb[int]{Value: 1, Label: heart, Icon: heart},
					Crumb[int]{Value: 2, Label: heart + " docs", Siblings: siblings},
					Crumb[int]{Value: 3, Label: "guides " + heart},
					Crumb[int]{Value: 4, Label: heart + heart + " here", Siblings: siblings},
				).SetID("crumbs").Styles(st)
				b.toggle(3)
				return b
			})
		}
	}
}

func TestPaginatorWidth(t *testing.T) {
	t.Parallel()
	for _, look := range PaginatorLooks() {
		for _, jumping := range []bool{false, true} {
			checkWidth(t, 3, []int{90, 50, 24}, func(heart string) bloom.Child {
				st := PaginatorStylesFor(style.Default().Scope, look, style.Primary)
				st.More, st.Dot, st.DotCurrent, st.Of = heart, heart, heart+heart, heart
				st.Prev, st.PrevLabel, st.Next, st.NextLabel = heart, heart+" back", heart, "on "+heart
				st.JumpLabel, st.JumpOf, st.Enter, st.SizeLabel = heart+" page", heart, heart, heart+" rows"
				p := NewPaginator(120).SetID("pages").SetSize(10).Sizes(10, 20).Styles(st).Select(5).
					Range(func(int, int, int) string { return heart + " items" })
				if jumping {
					p.Jump()
				}
				return p
			})
		}
	}
}

func TestStatusBarWidth(t *testing.T) {
	t.Parallel()
	for _, look := range StatusBarLooks() {
		for _, glyphs := range []bool{false, true} {
			checkWidth(t, 1, []int{80, 40, 16}, func(heart string) bloom.Child {
				st := StatusBarStylesFor(style.Default().Scope, look)
				if glyphs {
					st.Sep, st.ThinRight, st.ThinLeft = heart, heart, heart
				}
				if glyphs && st.ArrowRight != "" {
					st.ArrowRight, st.ArrowLeft = heart, heart
				}
				return NewStatusBar().SetID("bar").Styles(st).
					Left(
						Segment{Text: heart + " normal", Short: heart, Badge: true, Weight: 2},
						Segment{Text: heart + " a path " + heart, MinWidth: 6, Weight: 1},
					).
					Center(Segment{Text: heart + "\n" + heart}).
					Right(Segment{Text: "12 " + heart, Child: bloom.Text("x")}, Segment{Text: heart}, Segment{Text: heart})
			})
		}
	}
}

func TestStepperWidth(t *testing.T) {
	t.Parallel()
	for _, look := range StepperLooks() {
		for _, glyphs := range []bool{false, true} {
			checkWidth(t, 12, []int{90, 40, 14}, func(heart string) bloom.Child {
				st := StepperStylesFor(style.Default().Scope, look, style.Primary)
				st.Fill = style.Transition{}
				if glyphs {
					st.Optional, st.Line, st.LineDone = heart, heart, heart
					st.Done.Mark, st.Current.Open, st.Current.Close = heart, heart, heart
				}
				return NewStepper(
					Step{Label: heart + " plan"},
					Step{Label: heart + " pay " + heart, Detail: heart + " by card", Optional: true},
					Step{Label: "done", Detail: "sent to " + heart + heart + heart + " all"},
				).SetID("steps").Styles(st).Select(1).Count(func(int, int) string { return heart + " of 3" })
			})
		}
	}
}

// TestRowsOf checks that the rows counted for a text are those that bloom draws it in.
func TestRowsOf(t *testing.T) {
	t.Parallel()
	for _, text := range []string{"a", "one two three", "one\ntwo  three four", "a\tb\tc", "❤️❤️❤️ ❤️❤️ and more", "well-known long-winded words"} {
		for _, st := range []lipgloss.Style{lipgloss.NewStyle(), lipgloss.NewStyle().Padding(1, 2)} {
			for w := range 20 {
				if w > 0 && w <= st.GetHorizontalFrameSize() {
					continue
				}
				want := bloom.Measure(w, 0, bloom.Text(text).Style(st)).H
				if got := rowsOf(text, st, w, ansi.GraphemeWidth); got != want {
					t.Errorf("%q takes %d rows in %d cells, want %d", text, got, w, want)
				}
			}
		}
	}
}

// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package feedback

import (
	"errors"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// checkWidth checks what build returns, which draws heart, at w×h. There's text
// after it, which moves if it's measured wrong.
func checkWidth(t *testing.T, w, h int, build func(heart string) bloom.Child) {
	t.Helper()
	widthtest.Check(t, w, h, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
		c := bloom.Column(bloom.Auto(bloom.Row(bloom.Auto(build(heart)), bloom.Text("|"))))
		return func() bloom.Child { return c }, nil
	})
}

func stopped() time.Time { return time.Unix(1_700_000_000, 0) }

// heartBadge returns st with heart for its brackets.
func heartBadge(st BadgeStyles, heart string) BadgeStyles {
	st.Open, st.Close = heart, heart
	return st
}

func TestLabelWidth(t *testing.T) {
	t.Parallel()
	for _, v := range style.Variants() {
		for _, w := range []int{40, 9} {
			checkWidth(t, w, 1, func(heart string) bloom.Child {
				return NewBadge(heart + " new " + heart).StylesFunc(func(sc style.Scope) BadgeStyles {
					return heartBadge(BadgeStylesFor(sc, style.Info, v), heart)
				})
			})
			checkWidth(t, w, 1, func(heart string) bloom.Child {
				return NewTag(heart + " tag " + heart).StylesFunc(func(sc style.Scope) TagStyles {
					st := TagStylesFor(sc, style.Info, v)
					st.Idle, st.Mark = heartBadge(st.Idle, heart), heart
					return st
				})
			})
			checkWidth(t, w, 1, func(heart string) bloom.Child {
				return NewAvatar("Ada").Initials("A" + heart).Presence(Online).StylesFunc(func(sc style.Scope) AvatarStyles {
					st := AvatarStylesFor(sc, style.Info, v)
					st.BadgeStyles, st.Online.Glyph = heartBadge(st.BadgeStyles, heart), heart
					return st
				})
			})
		}
	}
	checkWidth(t, 20, 1, func(heart string) bloom.Child {
		return NewDot("api " + heart).Note(heart + " live").StylesFunc(func(sc style.Scope) DotStyles {
			st := DotStylesFor(sc, style.Success)
			st.Glyph = heart
			return st
		})
	})
}

// heartSpinner returns st with heart in all of its glyphs.
func heartSpinner(st SpinnerStyles, heart string) SpinnerStyles {
	st.Spin = NewSpin(time.Second/10, heart+".", "."+heart, heart)
	st.Still = heart + "!"
	for _, m := range []*OutcomeMark{&st.Succeeded, &st.Failed, &st.Warned, &st.Canceled} {
		m.Glyph = heart
	}
	return st
}

func TestSpinnerWidth(t *testing.T) {
	t.Parallel()
	for name, set := range map[string]func(s *Spinner, st *SpinnerStyles){
		"plain":   func(*Spinner, *SpinnerStyles) {},
		"reduced": func(_ *Spinner, st *SpinnerStyles) { st.Motion = anim.Reduced },
		"turning": func(_ *Spinner, st *SpinnerStyles) {
			st.Motion, st.Spin.Frames = anim.Reduced, [][]Cell{st.Spin.Frames[2][:1]}
		},
		"off":      func(_ *Spinner, st *SpinnerStyles) { st.Motion = anim.Off },
		"shimmer":  func(_ *Spinner, st *SpinnerStyles) { st.Shimmer, st.ShimmerWidth = 1500*time.Millisecond, 4 },
		"entrance": func(_ *Spinner, st *SpinnerStyles) { st.Entrance = 1500 * time.Millisecond },
		"ellipsis": func(_ *Spinner, st *SpinnerStyles) { st.Ellipsis = true },
		"finished": func(s *Spinner, _ *SpinnerStyles) { s.Finish(Failed) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, w := range []int{40, 12} {
				checkWidth(t, w, 1, func(heart string) bloom.Child {
					at := stopped()
					s := NewSpinner(heart + " loading " + heart).ShowElapsed(0)
					s.now = func() time.Time { return at }
					s.Start()
					at = at.Add(800 * time.Millisecond)
					st := heartSpinner(SpinnerStylesFor(spinDepths()["truecolor"], QuadGap), heart)
					set(s, &st)
					return s.Styles(st)
				})
			}
		})
	}
}

// A frame that's narrower to the terminal than the widest keeps what's after it in
// place.
func TestSpinFrameWidth(t *testing.T) {
	t.Parallel()
	at := stopped()
	s, st := NewSpinner("x"), SpinnerStylesFor(style.Default().Scope, NewSpin(time.Second, widthtest.Emoji, "ab"))
	s.now = func() time.Time { return at }
	s.Styles(st).Start()
	ui := bloom.New()
	for range 2 {
		out := ui.Render(8, 1, s)
		before, _, _ := strings.Cut(out, "x")
		if x := lipgloss.Width(strings.ReplaceAll(before, widthtest.Emoji, widthtest.Plain)); x != 3 {
			t.Errorf("the label is at %d, and not 3: %q", x, out)
		}
		at = at.Add(time.Second)
	}
}

func TestProgressWidth(t *testing.T) {
	t.Parallel()
	for name, set := range map[string]func(p *Progress){
		"block":    func(*Progress) {},
		"line":     func(p *Progress) { p.Bar(LineBar) },
		"segments": func(p *Progress) { p.Bar(SegmentBar) },
		"inside":   func(p *Progress) { p.Inside(true) },
		"narrow":   func(p *Progress) { p.Inside(true).Width(7) },
		"unknown":  func(p *Progress) { p.Total(0) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, w := range []int{60, 24, 12} {
				checkWidth(t, w, 1, func(heart string) bloom.Child {
					p := NewProgress().Total(10).Readouts(Count | Rate).Unit(func(n float64) string { return heart + Number(n) })
					p.now = stopped
					set(p)
					return p.Set(4)
				})
			}
		})
	}
}

// Text that's drawn over the bar keeps all of its characters, however wide they are.
func TestProgressInsideWide(t *testing.T) {
	t.Parallel()
	p := NewProgress().Total(10).Readouts(Count).Inside(true).Width(20).Unit(func(n float64) string { return "世界" + Number(n) })
	if got := line(p.Set(4), 20); !strings.Contains(got, "世界4/世界10") || lipgloss.Width(got) != 20 {
		t.Errorf("drew %q in %d cells", got, lipgloss.Width(got))
	}
}

func TestChecklistWidth(t *testing.T) {
	t.Parallel()
	for _, look := range []ChecklistLook{ChecklistPlain, ChecklistTree, ChecklistBoxed} {
		t.Run(look.String(), func(t *testing.T) {
			t.Parallel()
			for _, w := range []int{50, 24} {
				checkWidth(t, w, 20, func(heart string) bloom.Child {
					c := NewChecklist(
						Step{Key: "a", Label: heart + " check out " + heart},
						Step{Key: "b", Label: "Test " + heart, Steps: []Step{
							{Key: "b1", Label: heart + " one"},
							{Key: "b2", Label: "two " + heart, Body: bloom.Text("its " + heart + " body")},
							{Key: "b3", Label: "three"},
						}},
						Step{Key: "c", Label: "Publish " + heart},
					).Title("CI " + heart).StylesFunc(func(sc style.Scope) ChecklistStyles {
						st := ChecklistStylesFor(sc, look)
						st.Spinner = heartSpinner(st.Spinner, heart)
						st.Done.Glyph, st.Warned.Glyph, st.Pending.Glyph, st.Gutter = heart+heart, heart, heart, heart+" "
						if look == ChecklistTree {
							st.Indent, st.Guide.Tee, st.Guide.Elbow = heart+"  ", heart+"─", heart
						}
						return st
					}).Summary(func(s StepInfo) bloom.Child {
						switch s.Key {
						case "a":
							return bloom.Text(heart + " summary").Truncate()
						case "b1":
							return bloom.Text(heart + heart) // less than it gives others
						}
						return nil
					})
					c.now = stopped
					c.Start("a")
					c.Print("a", heart+" first\nsecond "+heart)
					c.Warn("a", "careful "+heart)
					c.Expand("a", true)
					c.Start("b1")
					c.Print("b1", "got "+heart+" this far")
					c.Start("b2")
					c.Focus()
					return c
				})
			}
		})
	}
}

func TestTasksWidth(t *testing.T) {
	t.Parallel()
	for name, set := range map[string]func(ts *Tasks, heart string){
		"plain": func(*Tasks, string) {},
		"boxed": func(ts *Tasks, heart string) { ts.Boxed(true).Header("LAYER " + heart) },
		"columns": func(ts *Tasks, heart string) {
			ts.Columns(TaskColumn{Title: heart + " WHERE", Text: func(TaskInfo) string { return heart + " here" }}, ColumnPercent, ColumnSize).
				Header(heart)
		},
		"overall": func(ts *Tasks, heart string) { ts.OverallLabel(strings.Repeat(heart, 40)) },
		"header":  func(ts *Tasks, heart string) { ts.Header(strings.Repeat(heart, 40)) },
		"done":    func(ts *Tasks, _ string) { ts.Done("run"); ts.Done("wait") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, look := range []TasksLook{TasksBlock, TasksCompact} {
				for _, w := range []int{90, 50, 28} {
					checkWidth(t, w, 14, func(heart string) bloom.Child {
						ts := NewTasks(
							Task{Key: "done", Name: "done " + heart, Total: 10},
							Task{Key: "run", Name: heart + " the widest of all", Note: heart + " note", Total: 10},
							Task{Key: "more", Name: "more", Total: 10000},
							Task{Key: "wait", Name: "wait", Note: heart, Total: 5},
							Task{Key: "fail", Name: "fail " + heart + heart},
						).Title("Pull " + heart).OverallLabel("all " + heart).
							Unit(func(n float64) string { return heart + Number(n) }).
							OnRetry(func(string) tea.Cmd { return nil }).
							StylesFunc(func(sc style.Scope) TasksStyles {
								st := TasksStylesFor(sc, look)
								st.Spinner = heartSpinner(st.Spinner, heart)
								st.Done.Glyph, st.Overall.Glyph = heart, heart+heart
								st.Bar.Frequency, st.OverallBar.Frequency = 0, 0
								return st
							})
						km := DefaultTasksKeyMap()
						km.Retry.Label = "retry " + heart
						ts.KeyMap(km)
						ts.now = stopped
						ts.Start("done")
						ts.Done("done")
						ts.Start("more")
						ts.Done("more")
						ts.Start("run")
						ts.To("run", 4)
						ts.SetNote("run", heart+" new note")
						ts.Start("fail")
						ts.Fail("fail", errors.New(heart+" no such layer "+heart))
						ts.Focus()
						set(ts, heart)
						return ts
					})
				}
			}
		})
	}
}

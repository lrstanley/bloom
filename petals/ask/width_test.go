// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ask

import (
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/widthtest"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// hearts returns a session in look l, with heart in its marks.
func hearts(l Look, heart string) *Session {
	s := drawn().Look(l)
	st := *s.st()
	st.Asking.Glyph, st.Answered.Glyph, st.Canceled.Glyph = heart, heart+"!", heart
	st.ErrorMark, st.Yes = heart+" ", "Yes "+heart
	return s.Styles(st)
}

func TestQuestionWidth(t *testing.T) {
	t.Parallel()
	for _, l := range Looks() {
		for name, ask := range map[string]func(s *Session, heart string) screen{
			"text": func(s *Session, heart string) screen {
				return newAsking(s.Text(heart+" Name").Default("a "+heart).Help("what "+heart+" it is"), s.st())
			},
			"confirm": func(s *Session, heart string) screen {
				return newAsking(s.Confirm("Really "+heart+"?"), s.st())
			},
			"select": func(s *Session, heart string) screen {
				return newAsking(s.Select(heart+" City", Option[int]{Value: 1, Label: heart + " Ams", Detail: "nl"}, Option[int]{Value: 2, Label: "Paris"}), s.st())
			},
			"work": func(s *Session, heart string) screen {
				return testJob(s, feedback.NewProgress().Total(10), does(heart+" Upload", nil), does("Check "+heart, nil))
			},
		} {
			t.Run(l.String()+"-"+name, func(t *testing.T) {
				t.Parallel()
				for _, w := range []int{72, 30} {
					widthtest.Check(t, w, 12, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
						s := hearts(l, heart)
						p := newProgram(s, ask(s, heart))
						p.Init()
						return func() bloom.Child {
							// The session's theme has no motion, so the spinner stays still.
							return bloom.Box(lipgloss.NewStyle(), p.screen.layout(p, w, 12)).Theme(s.scope())
						}, func(msg tea.Msg) tea.Cmd { return p.screen.update(p, msg) }
					})
				}
			})
		}
	}
}

func TestAnswerWidth(t *testing.T) {
	t.Parallel()
	for _, l := range Looks() {
		for _, w := range []int{72, 24, 16} {
			widthtest.Check(t, w, 4, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
				s := hearts(l, heart)
				st := s.st()
				return func() bloom.Child {
					return bloom.Column(
						bloom.Auto(st.answered(heart+" Project "+heart, "tui "+heart, false, w)),
						bloom.Auto(st.answered(heart+" Project "+heart, "", true, w)),
						bloom.Auto(st.pair(nil, bloom.Text(heart+" Production"), bloom.Text("a "+heart+" b"), w)),
					)
				}, nil
			})
		}
	}
}

// A program measures text as its terminal does, and so does what it leaves there.
func TestProgramWidth(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		report bool
		pad    int
	}{"before the report": {false, 11}, "after the report": {true, 10}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := drawn()
			r, _ := asks(t, s.Text(widthtest.Emoji+" City").Default("Ams"))
			if tt.report {
				r.send(tea.ModeReportMsg{Mode: ansi.ModeUnicodeCore, Value: ansi.ModeReset})
			}
			want := "  " + widthtest.Emoji + " City" + strings.Repeat(" ", tt.pad-1) + "Ams"
			r.shows(want).keys("enter")
			if got := plain(r.p.left); got != want {
				t.Errorf("it leaves %q, want %q", got, want)
			}
		})
	}
}

// What's written between the programs isn't cut if its width isn't known.
func TestPipedWidth(t *testing.T) {
	t.Parallel()
	const family = "👨‍👩‍👧‍👦" // eight cells to some terminals, and two to others
	var out strings.Builder
	New().Output(&out).Line(family+" Family", "the Smiths "+family)
	if got := out.String(); !strings.Contains(got, "the Smiths "+family) {
		t.Errorf("it wrote %q", got)
	}
}

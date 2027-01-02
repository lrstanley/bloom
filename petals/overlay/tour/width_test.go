// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package tour

import (
	"strings"
	"testing"

	"bloomfx.dev/petals/internal/widthtest"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// TestWidth has no emoji in the labels of the buttons, and no text that wraps elsewhere
// where one is two cells. Both are measured with [bloom.Measure], which always takes it
// for that.
func TestWidth(t *testing.T) {
	t.Parallel()
	for name, set := range map[string]func(heart string) *Tour{
		"text": func(heart string) *Tour {
			return New(
				Step{Target: "target", Title: heart + " Folders " + heart, Text: strings.Repeat("They're here. "+heart+" ", 5)},
				Step{Title: "Next"},
			)
		},
		"items": func(heart string) *Tour {
			return NewWhatsNew(heart+" What's new "+heart, Step{
				Title: "0.9", Items: []string{heart + " Themes", "Fading " + heart}, Body: bloom.Text(strings.Repeat(heart+" body ", 9) + heart),
			}, Step{Title: "Next"}, Step{Title: "More"})
		},
		"beacons": func(heart string) *Tour {
			return NewBeacons(Step{Target: "target", Title: heart + " Folders", Text: "Here. " + heart})
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, w := range []int{70, 40, 26} {
				widthtest.Check(t, w, 16, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
					st := DefaultStyles(style.Default().Scope)
					st.Open, st.Close, st.Move = style.Transition{}, style.Transition{}, style.Transition{}
					st.CountSep, st.Bullet = " "+heart+" ", heart
					st.Skip, st.Later, st.Seen = heart+" skip", "later "+heart, heart+" seen"
					st.Back, st.Next, st.Done = heart+" back", heart+" next", heart+" done"
					tour := set(heart).SetID("t").Styles(st)
					tour.Start()
					tour.Go(0)
					tour.moved = tour.moved.Add(-wait) // the light waits no longer
					return func() bloom.Child {
						return tour.Attach(bloom.Column(bloom.Fixed(3, bloom.Row(
							bloom.Auto(bloom.Box(lipgloss.NewStyle().Border(lipgloss.NormalBorder()), bloom.Text(heart+" pane")).ID("target")),
						))))
					}, nil
				})
			}
		})
	}
}

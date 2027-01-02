// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package terminal_test

import (
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/internal/widthtest"
	"bloomfx.dev/petals/media/terminal"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// TestCellWidth checks that a row is as wide on screen as it is to the program, whose emulator
// can measure emoji in another way than the terminal does.
func TestCellWidth(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		method   ansi.Method
		in, want string
	}{
		"narrower":   {ansi.WcWidth, "❤️|", "❤️ |"},
		"wider":      {ansi.WcWidth, "👨‍👩‍👧|", "👨|"},
		"toned":      {ansi.WcWidth, "👍🏽|", "👍|"},
		"cut to one": {ansi.WcWidth, "🏳️‍🌈|", "🏳️ |"},
		"accent":     {ansi.WcWidth, "e\u0301|", "e\u0301|"},
		"flag":       {ansi.WcWidth, "🇳🇱|", "🇳🇱|"},
		"the same":   {ansi.GraphemeWidth, "❤️👨‍👩‍👧|", "❤️👨‍👩‍👧|"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newPage(t, screens()["nocolor"], 20, 4, nil)
			p.ui = bloom.New(bloom.WithTheme(screens()["nocolor"].theme), bloom.WithFocus(&p.focus), bloom.WithWidthMethod(tt.method))
			p.v.Look(terminal.Bordered)
			p.start()
			p.write("\x1b[?2027h" + tt.in + "\r\nend") // which has the emulator measure by grapheme clusters
			p.shows("end")
			for row := range strings.SplitSeq(ansi.Strip(p.view.Content), "\n") {
				if got := tt.method.StringWidth(row); got != p.w {
					t.Errorf("a row is %d wide, want %d: %q", got, p.w, row)
				}
			}
			if !p.has("│" + tt.want) {
				t.Errorf("the screen doesn't have %q:\n%s", tt.want, strings.Join(p.rows(), "\n"))
			}
		})
	}
}

// TestWidth checks the texts around the screen.
func TestWidth(t *testing.T) {
	t.Parallel()
	for _, w := range []int{40, 20} {
		widthtest.Check(t, w, 6, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
			v := terminal.New(nil, &fake{}).SetID("term").Look(terminal.Bordered).Title(heart + " title " + heart).Info(heart + " info")
			return func() bloom.Child { return v }, nil
		})
	}
}

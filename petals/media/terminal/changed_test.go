// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package terminal_test

import (
	"fmt"
	"math/rand/v2"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/media/terminal"
	tea "charm.land/bubbletea/v2"
)

// Only the rows that changed are drawn again, which must look as if all of them were.
func TestDrawsWhatChanged(t *testing.T) {
	t.Parallel()
	for name, s := range screens() {
		for _, look := range []terminal.Look{terminal.Plain, terminal.Bordered} {
			t.Run(fmt.Sprintf("%s %v", name, look), func(t *testing.T) {
				t.Parallel()
				p := newPage(t, s, 40, 12, nil)
				p.v.Look(look)
				p.start()
				rng := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // repeatable
				at := func() string { return fmt.Sprintf("\x1b[%d;%dH", 1+rng.IntN(10), 1+rng.IntN(36)) }
				does := []func() string{
					func() string { return at() + fmt.Sprintf("\x1b[3%dmtext 世\x1b[m", rng.IntN(8)) },
					func() string { return at() + "\x1b[K" },
					at, // only the cursor moves
					func() string { return "\r\nanother line\r\nand one more" },
					func() string { return fmt.Sprintf("\x1b[%d q", rng.IntN(7)) },
					func() string { return []string{"\x1b[?25l", "\x1b[?25h"}[rng.IntN(2)] },
					func() string { return []string{"\x1b[?1049h", "\x1b[?1049l"}[rng.IntN(2)] },
					func() string { return []string{"\x1b]11;#302010\a", "\x1b]111\a"}[rng.IntN(2)] },
					func() string { return []string{"\x1b[?5h", "\x1b[?5l"}[rng.IntN(2)] },
					func() string { return fmt.Sprintf("\x1b]9;4;%d;%d\a", rng.IntN(3), rng.IntN(100)) },
				}
				for step := range 80 {
					switch rng.IntN(8) {
					case 0:
						p.focus.Clear()
					case 1, 2:
						p.focus.Set(p.v.ID())
					case 3:
						p.v.Scroll(rng.IntN(9) - 4)
					}
					p.write(does[rng.IntN(len(does))]())
					fresh := bloom.New(bloom.WithTheme(s.theme), bloom.WithFocus(&p.focus))
					fresh.Update(tea.ColorProfileMsg{Profile: s.profile})
					fresh.Update(tea.WindowSizeMsg{Width: p.w, Height: p.h})
					want := fresh.View(p.v)
					if got := p.draw(); got != want.Content {
						t.Fatalf("step %d: drawn as\n%s\nwant\n%s", step, got, want.Content)
					}
					if a, b := p.view.Cursor, want.Cursor; (a == nil) != (b == nil) || a != nil && *a != *b {
						t.Fatalf("step %d: the cursor is %+v, want %+v", step, a, b)
					}
				}
			})
		}
	}
}

// A view whose cells don't change is still in sight, so its program doesn't have to wait.
func TestKeepsPaceWithoutChanges(t *testing.T) {
	t.Parallel()
	p := plain(t)
	p.write("still")
	p.shows("still")
	start := time.Now()
	for range 10 {
		p.write("") // which sets the title twice, and nothing else
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Errorf("20 frames took %v, as if nobody saw them", d)
	}
}

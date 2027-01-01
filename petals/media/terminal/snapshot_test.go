// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package terminal_test

import (
	"fmt"
	"testing"

	"bloomfx.dev/petals/media/terminal"
	tea "charm.land/bubbletea/v2"
	"getsteep.dev/steep/snapshot"
)

// work is what a shell shows after a few commands.
const work = "\x1b[32m$\x1b[m git status --short\r\n" +
	" \x1b[31mM\x1b[m petals/doc.go\r\n" +
	"\x1b[33m??\x1b[m petals/media/terminal/\r\n" +
	"\x1b[32m$\x1b[m go test ./...\r\n" +
	"\x1b[38;5;39mok\x1b[m      bloomfx.dev/bloom        1.204s\r\n" +
	"\x1b[1;38;2;255;120;60mFAIL\x1b[m    bloomfx.dev/bloom/anim   \x1b[7m0.311s\x1b[m\r\n" +
	"\x1b[4:3;58;5;1mwide: 你好\x1b[m\x1b[44m on blue \x1b[m\r\n" +
	"\x1b[32m$\x1b[m "

func (p *page) snapshot(t *testing.T) {
	t.Helper()
	snapshot.AssertEqual(t, p.draw(), snapshot.WithSpinners(true))
}

func TestSnapshots(t *testing.T) {
	t.Parallel()
	for name, s := range screens() {
		for _, size := range [][2]int{{100, 14}, {60, 12}, {24, 6}} {
			for _, look := range []terminal.Look{terminal.Plain, terminal.Bordered} {
				t.Run(fmt.Sprintf("%s/%dx%d/%d", name, size[0], size[1], look), func(t *testing.T) {
					t.Parallel()
					p := newPage(t, s, size[0], size[1], nil)
					p.v.Look(look).Info("bash")
					p.start()
					p.title("~/src/bloom")
					p.write(work)
					p.snapshot(t)
				})
			}
		}
	}
}

func TestVariantSnapshots(t *testing.T) {
	t.Parallel()
	for name, set := range map[string]func(p *page){
		"released": func(p *page) { p.press("ctrl+\\") },
		"blurred":  func(p *page) { p.focus.Clear() },
		"scrolled": func(p *page) {
			p.write(count(1, 40))
			p.press("shift+pgup")
			p.shows("↑")
		},
		"selected": func(p *page) { p.v.CopyOnSelect(false); p.drag(3, 2, 12, 4) },
		"block": func(p *page) {
			p.v.CopyOnSelect(false)
			from, to := left(3, 2), left(12, 5)
			from.Mod, to.Mod = tea.ModAlt, tea.ModAlt
			p.mouse(tea.MouseClickMsg(from), tea.MouseMotionMsg(to), tea.MouseReleaseMsg(to))
		},
		"done":    func(p *page) { p.session().end(terminal.Exit{}); p.shows("restart") },
		"failed":  func(p *page) { p.session().end(terminal.Exit{Code: 2}); p.shows("restart") },
		"broken":  func(p *page) { p.session().end(terminal.Exit{Code: 1, Err: errNot}); p.shows("restart") },
		"working": func(p *page) { p.write("\x1b]9;4;1;60\a") },
		"busy":    func(p *page) { p.write("\x1b]9;4;3\a") },
		"stopped": func(p *page) { p.write("\x1b]9;4;2;60\a") },
		"waiting": func(p *page) { p.write("\x1b]9;4;4;60\a") },
		"colors":  func(p *page) { p.write("\x1b]11;#002b36\a\x1b]10;#93a1a1\aown colors") },
		"reverse": func(p *page) { p.write("\x1b[?5hlight and dark change places") },
	} {
		for _, term := range []string{"truecolor", "16", "nocolor"} {
			for _, look := range []terminal.Look{terminal.Plain, terminal.Bordered} {
				t.Run(fmt.Sprintf("%s/%s/%d", name, term, look), func(t *testing.T) {
					t.Parallel()
					p := newPage(t, screens()[term], 60, 12, nil)
					p.v.Look(look)
					p.start()
					p.title("~/src/bloom")
					p.write(work)
					set(p)
					p.snapshot(t)
				})
			}
		}
	}
}

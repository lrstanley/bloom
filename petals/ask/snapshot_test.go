// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package ask

import (
	"errors"
	"strings"
	"testing"

	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	"getsteep.dev/steep/snapshot"
	"github.com/charmbracelet/colorprofile"
)

// The expected frames are steep snapshots in testdata. To write them again, run
// the tests with UPDATE_SNAPSHOTS=true.

// frames draws each kind of question and work while it's on the screen, and what's left
// of it, in theme t and look l.
func frames(t *testing.T, theme *style.Theme, l Look, w int) string {
	t.Helper()
	var out strings.Builder
	s := New().Output(&out).Theme(theme).Look(l)
	s.tty, s.colors, s.cols = true, colorprofile.TrueColor, w
	show := func(r *rig) {
		out.WriteString("== asks\n" + r.view() + "\n== leaves\n")
	}
	ask := func(r *rig, before, answer []string) {
		show(r.keys(before...))
		s.print(r.keys(answer...).p.left)
	}

	s.Title("Deploy")
	s.space(asked)
	r := newRig(t, s, newAsking(s.Text("Project").Default("tui-web").Help("Lowercase letters, digits and dashes."), s.st()), w, 20)
	ask(r, nil, []string{"enter"})
	r = newRig(t, s, newAsking(s.Text("Domain").Validate(long), s.st()), w, 20)
	ask(r, []string{"a", "enter"}, []string{"esc"})
	r = newRig(t, s, newAsking(s.Password("Token"), s.st()), w, 20)
	ask(r, []string{"a", "b"}, []string{"enter"})
	r = newRig(t, s, newAsking(s.Select("City", cities()...), s.st()), w, 20)
	ask(r, nil, []string{"enter"})
	r = newRig(t, s, newAsking(s.MultiSelect("Cities", cities()...).Default([]string{"fra"}), s.st()), w, 20)
	ask(r, []string{"down", "down"}, []string{"space", "enter"})
	r = newRig(t, s, newAsking(s.Confirm("Replace tui-web in production?"), s.st()), w, 20)
	ask(r, nil, []string{"y"})

	s.space(worked)
	j := testJob(s, nil, does("Install", nil), does("Build", nil), does("Push", nil))
	r = newRig(t, s, j, w, 20)
	j.now.Print("fetching lipgloss")
	show(r.send(newsMsg{j.now}))
	j.now.Warn("2 packages are deprecated")
	s.print(s.render(w, j.finish(nil)...))
	j.next(r.p)
	j.now.Print("compiling")
	s.print(r.send(ranMsg{errors.New("exit status 1")}).p.left)

	s.space(worked)
	j = testJob(s, feedback.NewProgress().Total(10), does("Upload", nil))
	r = newRig(t, s, j, w, 20)
	j.now.Add(4)
	show(r.send(newsMsg{j.now}))
	s.print(r.send(ranMsg{}).p.left)

	s.Line("Production", "https://tui-web.dev")
	s.End("Ready in 0.7s")
	return timeless(out.String())
}

func TestFrames(t *testing.T) {
	t.Parallel()

	for name, theme := range depths() {
		for _, l := range Looks() {
			for size, w := range map[string]int{"wide": 72, "narrow": 32} {
				if name != "16" && size == "narrow" {
					continue // only the colors differ
				}
				t.Run(name+"-"+l.String()+"-"+size, func(t *testing.T) {
					t.Parallel()
					snapshot.RequireEqual(t, frames(t, theme, l, w))
				})
			}
		}
	}
}

// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package diff

import (
	"fmt"
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	tea "charm.land/bubbletea/v2"
)

func TestNavigate(t *testing.T) {
	t.Parallel()
	p := newPage(terminals()["truecolor"], 60, 12, numbered(200, 20, 80, 140), numbered(9, 3))
	at := func(file, hunk int) {
		t.Helper()
		if got := p.v.Current(); got != (At{file, hunk}) {
			t.Fatalf("it's at %v, want %d and %d", got, file, hunk)
		}
	}
	at(0, 0)
	p.press("n")
	at(0, 1)
	p.has(t, "@@ -77,7 +77,7 @@", "now line 80")
	if m := last[MoveMsg](t, p); m.At != (At{0, 1}) || m.ID != p.v.ID() {
		t.Errorf("got %+v", m)
	}
	p.press("n", "n")
	at(1, 0)
	p.press("n") // around the end
	at(0, 0)
	p.press("N")
	at(1, 0)
	p.press("{")
	at(0, 0)
	p.press("}")
	at(1, 0)

	// Scrolling away takes the current hunk along.
	p.press("home")
	at(0, 0)
	p.press("pgdown", "pgdown")
	if p.v.Current() == (At{0, 0}) {
		t.Errorf("it's still at the first hunk, with this in sight:\n%s", strings.Join(p.rows(), "\n"))
	}
	p.press("end")
	at(1, 0)
	// But not while it's in sight.
	p.press("up")
	at(1, 0)
}

func TestSticky(t *testing.T) {
	t.Parallel()
	p := newPage(terminals()["truecolor"], 60, 8, numbered(50, 20, 40), numbered(9, 3))
	p.v.HideTitle(true)
	p.press("down", "down", "down", "down")
	if rows := p.rows(); !strings.Contains(rows[0], "n.txt") || !strings.Contains(rows[1], "@@ -17,7 +17,7 @@") {
		t.Errorf("the headers aren't at the top:\n%s", strings.Join(rows, "\n"))
	}
	p.v.Sticky(false)
	if rows := p.rows(); strings.Contains(strings.Join(rows[:2], ""), "@@") {
		t.Errorf("the headers are still there:\n%s", strings.Join(rows, "\n"))
	}
}

func TestFold(t *testing.T) {
	t.Parallel()
	p := newPage(terminals()["truecolor"], 80, 24, numbered(50, 20, 40), several()[1])
	p.press("enter")
	p.has(t, "▸ @@ -17,7", "▾ @@ -37,7", "+1 −1")
	p.hasNot(t, "now line 20")
	if !p.v.Folded(At{0, 0}) {
		t.Error("the hunk isn't folded")
	}
	// It stays folded if the hunks around it change.
	files := p.v.Files()
	files[0] = files[0].Revert(1)
	p.v.SetFiles(files...)
	p.hasNot(t, "now line 20", "@@ -37,7")
	p.click(t, "@@ -17,7")
	p.has(t, "now line 20")

	p.press("F")
	p.has(t, "▸ n.txt", "▾ server/new.go")
	p.hasNot(t, "@@ -17,7")
	if p.v.Current() != (At{0, -1}) {
		t.Errorf("it's at %v", p.v.Current())
	}
	p.press("n")
	if p.v.Current() != (At{1, 0}) {
		t.Errorf("the next hunk is %v", p.v.Current())
	}
	p.press("-")
	p.has(t, "▸ server/new.go")
	p.hasNot(t, "package server")
	p.press("+")
	p.has(t, "now line 20", "package server")

	// Going to a hunk opens its file.
	p.press("-")
	p.v.Go(At{1, 0})
	p.has(t, "package server")
}

func TestFoldAtTop(t *testing.T) {
	t.Parallel()
	p := newPage(terminals()["truecolor"], 60, 10, numbered(200, 20, 80), several()[0])
	p.v.Go(At{1, 1})
	p.press("down", "down", "down", "F")
	p.has(t, "▸ server/server.go")
	if row := p.v.row(p.v.rows()); row == 0 {
		t.Error("it scrolled to the start")
	}
}

func TestContext(t *testing.T) {
	t.Parallel()
	p := newPage(terminals()["truecolor"], 80, 70, numbered(60, 20, 40))
	p.has(t, "⋯ 16 unchanged lines", "⋯ 13 unchanged lines", "⋯ 17 unchanged lines")
	p.hasNot(t, "  line 1\n", "line 30")
	p.press("e")
	p.has(t, "▾ 16 unchanged lines", "  line 2\n", "line 30", "⋯ 17")
	p.press("e")
	p.hasNot(t, "line 30")
	p.press("E")
	p.has(t, "line 30", "line 60")
	p.press("E")
	p.click(t, "13 unchanged")
	p.has(t, "line 30")
	p.hasNot(t, "line 60")

	// The current hunk stays where it is as lines are shown above it.
	p.h = 16
	p.draw()
	p.v.Go(At{0, 1})
	_, y := p.find(t, "@@ -37,7")
	p.press("e")
	if _, now := p.find(t, "@@ -37,7"); now != y {
		t.Errorf("the hunk moved from row %d to %d", y, now)
	}

	// A patch doesn't have the other lines.
	f := numbered(60, 20, 40)
	files, err := Parse(f.Patch())
	if err != nil {
		t.Fatal(err)
	}
	p.v.SetFiles(files...)
	p.hasNot(t, "unchanged")
	p.v.Headers(false)
	p.has(t, "⋯ 13 unchanged lines")
	p.hasNot(t, "@@")
}

func TestSplit(t *testing.T) {
	t.Parallel()
	p := newPage(terminals()["truecolor"], 119, 40, server())
	if p.v.IsSplit() {
		t.Error("it's split in 119 columns")
	}
	p.w = 120
	p.draw()
	if !p.v.IsSplit() {
		t.Error("it isn't split in 120 columns")
	}
	// Lines that are a pair are in one row, and what's between them has nothing beside it.
	rows := p.rows()
	row := func(s string) string {
		i := slices.IndexFunc(rows, func(r string) bool { return strings.Contains(r, s) })
		if i < 0 {
			t.Fatalf("no %q in\n%s", s, strings.Join(rows, "\n"))
		}
		return rows[i]
	}
	if r := row("listening on"); !strings.Contains(r, "serving on") {
		t.Errorf("the pair isn't in one row: %q", r)
	}
	if r := row("defer cancel()"); strings.Contains(r, "-") {
		t.Errorf("an added line has one beside it: %q", r)
	}
	p.press("v")
	if p.v.IsSplit() {
		t.Error("v doesn't put it in one column")
	}
	p.press("v")
	if !p.v.IsSplit() {
		t.Error("v doesn't split it again")
	}
}

// Both sides scroll at once, however long their lines are.
func TestScrollBoth(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("0123456789", 20)
	for _, w := range []int{120, 121} {
		p := newPage(terminals()["truecolor"], w, 12, Compare("a", "a", "x\n", long+"\nend\n"))
		p.v.Mode(Split)
		p.draw()
		for range 80 {
			p.press("right")
		}
		p.mouse(tea.MouseWheelMsg{X: 10, Y: 5, Button: tea.MouseWheelRight})
		left, _ := p.ui.Frame().Viewport(p.v.sideID(before))
		right, _ := p.ui.Frame().Viewport(p.v.sideID(after))
		if left.Row != right.Row || left.Pos.X != right.Pos.X || right.Pos.X < 100 {
			t.Errorf("in %d columns, they're at %v and %v", w, left.Pos, right.Pos)
		}
	}
	p := newPage(terminals()["truecolor"], 130, 8, numbered(100, 20, 60, 61, 62))
	for _, x := range []int{10, 100} {
		p.mouse(tea.MouseWheelMsg{X: x, Y: 5, Button: tea.MouseWheelDown})
		left, _ := p.ui.Frame().Viewport(p.v.sideID(before))
		right, _ := p.ui.Frame().Viewport(p.v.sideID(after))
		if left.Row != right.Row || left.Row == 0 {
			t.Errorf("they're at %v and %v", left.Pos, right.Pos)
		}
	}
	// What's selected on one side doesn't scroll that side alone in a smaller window.
	p.press("home")
	p.drag(10, 6, 14, 7)
	p.h = 5
	p.draw()
	p.draw()
	left, _ := p.ui.Frame().Viewport(p.v.sideID(before))
	right, _ := p.ui.Frame().Viewport(p.v.sideID(after))
	if left.Row != right.Row || left.TotalRows != right.TotalRows {
		t.Errorf("they're at %v and %v after the window changed", left.Pos, right.Pos)
	}
}

func TestWrap(t *testing.T) {
	t.Parallel()
	const a = "one two three four five six seven eight nine ten\nend\n"
	p := newPage(terminals()["truecolor"], 60, 14, Compare("a", "a", a, "one two\nend\n"))
	p.v.Mode(Split).Wrap(true).HideTitle(true)
	rows := p.rows()
	i := slices.IndexFunc(rows, func(s string) bool { return strings.Contains(s, "end") })
	if i < 0 || strings.Count(rows[i], "end") != 2 {
		t.Errorf("the lines after one that wraps aren't beside each other:\n%s", strings.Join(rows, "\n"))
	}
	// The place in the text stays as it wraps.
	p = newPage(terminals()["truecolor"], 40, 10, numbered(300, 20, 100, 200))
	p.v.Go(At{0, 2})
	p.press("w")
	p.has(t, "now line 200")
	p.w = 24
	p.has(t, "now line 200")
}

// uneven returns a file with lines of many lengths, where some differ.
func uneven() File {
	r := rand.New(rand.NewPCG(1, 2))
	words := func(n int) string {
		var b strings.Builder
		for range n {
			b.WriteString(strings.Repeat("x", 1+r.IntN(12)) + " ")
		}
		return b.String()
	}
	var a, b strings.Builder
	for i := range 60 {
		s := fmt.Sprintf("same%d. %s\n", i, words(r.IntN(30)))
		a.WriteString(s)
		b.WriteString(s)
		if i%4 == 0 {
			for range r.IntN(3) {
				a.WriteString("removed " + words(r.IntN(40)) + "\n")
			}
			for range r.IntN(3) {
				b.WriteString("added " + words(r.IntN(40)) + "\n")
			}
		}
	}
	return Compare("a", "a", a.String(), b.String())
}

// Each step scrolls one row, and the lines on both sides stay level, however they wrap.
func TestEachRow(t *testing.T) {
	t.Parallel()
	same := regexp.MustCompile(`same\d+\.`)
	for name, files := range map[string][]File{"uneven": {uneven()}, "several": append(several(), uneven())} {
		for _, mode := range []Mode{Unified, Split} {
			for _, wrap := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%d/%v", name, mode, wrap), func(t *testing.T) {
					t.Parallel()
					p := newPage(terminals()["truecolor"], 90, 12, files...)
					p.v.Mode(mode).Wrap(wrap).Sticky(false).AllContext(true)
					p.draw()
					n := p.v.rows().rows
					if n < 60 {
						t.Fatalf("there are only %d rows", n)
					}
					check := func(want int) {
						t.Helper()
						tb := p.v.rows()
						row := p.v.row(tb)
						if row != want || tb.find(tb.place(row)) != row {
							t.Fatalf("it's at row %d of %d, want %d", row, n, want)
						}
						right, _ := p.ui.Frame().Viewport(p.v.sideID(after))
						if right.Row != want || right.TotalRows != n {
							t.Fatalf("the text is at row %d of %d, want %d of %d", right.Row, right.TotalRows, want, n)
						}
						if mode == Unified {
							return
						}
						left, _ := p.ui.Frame().Viewport(p.v.sideID(before))
						if left.Row != want || left.TotalRows != n {
							t.Fatalf("the text before is at row %d of %d, want %d of %d", left.Row, left.TotalRows, want, n)
						}
						for y, s := range p.rows() {
							a, b, ok := strings.Cut(s, "│")
							if ok && same.FindString(a) != same.FindString(b) {
								t.Fatalf("row %d of the screen isn't level at %d:\n%s", y, want, strings.Join(p.rows(), "\n"))
							}
						}
					}
					last := n - p.v.rows().size.H
					for row := range last {
						check(row)
						p.press("down")
					}
					for row := last; row > 0; row-- {
						check(row)
						p.press("up")
					}
					check(0)
				})
			}
		}
	}
}

// A double click takes a word that's broken across rows, and a triple click the whole line.
func TestSelectWrapped(t *testing.T) {
	t.Parallel()
	word := strings.Repeat("abcdefghij", 9)
	line := "one two " + word + " three four"
	for _, mode := range []Mode{Unified, Split} {
		p := newPage(terminals()["truecolor"], 100, 20, Compare("a", "a", "x\n", "x\n"+line+"\n"))
		p.v.Mode(mode).Wrap(true)
		x, y := p.find(t, "fghijabcde")
		at := tea.Mouse{X: x, Y: y, Button: tea.MouseLeft}
		for clicks, want := range []string{"", word, line} {
			p.ui.Update(tea.MouseClickMsg(at))
			p.ui.Update(tea.MouseReleaseMsg(at))
			p.draw()
			sel := p.v.rows().sel[after]
			if got := strings.TrimSuffix(p.v.rows().textIn(after, sel.From(), sel.To()), "\n"); got != want {
				t.Errorf("mode %d: %d clicks select %q, want %q", mode, clicks+1, got, want)
			}
		}
	}
}

// What's selected isn't taken for other lines when they go in one column.
func TestSelectSplit(t *testing.T) {
	t.Parallel()
	p := newPage(terminals()["truecolor"], 130, 20, Compare("a", "a", "one\ntwo\n", "one\nTWO\n"))
	x, y := p.find(t, "TWO")
	p.drag(x, y, x+3, y)
	if p.v.rows().sel[after].Empty() {
		t.Fatal("nothing is selected")
	}
	p.press("v")
	if sel := p.v.rows().sel[after]; !sel.Empty() {
		t.Errorf("%v is selected", sel)
	}
}

// The numbers take room from the text. What's selected stays in sight then, but not by
// scrolling only its side.
func TestNumbersWhileSelected(t *testing.T) {
	t.Parallel()
	p := newPage(terminals()["truecolor"], 72, 30, uneven())
	p.v.Mode(Split).Wrap(true).Numbers(false)
	for y := 29; y > 20; y-- {
		p.drag(3, y-1, 12, y)
		p.v.Numbers(true)
		p.draw()
		left, _ := p.ui.Frame().Viewport(p.v.sideID(before))
		right, _ := p.ui.Frame().Viewport(p.v.sideID(after))
		if left.Row != right.Row {
			t.Errorf("the sides are at rows %d and %d", left.Row, right.Row)
		}
		p.v.Numbers(false)
		p.press("down", "down")
	}
}

// A view can be measured in one column and drawn in two, which keeps what's selected.
func TestSelectMeasured(t *testing.T) {
	t.Parallel()
	v := New(server())
	r := bloom.New()
	draw := func() { r.Render(160, 30, bloom.Row(bloom.Auto(v), bloom.Fixed(80, nil))) }
	draw()
	v.rows().sel[after] = bloom.Range{Head: bloom.Pos{Line: 2}}
	draw()
	if v.rows().sel[after].Empty() {
		t.Error("nothing is selected anymore")
	}
}

// Hunks with the same lines are still told apart.
func TestSameHunks(t *testing.T) {
	t.Parallel()
	block := "{\n\ta\n\tb\n\tc\n\told\n\td\n\te\n\tf\n}\n"
	text := block + strings.Repeat("-\n", 9) + block
	p := newPage(terminals()["truecolor"], 80, 40, Compare("a", "a", text, strings.ReplaceAll(text, "old", "new")))
	p.v.Fold(At{0, 0}, true)
	if !p.v.Folded(At{0, 0}) || p.v.Folded(At{0, 1}) {
		t.Error("both are folded")
	}
	p.v.Go(At{0, 1}).SetFiles(p.v.Files()...)
	if p.v.Current() != (At{0, 1}) {
		t.Errorf("it's at %v", p.v.Current())
	}
}

// Where a side has no line, there's nothing to select, but a click still goes to the hunk.
func TestBlank(t *testing.T) {
	t.Parallel()
	for _, f := range []File{
		Compare("a", "a", "one\ntwo\n", "one\nmore\nand more\ntwo\n"),
		Compare("", "a", "", "more\nand more\n"), // without any line before
	} {
		p := newPage(terminals()["truecolor"], 130, 20, f, numbered(9, 3))
		p.v.Styles(Styles{Hatch: "/"})
		p.v.Go(At{1, 0})
		p.draw()
		_, y := p.find(t, "and more")
		if s := p.rows()[y]; !strings.Contains(s, "//////") {
			t.Errorf("there's no hatch in %q", s)
		}
		p.drag(20, y-1, 30, y)
		p.press("y")
		at := tea.Mouse{X: 20, Y: y, Button: tea.MouseLeft}
		p.mouse(tea.MouseClickMsg(at), tea.MouseReleaseMsg(at))
		if p.v.Current() != (At{0, 0}) {
			t.Errorf("a click goes to %v", p.v.Current())
		}
		if s := p.v.rows().sel[before]; p.v.rows().textIn(before, s.From(), s.To()) != "" {
			t.Errorf("%v is selected", s)
		}
	}
}

func TestActions(t *testing.T) {
	t.Parallel()
	p := newPage(terminals()["truecolor"], 90, 24, numbered(50, 20, 40))
	staged := map[At]bool{}
	stage := Stage()
	stage.Label = func(at At) string {
		if staged[at] {
			return "unstage"
		}
		return "stage"
	}
	revert := Revert()
	revert.When = func(at At) bool { return !staged[at] }
	p.v.Actions(stage, revert, Action{Key: key.New("app.open", "open", "o"), Files: true, Run: func(at At) tea.Cmd {
		staged[at] = true
		return nil
	}})
	p.v.Badge(func(at At) bloom.Child {
		if staged[at] {
			return feedback.NewBadge("staged").Tone(style.Success)
		}
		return nil
	})
	p.has(t, "stage  s  revert  r")
	p.press("s")
	if m := last[ActionMsg](t, p); m != (ActionMsg{ID: p.v.ID(), Action: "diff.stage", At: At{0, 0}}) {
		t.Errorf("got %+v", m)
	}
	staged[At{0, 0}] = true
	p.has(t, "staged", "unstage")
	p.got = nil
	p.press("r")
	if len(p.got) != 1 { // the key itself
		t.Errorf("a hunk without the action sent %v", p.got[1:])
	}
	// A click on the button of another hunk goes there too.
	_, y := p.find(t, "@@ -37,7")
	x := strings.Index(p.rows()[y], "revert")
	at := tea.Mouse{X: x + 1, Y: y, Button: tea.MouseLeft}
	p.mouse(tea.MouseClickMsg(at), tea.MouseReleaseMsg(at))
	if m := last[ActionMsg](t, p); m.Action != "diff.revert" || m.At != (At{0, 1}) || p.v.Current() != m.At {
		t.Errorf("got %+v, at %v", m, p.v.Current())
	}
	if p.v.Folded(At{0, 1}) {
		t.Error("the click folded the hunk too")
	}
	p.press("o")
	if !staged[At{0, 1}] {
		t.Error("the action's own function didn't run")
	}

	// The user's keys apply to the actions.
	km, err := key.NewMap(map[string][]string{"diff.stage": {"x"}})
	if err != nil {
		t.Fatal(err)
	}
	p.v.Rebind(km)
	p.has(t, "unstage  x")
	p.got = nil
	p.press("x")
	last[ActionMsg](t, p)
}

func TestCopy(t *testing.T) {
	t.Parallel()
	var copied string
	p := newPage(terminals()["truecolor"], 60, 30, server())
	p.v.OnCopy(func(s string) tea.Cmd { copied = s; return nil })
	p.press("y")
	f := server()
	if want := f.Patch(0); copied != want {
		t.Errorf("copied %q, want %q", copied, want)
	}
	p.press("Y")
	if want := f.Patch(); copied != want {
		t.Errorf("copied %q, want %q", copied, want)
	}

	// The lines are joined where they wrap, and the rows between hunks are left out.
	p.w, p.h = 50, 60
	p.v.Wrap(true)
	x, y := p.find(t, "// Run serves")
	_, to := p.find(t, "log.Printf")
	p.drag(x, y, x, to)
	p.press("y")
	const want = "// Run serves requests until the server is shut down, which can take a while.\nfunc (s *Server) Run() error {\n"
	if copied != want {
		t.Errorf("copied %q, want %q", copied, want)
	}
	x, y = p.find(t, "return s.http")
	_, to = p.find(t, "func five")
	p.drag(x, y, x-4, to)
	p.press("y")
	if want := "return s.http.ListenAndServe()\n}\n\n"; copied != want {
		t.Errorf("copied %q, want %q", copied, want)
	}
	p.press("esc")
	p.press("y")
	if !strings.HasPrefix(copied, "diff --git") {
		t.Errorf("without a selection, it copied %q", copied)
	}

	// Side by side, only one side is copied.
	p.w = 140
	p.v.Wrap(false)
	x, y = p.find(t, "log.Printf(\"listening")
	p.drag(x, y, x+10, y)
	x2, y2 := p.find(t, "log.Printf(\"serving")
	p.drag(x2, y2, x2+3, y2)
	p.press("y")
	if copied != "log" {
		t.Errorf("copied %q, want %q", copied, "log")
	}
}

func TestSetFiles(t *testing.T) {
	t.Parallel()
	p := newPage(terminals()["truecolor"], 80, 14, numbered(300, 20, 100, 200))
	p.v.Go(At{0, 1})
	p.draw()
	p.v.SetFiles(p.v.Files()[0].Revert(0))
	if got := p.v.Current(); got != (At{0, 0}) {
		t.Errorf("it's at %v, want the same hunk as before", got)
	}
	p.has(t, "now line 100")
	p.v.SetFiles(p.v.Files()[0].Revert(0))
	p.has(t, "now line 200")
	p.v.SetFiles()
	p.has(t, "No changes")
	p.press("n", "N", "}", "enter", "e", "y", "down", "v", "-", "+", "E", "w")
	p.v.Empty(bloom.Text("all clean"))
	p.has(t, "all clean")
	p.v.SetFiles(server())
	p.has(t, "@@")
}

// The user goes on with what's after a hunk that's gone, in sight.
func TestGone(t *testing.T) {
	t.Parallel()
	a, b, c := numbered(300, 20, 280), numbered(300, 100), numbered(60, 30, 50)
	a.New, b.New, c.New = "a", "b", "c"
	a.Old, b.Old, c.Old = "a", "b", "c"
	for name, tt := range map[string]struct {
		at, want At
		files    []File
	}{
		"same file":        {At{0, 0}, At{0, 0}, []File{a.Revert(0), b, c}},
		"next file":        {At{0, 1}, At{1, 0}, []File{a.Revert(1), b, c}},
		"file is gone":     {At{1, 0}, At{1, 0}, []File{a, c}},
		"last hunk":        {At{2, 1}, At{2, 0}, []File{a, b, c.Revert(1)}},
		"last file":        {At{2, 0}, At{1, 0}, []File{a, b}},
		"all":              {At{1, 0}, At{0, -1}, nil},
		"none, but others": {At{2, 0}, At{1, 0}, []File{b, c}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newPage(terminals()["truecolor"], 80, 14, a, b, c)
			p.v.Go(tt.at)
			p.draw()
			p.v.SetFiles(tt.files...)
			if got := p.v.Current(); got != tt.want {
				t.Errorf("it's at %v, want %v", got, tt.want)
			}
			if len(tt.files) > 0 {
				p.has(t, "▎▾ @@")
			}
		})
	}
}

func TestNotes(t *testing.T) {
	t.Parallel()
	p := newPage(terminals()["truecolor"], 80, 60, append(several(), Compare("", "empty", "", ""), Compare("same", "same", "a", "a"))...)
	p.has(t, "created", "docs/setup.md → docs/install.md", "renamed without other changes", "deleted",
		"binary file", "mode changed from 100644 to 100755", "empty file", "no changes", "no newline at the end")
	for range 20 {
		p.press("n")
	}
}

func TestCarriageReturns(t *testing.T) {
	t.Parallel()
	p := newPage(terminals()["truecolor"], 60, 14, Compare("a", "a", "one\r\ntwo\r\n", "one\r\n2\r\n"))
	p.hasNot(t, "^M")
	p.v.SetFiles(Compare("a", "a", "one\ntwo\n", "one\ntwo\r\n"))
	p.has(t, "two^M")
}

// Nothing in a file or its name reaches the terminal as it is.
func TestUnsafe(t *testing.T) {
	t.Parallel()
	f := Compare("a\x1b[2Jb", "a\x1b[2Jb", "x\n", "\x1b[31mred\nf\x1b() {\n")
	f.Hunks[0].Section = "\x1b[2Jsection"
	p := newPage(terminals()["truecolor"], 60, 14, f, f)
	if s := p.draw(); strings.Contains(s, "\x1b[2J") || strings.Contains(s, "\x1b[31mred") {
		t.Errorf("the screen has %q", s)
	}
}

func TestWhole(t *testing.T) {
	t.Parallel()
	p := newPage(terminals()["truecolor"], 80, 30, server(), several()[1])
	want := p.draw()
	p.v.Highlighter(whole)
	if p.draw() == want {
		t.Fatal("it has colors before the text was read")
	}
	p.run(p.v.Init())
	if got := p.draw(); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if p.v.unread || p.v.reading != nil {
		t.Error("it isn't done")
	}
	// New files are read after the next message.
	p.v.SetFiles(server())
	p.take(tea.FocusMsg{})
	if p.v.unread {
		t.Error("the new file isn't read")
	}
}

func TestHandleKey(t *testing.T) {
	t.Parallel()
	v := New(numbered(50, 20, 40))
	r := bloom.New()
	r.Render(60, 12, v)
	if _, used := v.HandleKey(tea.KeyPressMsg{Code: 'n', Text: "n"}); !used || v.Current().Hunk != 1 {
		t.Errorf("used is %v, at %v", used, v.Current())
	}
	v.Blur()
	if _, used := v.HandleKey(tea.KeyPressMsg{Code: 'n', Text: "n"}); used {
		t.Error("it took a key without focus")
	}
}

// Every size has to work, however small.
func TestSizes(t *testing.T) {
	t.Parallel()
	p := newPage(terminals()["truecolor"], 80, 20, several()...)
	p.v.Actions(Stage(), Revert())
	for _, m := range []Mode{Auto, Unified, Split} {
		for _, wrap := range []bool{false, true} {
			p.v.Mode(m).Wrap(wrap).Boxed(wrap)
			for _, p.w = range []int{1, 2, 5, 9, 20, 41, 130} {
				for _, p.h = range []int{1, 2, 3, 7, 40} {
					p.draw()
					p.press("n", "pgdown", "end", "home")
				}
			}
		}
	}
	if got := bloom.Measure(0, 0, p.v); got.W == 0 || got.H == 0 {
		t.Errorf("its own size is %v", got)
	}
}

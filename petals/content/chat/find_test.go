// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chat

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code"
	"bloomfx.dev/petals/content/diff"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// seek looks through everything that's still to be looked through.
func (a *app) seek() {
	a.now = a.now.Add(lostAfter) // what a key began isn't run here
	for cmd := a.m.probe(); cmd != nil; cmd = a.m.probe() {
		msg, _ := cmd().(foundMsg)
		a.m.took(msg)
	}
	a.rows()
}

func (a *app) find(q code.Query) {
	a.t.Helper()
	if err := a.m.Find(q); err != nil {
		a.t.Fatal(err)
	}
	a.seek()
}

// blinking has the current match blink, which nothing else does.
func (a *app) blinking() {
	a.m.StylesFunc(func(sc style.Scope) Styles {
		st := StylesFor(sc, a.m.look)
		st.Match, st.MatchCurrent = lipgloss.NewStyle(), lipgloss.NewStyle().Blink(true)
		return st
	})
}

// lit returns the rows that have some of the current match, and its text.
func (a *app) lit() (rows []int, text string) {
	c := canvas.Parse(a.ui.Render(a.w, a.h, a.m), ansi.GraphemeWidth)
	var out strings.Builder
	for y := range c.Height() {
		was := out.Len()
		for x := range c.Width() {
			if cell := c.CellAt(x, y); cell != nil && cell.Style.Attrs&uv.AttrBlink != 0 {
				out.WriteString(cell.Content)
			}
		}
		if out.Len() > was {
			rows = append(rows, y)
		}
	}
	return rows, out.String()
}

// told returns every text of a conversation that can be found, by line.
func told(msgs []Message) (out []string) {
	add := func(s string) { out = append(out, strings.Split(strings.TrimRight(ansi.Strip(s), "\n"), "\n")...) }
	for _, msg := range msgs {
		for _, p := range msg.Parts {
			switch p := p.(type) {
			case Text:
				add(string(p))
			case Reasoning:
				add(strings.ReplaceAll(p.Text, "**", ""))
			case Notice:
				add(p.Text)
			case Tool:
				add(p.Arg)
				for _, f := range p.Diff {
					for _, h := range f.Hunks {
						for _, l := range h.Lines {
							add(l.Text)
						}
					}
				}
				if len(p.Diff) == 0 || p.Status == Failed {
					add(p.Output)
				}
			case Image, Widget:
			}
		}
	}
	return out
}

// colorful is a conversation with what makes searching harder than looking for a word: colors in
// the middle of one, letters that change when they're in another case, and lines that wrap.
func colorful() []Message {
	return append(session(), Message{Role: Assistant, Parts: []Part{
		Reasoning{Text: "**Race** conditions are\nhard to find, and a **race** is one.", Took: time.Second},
		Tool{Kind: Run, Name: "Bash", Arg: "make -k check RACE=1", Output: "\x1b[31mra\x1b[1mce\x1b[m detected\r\nStra\u00dfe \u212aelvin race\n" + strings.Repeat("a long line with a race at its end that wraps in most of the terminals there are ", 9) + "race"},
		Tool{Kind: Edit, Name: "Edit", Arg: "race.go", Status: Failed, Output: "no race here", Diff: patched()},
		Text("There's a race-condition at the end of this long line, which wraps, so that the race has more than one row to be on."),
	}})
}

// TestFind checks that what's found is what a regular expression finds in the texts, and goes
// to each match, which has to be in sight and marked, in every look and whatever is folded.
func TestFind(t *testing.T) {
	t.Parallel()
	queries := []code.Query{
		{Text: "race"},
		{Text: "RACE"},
		{Text: "race", Word: true},
		{Text: "k"},
		{Text: "r[ae]ce?", Regexp: true},
		{Text: "^ok", Regexp: true},
		{Text: "server/server.go"},
		{Text: "shutdown"},
		{Text: "S", Case: true},
		{Text: "nowhere"},
	}
	for _, look := range Looks() {
		for _, size := range [][2]int{{34, 9}, {90, 24}} {
			for _, d := range []Detail{Brief, Preview} {
				t.Run(fmt.Sprintf("%v-%d-%v", look, size[0], d), func(t *testing.T) {
					t.Parallel()
					a := newApp(t, size[0], size[1])
					o := plainOptions()
					o.Tools, o.Diffs, o.Reasoning, o.Pin = d, d, Brief, true
					a.m.Look(look).SetOptions(o).SetMessages(colorful()...)
					a.blinking()
					a.rows()
					for _, q := range queries {
						re, _ := q.Compile()
						var want []string
						for _, line := range told(colorful()) {
							want = append(want, re.FindAllString(line, -1)...)
						}
						a.m.ScrollToTop()
						a.find(q)
						if _, n := a.m.Matches(); n != len(want) {
							t.Errorf("%+v: found %d, want %d", q, n, len(want))
							continue
						}
						for i := range want {
							if at, _ := a.m.Matches(); at != i+1 {
								t.Fatalf("%+v: it's at match %d, want %d", q, at, i+1)
							}
							rows, text := a.lit()
							text, cut := strings.CutSuffix(strings.ReplaceAll(text, " ", ""), "…") // a path that's too long
							if w := strings.ReplaceAll(want[i], " ", ""); len(rows) == 0 || text != w && (!cut || !strings.HasPrefix(w, text)) {
								t.Fatalf("%+v: match %d of %d is %q on rows %v, want %q:\n%s", q, i+1, len(want), text, rows, want[i], a.draw())
							}
							if !a.m.NextMatch() {
								t.Fatal("there's no next one")
							}
						}
						if len(want) > 1 {
							a.m.PrevMatch()
							if at, _ := a.m.Matches(); at != len(want) {
								t.Errorf("%+v: before the first is %d", q, at)
							}
						}
					}
				})
			}
		}
	}
}

// TestFindFolds checks that what was unfolded for a match is folded again once it's out of
// sight, and not before, and that what's in sight doesn't move for it.
func TestFindFolds(t *testing.T) {
	t.Parallel()
	a := newApp(t, 80, 12)
	o := plainOptions()
	o.Tools = Brief
	msgs := session()
	for range 3 {
		msgs = append(msgs, session()...)
	}
	a.m.SetOptions(o).SetMessages(msgs...)
	a.m.ScrollToTop()
	a.rows()
	height := func() (n int) {
		for u := range a.m.units {
			n += a.m.rows(u)
		}
		return n
	}
	before := height()
	a.find(code.Query{Text: "worker.go:12"}) // in the second call of a group
	a.has("server/worker.go:12", "▾ ✓ Read a file", "▾ ✓ Grep")
	if height() <= before {
		t.Error("nothing was unfolded")
	}
	a.m.NextMatch()
	a.rows()
	e := a.m.entries[2]
	if first, _ := e.group(1); a.m.unfolded(e.parts[first]) || e.parts[2].fold != unset {
		t.Error("the one before is still unfolded")
	}
	a.m.CloseFind()
	a.has("worker.go:12") // it stays while it's in sight
	a.rows()
	if got := height(); got <= before {
		t.Error("what's in sight was folded")
	}
}

// TestFindHidden checks that what the options hide isn't found, and is once they don't.
func TestFindHidden(t *testing.T) {
	t.Parallel()
	a := newApp(t, 80, 20)
	a.m.SetMessages(session()...)
	total := func() int {
		a.seek()
		_, n := a.m.Matches()
		return n
	}
	a.find(code.Query{Text: "TestShutdown"})
	all := total()
	o := plainOptions()
	o.Tools = Hidden
	a.m.SetOptions(o)
	eq(t, "without tools", total(), 1)
	a.m.SetOptions(plainOptions())
	eq(t, "with them", total(), all)
	a.m.Entry(1).Remove()
	eq(t, "without the question", total(), all-1)
	a.m.Clear()
	eq(t, "without messages", total(), 0)
	if a.m.NextMatch() {
		t.Error("there's a next one")
	}
}

// TestFindWritten checks the matches in what's written while a search goes on, and that the
// view doesn't follow that.
func TestFindWritten(t *testing.T) {
	t.Parallel()
	a := newApp(t, 80, 12)
	a.m.SetMessages(session()...)
	a.rows()
	a.find(code.Query{Text: "60 runs"})
	a.m.OpenFind()
	a.seek()
	row := a.at("60 runs").Y
	total := func(what string, want int) {
		t.Helper()
		a.seek()
		at, n := a.m.Matches()
		eq(t, what, n, want)
		eq(t, what+", the current one", at, 1)
		eq(t, what+", where it is", a.at("60 runs").Y, row)
	}
	total("at first", 1)
	e := a.m.Start(Message{Role: Assistant})
	e.Write("After 60 ru")
	total("in the middle of it", 1)
	e.Write("ns, all is well. 60 runs")
	total("once it's written", 3)
	c := e.Call(Tool{Kind: Run, Name: "Bash", Arg: "echo 60 runs", Status: Running})
	total("with a call", 4)
	c.Write("60 runs\n60 runs\n")
	total("with what came back", 6)
	c.Set(func(t *Tool) { t.Output = "nothing" })
	total("once that's replaced", 4)
	e.Done()
	total("once it's done", 4)
}

// TestFindNarrows types a query a letter at a time, and checks that it finds as much as one
// that's looked for at once.
func TestFindNarrows(t *testing.T) {
	t.Parallel()
	a, b := newApp(t, 80, 20), newApp(t, 80, 20)
	a.m.SetMessages(colorful()...)
	b.m.SetMessages(colorful()...)
	a.rows()
	b.rows()
	a.press("/")
	for _, text := range []string{"s", "se", "ser", "serv", "server", "serve", "servers", "", "R", "Ra", "Rac"} {
		a.find(code.Query{Text: text})
		b.m.Find(code.Query{})
		b.find(code.Query{Text: text})
		_, got := a.m.Matches()
		_, want := b.m.Matches()
		eq(t, text, got, want)
	}
}

// TestFindBar uses the bar with the keys and the mouse.
func TestFindBar(t *testing.T) {
	t.Parallel()
	a := newApp(t, 80, 14)
	a.m.SetMessages(session()...)
	before := a.rows()
	a.press("/")
	after := a.rows()
	for y := range 13 {
		if before[y] != after[y] {
			t.Errorf("row %d moved as the bar opened:\n%s\nbefore:\n%s", y, strings.Join(after, "\n"), strings.Join(before, "\n"))
			break
		}
	}
	if !a.m.FindOpen() || !a.m.Finding() {
		t.Error("it isn't open")
	}
	a.press("esc")
	a.m.ScrollToTop()
	a.press("/", "t", "e", "s", "t", "s")
	a.seek()
	_, n := a.m.Matches()
	a.has("/ tests", fmt.Sprintf("1 of %d", n))
	a.press("down")
	a.has(fmt.Sprintf("2 of %d", n))
	a.press("enter")
	if a.m.Finding() || !a.m.FindOpen() {
		t.Error("enter doesn't give the keys back")
	}
	a.press("n", "N", "N", "N")
	a.has(fmt.Sprintf("%d of %d", n, n))
	a.click("Aa")
	a.seek()
	a.has("no matches")
	a.press("esc")
	if a.m.FindOpen() {
		t.Error("it's still open")
	}
	a.hasNot("no matches")
	a.press("/")
	a.send(tea.PasteMsg{Content: "nowhere to be found"})
	a.seek()
	a.has("nowhere to be found", "no matches")
	a.press("esc")

	if err := a.m.Find(code.Query{Text: "(", Regexp: true}); err == nil {
		t.Error("that's not a regular expression")
	}
	if a.m.NextMatch() {
		t.Error("it found something")
	}
	a.m.ScrollToEnd()
	a.press("/", "esc")
	if !a.m.AtEnd() {
		t.Error("it's not at the end anymore")
	}
}

// bold is a [Prose] that isn't a [Finder].
type bold struct{ Prose }

func TestFindProse(t *testing.T) {
	t.Parallel()
	a := newApp(t, 60, 8)
	a.m.Format(func(Role) Prose { return bold{newPlain()} })
	a.m.SetMessages(append(session(), session()...)...)
	a.m.ScrollToTop()
	a.rows()
	a.find(code.Query{Text: "It's fixed"})
	_, n := a.m.Matches()
	eq(t, "how many there are", n, 2)
	a.has("It's fixed")
}

// TestFindLong looks through a long conversation while it's added to, as a program does.
func TestFindLong(t *testing.T) {
	t.Parallel()
	a := newApp(t, 100, 30)
	rows := 300_000
	if testing.Short() {
		rows = 30_000
	}
	msgs := long(rows)
	a.m.SetMessages(msgs...)
	a.m.now = time.Now
	a.rows()
	if err := a.m.Find(code.Query{Text: "canceled before"}); err != nil {
		t.Fatal(err)
	}
	e := a.m.Start(Message{Role: Assistant})
	batches := 0
	for cmd := a.m.probe(); cmd != nil; cmd = a.m.probe() {
		out := make(chan tea.Msg)
		go func() { out <- cmd() }()
		if a.m.find.left > 0 {
			e.Write("It's canceled before. ")
		}
		a.rows()
		msg, _ := (<-out).(foundMsg)
		a.m.took(msg)
		batches++
	}
	_, n := a.m.Matches()
	eq(t, "how many there are", n, len(msgs)/2*6+strings.Count(e.Text(), "canceled before"))
	if batches < 2 && !testing.Short() {
		t.Errorf("it took %d batches", batches)
	}
}

// TestFindCleared checks that a search goes on in what the messages were replaced with, and that
// the match it was at is gone with them.
func TestFindCleared(t *testing.T) {
	t.Parallel()
	long := slices.Concat(session(), session(), session())
	for what, next := range map[string][]Message{"nothing": nil, "less": session()[:1], "as much": long} {
		for _, bar := range []bool{false, true} {
			a := newApp(t, 80, 12)
			a.m.SetMessages(long...)
			a.rows()
			a.find(code.Query{Text: "e"})
			if bar {
				a.m.OpenFind()
				a.seek()
			}
			a.m.PrevMatch() // the last one
			a.rows()
			a.m.SetMessages(next...)
			if at, _ := a.m.Matches(); at != 0 {
				t.Errorf("%s: it's at match %d before anything was found", what, at)
			}
			a.seek()
			_, total := a.m.Matches()
			if got := a.m.NextMatch(); got != (total > 0) || got != (len(next) > 0) {
				t.Errorf("%s: there's a next match: %v, of %d", what, got, total)
			}
			a.rows()
		}
	}
}

// TestFindLater finds what comes in after there was nothing to look through yet.
func TestFindLater(t *testing.T) {
	t.Parallel()
	a := newApp(t, 80, 12)
	a.m.SetMessages(session()[0])
	a.rows()
	a.find(code.Query{Text: "race"})
	c := a.m.Start(Message{Role: Assistant}).Call(Tool{Status: Running})
	a.seek()
	for i := range 3 {
		c.Write("a race\n")
		a.seek()
		_, n := a.m.Matches()
		eq(t, "how many there are", n, i+1)
	}
}

// TestFindAdded checks what's found after a part was added to an earlier message, once all was
// looked through and while it still is.
func TestFindAdded(t *testing.T) {
	t.Parallel()
	for _, during := range []bool{false, true} {
		a := newApp(t, 80, 12)
		a.m.SetMessages(slices.Concat(session(), session())...)
		a.rows()
		q := code.Query{Text: "race"}
		a.find(q)
		_, had := a.m.Matches()
		a.m.PrevMatch()
		var late tea.Msg
		if during { // one part is being looked through, and one still has to be
			c := a.m.Entry(a.m.Len() - 1).Call(Tool{Output: "a race\n", Status: Running})
			late = a.m.probe()()
			c.Write("another race\n")
			had += 2
		}
		at := a.m.find.at
		a.m.Entry(2).Add(Text("two races: a race"))
		if during {
			msg, _ := late.(foundMsg)
			a.m.took(msg)
		}
		a.seek()
		_, n := a.m.Matches()
		eq(t, "how many there are", n, had+2)
		if a.m.find.at != at {
			t.Error("it's at another match")
		}
		for u, n := range a.m.find.hits.rows {
			if p := a.m.units[u].of(); n > 0 && p == nil {
				t.Errorf("unit %d has %d matches, and nothing in it", u, n)
			}
		}
	}
}

// TestFindNewlines checks that a line of a diff is looked through as it's shown, whether all of
// the file ends its lines in "\r\n" or only some of it.
func TestFindNewlines(t *testing.T) {
	t.Parallel()
	for after, want := range map[string]int{"a race\r\n": 1, "a race\r\nmore\n": 0} {
		a := newApp(t, 80, 12)
		f := diff.Compare("a", "a", "", after)
		a.m.SetMessages(Message{Role: Assistant, Parts: []Part{Tool{Kind: Edit, Name: "Edit", Diff: []diff.File{f}}}})
		a.rows()
		a.find(code.Query{Text: "race$", Regexp: true})
		_, n := a.m.Matches()
		eq(t, "how many there are", n, want)
	}
}

// TestFindFrom begins in the middle of a long output with more matches above, and goes to the
// first of those in sight.
func TestFindFrom(t *testing.T) {
	t.Parallel()
	a := newApp(t, 80, 12)
	a.m.SetMessages(Message{Role: Assistant, Parts: []Part{Tool{Name: "Get", Output: lines("line", 400)}}})
	a.m.ToggleAll()
	a.rows()
	a.m.goTo(place{1, 201})
	a.has("line 201")
	a.find(code.Query{Text: "line"})
	at, n := a.m.Matches()
	eq(t, "how many there are", n, 400)
	eq(t, "which one it's at", at, 201)

	// The first one is above, and what has the next one is looked through only later.
	a.m.SetMessages(Message{Role: Assistant, Parts: []Part{
		Tool{Name: "Get", Output: "needle\n" + lines("line", firstBatch/5)}, Text("and a needle"),
	}})
	a.rows()
	a.m.goTo(place{1, 20})
	a.find(code.Query{Text: "needle"})
	at, n = a.m.Matches()
	eq(t, "how many there are", n, 2)
	eq(t, "which one it's at", at, 2)
}

// TestFindPreview goes to the match in a preview that's in sight, and not to one that the preview
// leaves out or to one after it.
func TestFindPreview(t *testing.T) {
	t.Parallel()
	for from, want := range map[End]int{Head: 1, Tail: 31} { //nolint:exhaustive // The other is one of them.
		a := newApp(t, 80, 12)
		o := plainOptions()
		o.Lines, o.From = 12, from
		out := strings.Split(lines("line", 80), "\n")
		at := 4
		if from == Tail {
			at = 74
		}
		out[at] = "a needle"
		for i := 20; i < 50; i++ {
			out[i] = "a needle"
		}
		a.m.SetOptions(o).SetMessages(Message{Role: Assistant, Parts: []Part{Tool{Name: "Get", Output: strings.Join(out, "\n")}, Text("a needle\n" + lines("more", 30))}})
		a.rows()
		a.m.goTo(place{1, 2})
		a.has("a needle")
		a.find(code.Query{Text: "needle"})
		got, n := a.m.Matches()
		eq(t, "how many there are", n, 32)
		eq(t, "which one it's at", got, want)
	}
}

// TestEndless lays out the conversation where there's no end to the room.
func TestEndless(t *testing.T) {
	t.Parallel()
	a := newApp(t, 60, 12)
	a.m.SetMessages(session()...)
	n := 0
	for u := range a.m.units {
		a.rows()
		n += a.m.rows(u)
	}
	for _, page := range []bloom.Child{a.m, bloom.Box(lipgloss.NewStyle().Padding(1), a.m)} {
		a.ui.Render(60, 0, page)
		if got := a.m.laid.h; got > n+20 {
			t.Errorf("it took %d rows, for %d", got, n)
		}
	}
}

// TestFindSides goes to the first match in sight of a diff that has both texts side by side. They
// share their rows, so a match can be over one that comes before it.
func TestFindSides(t *testing.T) {
	t.Parallel()
	old := strings.Split(strings.TrimRight(lines("old", 20), "\n"), "\n")
	old[12] = "a needle"
	f := diff.Compare("a", "a", strings.Join(old, "\n"), "one needle\n"+lines("new", 19))
	for _, w := range []int{100, 160} {
		a := newApp(t, w, 12)
		a.m.SetMessages(Message{Role: Assistant, Parts: []Part{Tool{Kind: Edit, Name: "Edit", Diff: []diff.File{f}}, Text("a needle\n" + lines("more", 30))}})
		a.rows()
		a.m.goTo(place{1, 8})
		a.has("a needle")
		a.find(code.Query{Text: "needle"})
		at, n := a.m.Matches()
		eq(t, "how many there are", n, 3)
		eq(t, "which one it's at", at, 1)
	}
}

// TestFindGrows goes to a match that's in sight since the part at the top got shorter. Once that's
// longer again, the match stays there.
func TestFindGrows(t *testing.T) {
	t.Parallel()
	a := newApp(t, 80, 12)
	o := plainOptions()
	o.Pin = false
	a.m.SetOptions(o).SetMessages(Message{Role: Assistant, Parts: []Part{Tool{Name: "Get", Output: lines("line", 40)}, Text(lines("more", 60))}})
	c := &Call{e: a.m.Entry(0), p: a.m.Entry(0).parts[0]}
	a.m.ToggleAll()
	a.rows()
	a.m.goTo(place{1, 30})
	a.rows()
	c.Set(func(t *Tool) { t.Output = "one\ntwo\na needle" })
	a.has("needle")
	a.find(code.Query{Text: "needle"})
	a.has("needle")
	c.Write("\n" + lines("line", 40))
	a.has("needle")
}

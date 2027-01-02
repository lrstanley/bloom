// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chat

import (
	"encoding/json"
	"fmt"
	"image"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/code"
	"bloomfx.dev/petals/content/code/lang"
	"bloomfx.dev/petals/content/code/syntax"
	"bloomfx.dev/petals/content/diff"
	"bloomfx.dev/petals/media/picture"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// TestFollow checks that the end stays in sight as more comes in, but not once the user
// scrolled up, and that nothing moves then.
func TestFollow(t *testing.T) {
	t.Parallel()
	a := newApp(t, 50, 10)
	a.m.SetMessages(session()...)
	a.rows()
	e := a.m.Start(Message{Role: Assistant, Name: "claude"})
	for i := range 30 {
		e.Write(fmt.Sprintf("line %d\n", i))
		a.rows()
	}
	a.has("line 29", "Working")
	a.hasNot("latest")

	a.press("up", "up", "up")
	a.has("▼ latest")
	was := a.rows()
	for i := range 30 {
		e.Write(fmt.Sprintf("more %d\n", i))
	}
	a.m.Add(Message{Role: System, Parts: []Part{Text("by the way")}})
	a.has("▼ 1 new")
	now := a.rows()
	if !slices.Equal(was[:len(was)-1], now[:len(now)-1]) {
		t.Errorf("it moved, from:\n%s\nto:\n%s", strings.Join(was, "\n"), strings.Join(now, "\n"))
	}
	eq(t, "AtEnd", a.m.AtEnd(), false)
	a.click("▼ 1 new")
	a.has("by the way")
	eq(t, "AtEnd", a.m.AtEnd(), true)

	a.press("home")
	a.has("system 12:41")
	a.m.Add(Message{Role: User, Parts: []Part{Text("what now?")}})
	a.has("what now?") // since the user will want to see the answer
}

// TestAnchor checks that what's at the top stays there while what's above it turns out to be
// taller than was thought.
func TestAnchor(t *testing.T) {
	t.Parallel()
	a := newApp(t, 40, 12)
	a.m.SetMessages(long(40_000)...)
	a.rows()
	a.m.ScrollTo(100)
	top := a.rows()
	for range 200 {
		a.m.Scroll(-3)
		a.rows()
	}
	for range 200 {
		a.m.Scroll(3)
		a.rows()
	}
	if got := a.rows(); !slices.Equal(got, top) {
		t.Errorf("there and back again, from:\n%s\nto:\n%s", strings.Join(top, "\n"), strings.Join(got, "\n"))
	}
	a.w = 70
	a.has("Question 50")
	a.w = 40
	if got := a.rows(); !slices.Equal(got, top) {
		t.Errorf("wider and back again, from:\n%s\nto:\n%s", strings.Join(top, "\n"), strings.Join(got, "\n"))
	}
}

// TestLazy checks that only what's in sight is worked out.
func TestLazy(t *testing.T) {
	t.Parallel()
	a := newApp(t, 80, 20)
	made := 0
	a.m.Format(func(Role) Prose { made++; return newPlain() }).SetMessages(long(200_000)...)
	a.rows()
	if made > 10 {
		t.Errorf("%d texts were made to show the end", made)
	}
	made = 0
	a.m.ScrollToTop()
	a.rows()
	if made > 10 {
		t.Errorf("%d texts were made to show the start", made)
	}
	for range 2000 {
		a.m.Scroll(5)
		a.rows()
	}
	if n := len(a.m.kept); n > 2*keepViews+20 {
		t.Errorf("%d views are kept", n)
	}
}

// TestToggle unfolds and folds with the keys and the pointer.
func TestToggle(t *testing.T) {
	t.Parallel()
	a := newApp(t, 80, 24)
	a.m.SetMessages(session()[2])
	a.m.ScrollToTop()
	a.rows()
	a.hasNot("TestShutdown 2\n", "it's likely a race")
	a.click("Thought for")
	a.has("it's likely a race")
	a.click("Thought for")
	a.hasNot("it's likely a race")

	a.click("20 earlier lines")
	a.has("FAIL: TestShutdown 1\n")
	a.hasNot("earlier lines")
	a.click("go test -race")
	a.hasNot("FAIL: TestShutdown")
	a.has("3 failed", "▸ ✗ Bash")
	a.click("go test -race")
	a.has("FAIL: TestShutdown 1\n")
	a.click("go test -race")

	a.click("Read a file, searched once")
	a.has("▾ ✓ Read a file", "▸ ✓ Read server/server.go", "▸ ✓ Grep s.cancel")
	a.click("Grep")
	a.has("server/worker.go:12")
	a.click("✓ Read a file, searched once")
	a.hasNot("Grep", "worker.go")

	// The keys get to the same.
	a.m.ScrollToTop()
	a.press("]", "enter")
	a.has("it's likely a race")
	a.press("enter", "]", "enter")
	a.hasNot("it's likely a race")
	a.has("Read server/server.go")
	a.press("enter") // the first call is on the same stop as its group
	a.has("38 package server")
	a.press("enter")
	a.hasNot("38 package server", "Grep")

	a.press("e")
	eq(t, "Expanded", a.m.Expanded(), true)
	a.m.ScrollToTop()
	a.has("it's likely a race", "38 package server")
	a.press("e")
	a.m.ScrollToTop()
	a.hasNot("it's likely a race", "38 package server")
}

// TestDetail checks what shows of a call for each option.
func TestDetail(t *testing.T) {
	t.Parallel()
	for d, want := range map[Detail]struct{ has, not []string }{
		Hidden:  {nil, []string{"Bash", "FAIL", "Read", "Edit", "+ "}},
		Brief:   {[]string{"Bash go test", "3 failed"}, []string{"FAIL: "}},
		Preview: {[]string{"Bash go test", "20 earlier lines", "TestShutdown 30"}, []string{"TestShutdown 20\n"}},
		Full:    {[]string{"Bash go test", "TestShutdown 1\n", "TestShutdown 30"}, []string{"earlier"}},
	} {
		t.Run(d.String(), func(t *testing.T) {
			t.Parallel()
			a := newApp(t, 80, 200)
			o := plainOptions()
			o.Tools = d
			a.m.SetOptions(o).SetMessages(session()...)
			a.has(want.has...)
			a.hasNot(want.not...)
			a.has("It's fixed")
		})
	}
	t.Run("kinds", func(t *testing.T) {
		t.Parallel()
		a := newApp(t, 80, 200)
		o := plainOptions()
		o.ToolsBy = map[Kind]Detail{Run: Hidden, Edit: Brief} //nolint:exhaustive // The others are as Tools says.
		o.Diffs = Hidden
		a.m.SetOptions(o).SetMessages(session()...)
		a.has("Edit server/server.go", "+3 −1", "Read a file")
		a.hasNot("Bash", "s.workers.Wait()")
	})
	t.Run("lines", func(t *testing.T) {
		t.Parallel()
		a := newApp(t, 80, 200)
		o := plainOptions()
		o.Lines, o.From, o.CommandLines = 3, Head, 1
		a.m.SetOptions(o).SetMessages(session()...)
		a.has("TestShutdown 3\n", "27 more lines", "Bash for i in 1 2 3; do …", "2 more lines")
		a.hasNot("TestShutdown 4\n", "TestShutdown 30")
	})
	t.Run("waiting", func(t *testing.T) { // the user has to see what they're asked
		t.Parallel()
		a := newApp(t, 80, 20)
		o := plainOptions()
		o.Tools = Hidden
		a.m.SetOptions(o)
		c := a.m.Start(Message{Role: Assistant}).Call(Tool{Kind: Run, Name: "Bash", Arg: "rm -rf build", Status: Waiting})
		a.has("? Bash rm -rf build", "waiting")
		c.Set(func(t *Tool) { t.Status = Running })
		a.hasNot("Bash")
	})
}

// TestGroup checks which calls are put together.
func TestGroup(t *testing.T) {
	t.Parallel()
	call := func(k Kind, s Status) Tool { return Tool{Kind: k, Name: k.String(), Arg: "x", Status: s} }
	a := newApp(t, 80, 30)
	e := a.m.Start(Message{Role: Assistant})
	first := e.Call(call(Read, Running))
	a.has("● read x")
	e.Call(call(Read, Done))
	a.hasNot("Read 2 files") // the first one still runs
	first.Done("")
	a.has("Read 2 files x +1")
	e.Call(call(Search, Done))
	e.Call(call(Search, Done))
	a.has("Read 2 files, searched 2 times")
	e.Call(call(Run, Done))
	e.Call(call(Read, Done))
	a.has("Read 2 files, searched 2 times", "✓ run x", "✓ read x")

	o := plainOptions()
	o.Group = Together
	a.m.SetOptions(o)
	a.has("Read 3 files, searched 2 times, ran a command")
	o.Group = Apart
	a.m.SetOptions(o)
	eq(t, "calls apart", strings.Count(a.draw(), "✓"), 6)
	o.Group = Lookups
	a.m.SetOptions(o)
	first.Set(func(t *Tool) { t.Status = Failed })
	a.has("✗ Read 2 files")
}

// TestStream writes a message with everything in it, and checks that it looks the same as
// one that was there from the start.
func TestStream(t *testing.T) {
	t.Parallel()
	for _, e := range []Effects{Still, Calm, Lively} {
		t.Run(e.String(), func(t *testing.T) {
			t.Parallel()
			a, b := newApp(t, 70, 60), newApp(t, 70, 60)
			o := plainOptions()
			o.Effects = e
			a.m.SetOptions(o)
			b.m.SetOptions(o)
			a.rows()
			msg := session()[2]
			at := a.m.Start(Message{Role: msg.Role, Name: msg.Name, Time: msg.Time})
			frame := func() {
				a.now = a.now.Add(40 * time.Millisecond)
				a.send(nil)
				a.m.ticked()
			}
			for _, p := range msg.Parts {
				switch p := p.(type) {
				case Text:
					for _, w := range strings.SplitAfter(string(p), " ") {
						at.Write(w)
						frame()
					}
				case Reasoning:
					at.Think(p.Text)
					a.now = a.now.Add(p.Took)
				case Tool:
					out, files, done, took := p.Output, p.Diff, p.Status, p.Took
					p.Output, p.Diff, p.Status, p.Took = "", nil, Running, 0
					c := at.Call(p)
					frame()
					for l := range strings.SplitAfterSeq(out, "\n") {
						c.Write(l)
						frame()
					}
					c.Set(func(t *Tool) { t.Status, t.Took, t.Diff = done, took, files })
				default:
					at.Add(p)
				}
				frame()
			}
			at.Done()
			for range 30 {
				frame()
			}
			eq(t, "what's left to move", a.m.Tick() == nil, true)
			b.m.SetMessages(msg)
			if got, want := a.draw(), b.draw(); got != want {
				t.Errorf("got:\n%s\nwant:\n%s", got, want)
			}
			got := at.Message()
			if r, ok := got.Parts[0].(Reasoning); ok {
				r.Took = msg.Parts[0].(Reasoning).Took
				got.Parts[0] = r
			}
			for i, p := range got.Parts {
				if c, ok := p.(Tool); ok {
					c.Started = time.Time{}
					got.Parts[i] = c
				}
			}
			if !reflect.DeepEqual(got, msg) {
				t.Errorf("Message() = %+v\nwant %+v", got, msg)
			}
		})
	}
}

// TestReveal checks that text comes in evenly, and at once without motion.
func TestReveal(t *testing.T) {
	t.Parallel()
	a := newApp(t, 70, 20)
	a.ui.SetTheme(style.New(truecolor()))
	o := plainOptions()
	o.Effects = Calm
	a.m.SetOptions(o)
	a.rows()
	e := a.m.Start(Message{Role: Assistant})
	e.Write(strings.Repeat("word ", 40))
	eq(t, "what shows at first", strings.Count(a.draw(), "word"), 0)
	shown := 0
	for i := 0; shown < 40; i++ {
		if i > 90 {
			t.Fatalf("only %d words show after %d frames", shown, i)
		}
		a.now = a.now.Add(textFrame)
		a.m.ticked()
		a.rows()
		n := strings.Count(a.draw(), "word")
		if n < shown {
			t.Fatalf("there are fewer words than before: %d after %d", n, shown)
		}
		shown = n
	}
	e.Write("more of it")
	a.hasNot("more of it")
	a.ui.SetTheme(style.New(truecolor(), style.WithMotion(anim.Off)))
	a.rows()
	e.Write(", and more")
	a.has("more of it, and more")
}

// TestRemove takes messages out while others are written.
func TestRemove(t *testing.T) {
	t.Parallel()
	a := newApp(t, 70, 20)
	one := a.m.Add(Message{Role: User, Parts: []Part{Text("one")}})
	two := a.m.Start(Message{Role: Assistant})
	two.Write("two")
	c := two.Call(Tool{Name: "Bash", Status: Running})
	a.m.Add(Message{Role: System, Parts: []Part{Text("three")}})
	c.Write("so far")
	two.Write(", and more") // in a message that isn't the last
	a.has("one", "two", "so far", ", and more", "three")
	one.Remove()
	one.Remove()
	eq(t, "Index", one.Index(), -1)
	eq(t, "Index", two.Index(), 0)
	a.hasNot("one")
	two.Remove()
	eq(t, "Open", a.m.Open(), false)
	c.Write("nobody sees this")
	two.Write("or this")
	two.Done()
	one.Add(Notice{Text: "nor this"})
	a.hasNot("nobody", "or this", "two")
	a.has("three")
	a.m.Clear()
	a.has("No messages")
	eq(t, "Len", a.m.Len(), 0)
	for k := range keys {
		a.press(k)
	}
	a.press("]", "[", "}", "{", "y", "e")
}

// TestOptions checks that the options go through a settings file.
func TestOptions(t *testing.T) {
	t.Parallel()
	o := DefaultOptions()
	o.ToolsBy = map[Kind]Detail{Read: Hidden, Run: Full} //nolint:exhaustive // The others are as Tools says.
	o.Effects, o.Split, o.From, o.Group = Lively, Always, Tail, Together
	b, err := json.Marshal(o)
	if err != nil {
		t.Fatal(err)
	}
	if s := string(b); !strings.Contains(s, `"toolsBy":{"read":"hidden","run":"full"}`) || !strings.Contains(s, `"effects":"lively"`) {
		t.Errorf("got %s", s)
	}
	var got Options
	if err = json.Unmarshal(b, &got); err != nil || !reflect.DeepEqual(got, o) {
		t.Errorf("got %+v, %v, want %+v", got, err, o)
	}
	if err = json.Unmarshal([]byte(`{"tools":"loud"}`), &got); err == nil || !strings.Contains(err.Error(), "hidden, brief, preview, full") {
		t.Errorf("for a detail that isn't one: %v", err)
	}
}

// TestUpdate checks that the conversation only asks to be drawn again while something moves.
func TestUpdate(t *testing.T) {
	t.Parallel()
	a := newApp(t, 70, 20)
	a.m.SetMessages(session()...)
	a.rows()
	if cmd, used := a.m.Update(tea.FocusMsg{}, nil); cmd != nil || used {
		t.Error("it's drawn again, but nothing moves")
	}
	e := a.m.Start(Message{Role: Assistant})
	cmd, _ := a.m.Update(nil, nil)
	if cmd == nil {
		t.Fatal("it isn't drawn again for how long the message takes")
	}
	if again, _ := a.m.Update(nil, nil); again != nil {
		t.Error("it's drawn again twice")
	}
	e.Done()
	a.now = a.now.Add(time.Second)
	next, used := a.m.Update(cmd(), nil)
	if next != nil || !used {
		t.Error("it's drawn again after the message was done")
	}
}

// TestEdits has a call with a new file, and one that fails with a message.
func TestEdits(t *testing.T) {
	t.Parallel()
	a := newApp(t, 80, 30)
	a.m.SetMessages(Message{Role: Assistant, Parts: []Part{
		Tool{Kind: Edit, Name: "Write", Arg: "x.go", Diff: []diff.File{diff.Compare("", "x.go", "", "package x\n")}},
		Tool{Kind: Edit, Name: "Edit", Arg: "y.go", Status: Failed, Output: "no such text"},
	}})
	a.has("Write x.go", "+1", "package x", "✗ Edit y.go", "no such text")
}

// TestUnfold checks what shows while something unfolds: some of it, and all of what's below.
func TestUnfold(t *testing.T) {
	t.Parallel()
	a := newApp(t, 70, 40)
	a.ui.SetTheme(style.New(truecolor()))
	o := plainOptions()
	o.Effects, o.Lines = Calm, 20
	a.m.SetOptions(o).SetMessages(Message{Role: Assistant, Parts: []Part{
		Tool{Kind: Run, Name: "Bash", Arg: "ls", Output: lines("file", 20)}, Text("That's all of them."),
	}})
	a.rows()
	tr := a.m.laid.st.Open
	if !tr.Enabled() || !tr.Move {
		t.Fatal("nothing moves")
	}
	height := func() int {
		n := strings.Count(a.draw(), "file ")
		a.has("That's all of them.")
		return n
	}
	a.click("Bash")
	a.now = a.now.Add(tr.Duration / 3)
	height()
	if y := a.at("That's").Y; y <= 4 || y >= 23 {
		t.Errorf("what's below is on row %d after a third of the time", y)
	}
	a.now = a.now.Add(tr.Duration)
	eq(t, "lines at the end", height(), 0)
	a.click("Bash")
	a.now = a.now.Add(tr.Duration / 3)
	n := height()
	if y := a.at("That's").Y; n == 0 || n == 20 || y != n+3 {
		t.Errorf("%d lines show after a third of the time, and what's below is on row %d", n, y)
	}
	a.now = a.now.Add(tr.Duration)
	eq(t, "lines once it's open", height(), 20)
}

// TestUnfoldWorking has a call end, which shows what it changed, in a message that goes on.
func TestUnfoldWorking(t *testing.T) {
	t.Parallel()
	a := newApp(t, 70, 40)
	a.ui.SetTheme(style.New(truecolor()))
	o := plainOptions()
	o.Effects = Calm
	a.m.SetOptions(o)
	a.rows()
	c := a.m.Start(Message{Role: Assistant}).Call(Tool{Kind: Edit, Name: "Edit", Status: Running})
	a.rows()
	a.now = a.now.Add(time.Second) // it has come in by then
	a.has("Working")
	c.Diff(patched()...)
	c.Done("")
	for range 30 {
		a.has("Working", "Edit")
		a.now = a.now.Add(10 * time.Millisecond)
	}
}

// Numbers and pictures are for the user to turn off. What's there instead of a picture is what
// it's called.
func TestNumbersAndPictures(t *testing.T) {
	t.Parallel()
	a := newApp(t, 90, 60)
	o := plainOptions()
	o.ToolsBy = make(map[Kind]Detail)
	o.ToolsBy[Read] = Full
	o.Group = Apart
	a.m.SetOptions(o).SetMessages(session()...)
	a.has("38 package server")
	a.hasNot("▣ a cat")
	tall := len(a.all())

	o.Numbers, o.PictureLines = false, 0
	a.m.SetOptions(o)
	a.has("▣ a cat", "package server")
	a.hasNot("38 package server")
	for _, l := range a.all() {
		if strings.Contains(l, "workers.Wait") && strings.ContainsAny(l, "0123456789") {
			t.Errorf("the diff still has numbers: %q", l)
		}
	}
	if n := len(a.all()); n >= tall {
		t.Errorf("it has %d rows without pictures, and %d with them", n, tall)
	}
	o.PictureLines = 2
	a.m.SetOptions(o)
	a.hasNot("▣ a cat")
	if n := len(a.all()); n >= tall {
		t.Errorf("it has %d rows with small pictures, and %d with larger ones", n, tall)
	}
}

// Without messages, tab goes past the conversation to what the app shows instead.
func TestEmptyIsNoStop(t *testing.T) {
	a := newApp(t, 40, 10)
	var f bloom.Focus
	a.m.FocusFrom(&f).Empty(bloom.Text("try this").ID("try").Focusable())
	a.rows()
	f.Next(a.ui.Frame())
	if f.Current() != "try" {
		t.Errorf("the focus went to %q", f.Current())
	}
	f.Clear()
	a.m.SetMessages(Message{Role: User, Parts: []Part{Text("hello")}})
	a.rows()
	f.Next(a.ui.Frame())
	if f.Current() != a.m.ID() {
		t.Errorf("the focus went to %q", f.Current())
	}
}

// TestWrittenAfterClear checks that an agent can go on with a message that's no longer there,
// before and after the next frame, and that this does nothing to those that came instead.
func TestWrittenAfterClear(t *testing.T) {
	t.Parallel()
	for what, leave := range map[string]func(a *app, e *Entry){
		"cleared":  func(a *app, _ *Entry) { a.m.Clear() },
		"replaced": func(a *app, _ *Entry) { a.m.SetMessages(session()[:1]...) },
		"removed":  func(_ *app, e *Entry) { e.Remove() },
	} {
		for _, drawn := range []bool{false, true} {
			a := newApp(t, 60, 12)
			o := plainOptions()
			o.Effects = Lively
			a.m.SetOptions(o).SetMessages(session()...)
			e := a.m.Start(Message{Role: Assistant})
			e.Write("one")
			c := e.Call(Tool{Kind: Run, Name: "Bash", Arg: "make", Status: Running})
			a.rows()
			leave(a, e)
			if drawn {
				a.rows()
			}
			want := a.m.Len()
			c.Write("output\n")
			c.Set(func(t *Tool) { t.Status = Waiting })
			c.Done("well")
			e.Call(Tool{Kind: Run, Name: "Bash", Arg: "make", Status: Running})
			e.Think("hm")
			e.Write("two")
			e.Done()
			a.rows()
			if e.Index() != -1 || e.Open() {
				t.Errorf("%s: the message is number %d, and open: %v", what, e.Index(), e.Open())
			}
			if a.m.Len() != want || a.m.open != 0 || len(a.m.live) != 0 || len(a.m.late) != 0 {
				t.Errorf("%s: there are %d messages, want %d, with %d open, %d calls and %d texts going on",
					what, a.m.Len(), want, a.m.open, len(a.m.live), len(a.m.late))
			}
		}
	}
}

// TestMore checks that each line that says how much doesn't show is its own, also when a call
// has several, and that one line that's too long says so.
func TestMore(t *testing.T) {
	t.Parallel()
	a := newApp(t, 60, 40)
	a.m.SetMessages(Message{Role: Assistant, Parts: []Part{Tool{Kind: Run, Name: "Bash", Arg: lines("echo", 12), Output: lines("out", 40)}}})
	a.has("… 9 more lines", "… 30 earlier lines")
	seen := 0
	for j := range a.m.viewOf(a.m.entries[0].parts[0]).segs {
		if _, ok := a.ui.Frame().Rect(a.m.unitID(&a.m.units[1]).Sub("more").Sub(strconv.Itoa(j))); ok {
			seen++
		}
	}
	eq(t, "how many of them there are", seen, 2)

	for from, want := range map[End]string{Head: "… the rest of the line", Tail: "… the start of the line"} { //nolint:exhaustive // The other is one of them.
		o := plainOptions()
		o.Lines, o.From = 2, from
		a.m.SetOptions(o).SetMessages(Message{Role: Assistant, Parts: []Part{Tool{Name: "Get", Output: strings.Repeat("word ", 90)}}})
		a.has(want)
		a.hasNot(" 0 ")
	}
}

// TestRemovedInSight checks that what a key does after messages were removed, and before the
// next frame, is done to those that are left.
func TestRemovedInSight(t *testing.T) {
	t.Parallel()
	var msgs []Message
	for i := range 30 {
		msgs = append(msgs, Message{Role: User, Parts: []Part{Text("message " + strconv.Itoa(i+1))}})
	}
	for _, by := range []float64{1, -1} {
		a := newApp(t, 40, 10)
		a.m.SetMessages(msgs...)
		a.rows()
		a.m.SetMessages(msgs[0])
		a.m.Page(by)
		a.has("message 1")

		a.m.SetMessages(msgs...)
		a.rows()
		for a.m.Len() > 2 {
			a.m.Entry(a.m.Len() - 1).Remove()
			a.m.Page(by)
		}
		a.has("message 1", "message 2")
	}
}

// TestHiddenDiff checks that a diff that the options hide stays so when its call is unfolded,
// which has what the tool said instead.
func TestHiddenDiff(t *testing.T) {
	t.Parallel()
	a := newApp(t, 80, 40)
	o := plainOptions()
	o.Tools, o.Diffs = Brief, Hidden
	edit := Tool{Kind: Edit, Name: "Edit", Arg: "server/server.go", Diff: patched()}
	said := edit
	said.Arg, said.Output = "server/other.go", "wrote 11 lines"
	a.m.SetOptions(o).SetMessages(Message{Role: Assistant, Parts: []Part{edit, Text("and"), said}})
	a.hasNot("wrote 11 lines")
	if a.m.foldable(a.m.entries[0], 0) {
		t.Error("there's nothing in the first call to unfold")
	}
	a.click("server/other.go")
	a.has("wrote 11 lines")
	a.hasNot("s.workers.Wait()")
	a.click("server/other.go")
	a.hasNot("wrote 11 lines")
	a.m.ToggleAll()
	a.has("wrote 11 lines")
	a.hasNot("s.workers.Wait()")
	a.find(code.Query{Text: "workers"})
	_, n := a.m.Matches()
	eq(t, "how many matches there are", n, 0)
}

// TestEarlier checks that adding to a message that isn't the last is the same as if it was there
// from the start, and that what's in sight stays there.
func TestEarlier(t *testing.T) {
	t.Parallel()
	a, b := newApp(t, 80, 24), newApp(t, 80, 24)
	a.m.SetMessages(slices.Concat(session(), session())...)
	a.m.ScrollTo(5)
	was, tall := a.draw(), slices.Clone(a.m.tall.rows)
	e := a.m.Entry(2)
	at := e.end()
	for i := range 5 {
		c := e.Call(Tool{Kind: Read, Name: "Read", Arg: "race.go", Status: Running})
		c.Write(lines("race", i))
		c.Done("")
	}
	e.Add(Text("no more races"))
	if !slices.Equal(slices.Delete(slices.Clone(a.m.tall.rows), at, e.end()), tall) {
		t.Error("the other units aren't as tall as they were")
	}
	eq(t, "what's in sight", a.draw(), was)
	for _, e := range a.m.entries {
		b.m.Add(e.Message())
	}
	eq(t, "how many units there are", len(a.m.units), len(b.m.units))
	sum := 0
	for u := range min(len(a.m.units), len(b.m.units)) {
		if x, y := a.m.units[u], b.m.units[u]; x.part != y.part || x.e.index != y.e.index || x.e.first != y.e.first {
			t.Fatalf("unit %d: got %d of message %d, want %d of %d", u, x.part, x.e.index, y.part, y.e.index)
		}
		eq(t, "how many rows are above a unit", a.m.tall.above(u), sum)
		sum += int(a.m.tall.rows[u])
	}
	a.h, b.h = 400, 400
	eq(t, "all of it", a.draw(), b.draw())
}

// TestStreamedColors has the output of a program come in cut at any place, also within what
// sets its colors.
func TestStreamedColors(t *testing.T) {
	t.Parallel()
	const out = "ok \x1b[31mred\x1b[0m done\nok \x1b[32mgreen\x1b[0m"
	draw := func(parts ...string) string {
		a := newApp(t, 60, 8)
		c := a.m.Start(Message{Role: Assistant}).Call(Tool{Kind: Run, Name: "Bash", Arg: "make", Status: Running})
		for _, s := range parts {
			c.Write(s)
			a.rows()
		}
		return a.ui.Render(60, 8, a.m)
	}
	want := draw(out)
	for i := range len(out) {
		if got := draw(out[:i], out[i:]); got != want {
			t.Fatalf("cut after %q:\n%s\nwant:\n%s", out[:i], ansi.Strip(got), ansi.Strip(want))
		}
	}
}

// TestAfterDone adds to messages that are complete, and to those that were loaded while
// something was going on. Done ends that as well.
func TestAfterDone(t *testing.T) {
	t.Parallel()
	a := newApp(t, 60, 20)
	a.m.SetMessages(Message{Role: Assistant, Parts: []Part{Tool{Kind: Run, Name: "Bash", Arg: "make", Status: Running}}})
	eq(t, "calls going on", len(a.m.live), 1)
	e := a.m.Entry(0)
	e.Done()
	eq(t, "calls going on once it's done", len(a.m.live), 0)
	e.Think("hm")
	a.has("Thinking")
	e.Done()
	a.has("Thought")
	a.hasNot("Thinking")
	e.Write("one")
	e.Done()
	e.Write("two")
	eq(t, "how many parts there are", len(e.parts), 4)
	if a.m.open != 0 || a.m.Tick() != nil {
		t.Errorf("%d messages are open, and something still moves", a.m.open)
	}
}

// TestLateDiff gives a call in a group something to show once it's over. It's on its own then.
func TestLateDiff(t *testing.T) {
	t.Parallel()
	a := newApp(t, 70, 30)
	e := a.m.Start(Message{Role: Assistant})
	var last *Call
	for _, s := range []string{"one", "two", "three"} {
		last = e.Call(Tool{Kind: Read, Name: "Read", Arg: s})
	}
	a.hasNot("Read three")
	last.Diff(patched()...)
	a.has("Read three", "workers.Wait")
	last.Diff()
	a.hasNot("Read three", "workers.Wait")
}

// TestHighlighter sets what colors code from a function that returns a type of its own, and
// none.
func TestHighlighter(t *testing.T) {
	t.Parallel()
	a := newApp(t, 90, 60)
	a.ui.SetTheme(style.New(truecolor()))
	a.m.SetMessages(session()...)
	colored := a.ui.Render(90, 60, a.m)
	a.m.Highlighter[syntax.Highlighter](nil).Format(nil)
	plain := a.ui.Render(90, 60, a.m)
	if plain == colored || ansi.Strip(plain) != ansi.Strip(colored) {
		t.Error("the code still has its colors, or has another text")
	}
	a.m.Highlighter(lang.For)
	if a.ui.Render(90, 60, a.m) != colored {
		t.Error("it's not what it was with the default")
	}
}

// TestDiffClick clicks on the lines of a diff that fold in a [diff.View].
func TestDiffClick(t *testing.T) {
	t.Parallel()
	a := newApp(t, 80, 40)
	a.m.SetMessages(Message{Role: Assistant, Parts: []Part{Tool{Kind: Edit, Name: "Edit", Arg: "x.go", Diff: patched()}, Text("That's it.")}})
	at := a.at("unchanged lines")
	a.send(tea.MouseMotionMsg{X: at.X, Y: at.Y})
	want := a.draw()
	a.send(tea.MouseClickMsg(at))
	if cmd := a.ui.Update(tea.MouseReleaseMsg(at)); cmd != nil {
		a.send(cmd()) // a click on a text waits for whether there's another one
	}
	eq(t, "what's there after a click", a.draw(), want)
}

// TestPace checks that nothing is drawn often while what's going on is out of sight.
func TestPace(t *testing.T) {
	t.Parallel()
	a := newApp(t, 60, 12)
	a.ui.SetTheme(style.New(truecolor()))
	o := plainOptions()
	o.Effects = Lively
	a.m.SetOptions(o).SetMessages(session()...)
	e := a.m.Start(Message{Role: Assistant})
	c := e.Call(Tool{Kind: Run, Name: "Bash", Arg: "make", Status: Running})
	a.rows()
	a.now = a.now.Add(time.Minute)
	eq(t, "at the end", a.m.pace(a.now), textFrame)
	a.m.ScrollToTop()
	a.rows()
	eq(t, "at the top", a.m.pace(a.now), slowFrame)
	c.Write("more")
	eq(t, "at the top, with more output", a.m.pace(a.now), slowFrame)
	a.m.Scroll(1 << 20)
	a.m.Scroll(-1)
	eq(t, "near the end", a.m.pace(a.now), textFrame)
	e.Done()
	a.m.ScrollToTop()
	a.now = a.now.Add(time.Minute)
	eq(t, "once it's done", a.m.pace(a.now), 0)
}

// TestPictureGap checks that a call with pictures has room around it where only the sizes of
// diffs show, as it has without a diff.
func TestPictureGap(t *testing.T) {
	t.Parallel()
	a := newApp(t, 80, 60)
	o := plainOptions()
	o.Diffs = Brief
	shot := []*picture.Picture{picture.New(image.NewRGBA(image.Rect(0, 0, 90, 54)))}
	a.m.SetOptions(o).SetMessages(Message{Role: Assistant, Parts: []Part{
		Tool{Kind: Edit, Name: "Edit", Arg: "x.go", Diff: patched(), Images: shot}, Tool{Kind: Edit, Name: "Edit", Arg: "y.go", Diff: patched()},
	}})
	a.rows()
	eq(t, "rows over the next call", a.m.gap(2), a.m.laid.st.PartGap)
}

// TestFoldedAbove scrolls far into an output, and folds it. What's clicked after that is still
// where it was, and not at the end.
func TestFoldedAbove(t *testing.T) {
	t.Parallel()
	a := newApp(t, 80, 14)
	a.m.SetMessages(Message{Role: Assistant, Parts: []Part{
		Tool{Kind: Run, Name: "Bash", Arg: "make", Output: lines("out", 400)},
		Tool{Kind: Run, Name: "Again", Arg: "make test", Output: lines("again", 30)},
		Text(lines("text", 100)),
	}})
	a.rows()
	a.m.ToggleAll()
	a.rows()
	a.m.goTo(place{1, 300})
	a.m.ToggleAll()
	a.click("Again")
	a.has("Again")
	eq(t, "it's at the end", a.m.AtEnd(), false)
}

// TestClearGoingOn takes out a message with a great many calls that go on.
func TestClearGoingOn(t *testing.T) {
	t.Parallel()
	a := newApp(t, 80, 14)
	ps := make([]Part, 20_000)
	for i := range ps {
		ps[i] = Tool{Kind: Read, Name: "Read", Status: Running}
	}
	a.m.SetMessages(Message{Role: Assistant, Parts: ps})
	a.rows()
	start := time.Now()
	a.m.Clear()
	if d := time.Since(start); d > 500*time.Millisecond {
		t.Errorf("it took %v", d)
	}
	eq(t, "calls going on", len(a.m.live), 0)
}

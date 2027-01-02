// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"image/color"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/_examples/internal/clip"
	"bloomfx.dev/bloom/_examples/internal/demo"
	"bloomfx.dev/bloom/canvas"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/content/chat"
	"bloomfx.dev/petals/content/code"
	"bloomfx.dev/petals/content/markdown"
	"bloomfx.dev/petals/input/prompt"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel"
	"getsteep.dev/steep/reel/effects"
	"getsteep.dev/steep/snapshot"
	"github.com/charmbracelet/x/ansi"
)

// The clipboard of whoever runs the tests stays as it is.
func init() { clip.Native = false }

// timeless leaves out what the clock says, which would differ in each run. What the bar says
// stays until it says something else.
func (m *model) timeless() {
	m.set.Times = false
	m.apply()
	m.telling = time.Hour
}

// TestPrompt plays the tour of where messages are written.
func TestPrompt(t *testing.T) {
	m := newModel()
	m.pace = time.Hour // it's stopped before it does anything
	m.timeless()
	h := steep.NewHarness(t, m, demo.Options("prompt", 92, 24, effects.Mouse())...)
	caption := func(s string) { h.Caption(s, effects.CaptionSide(effects.SideTop)) }
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	typed := func(s string) {
		for _, r := range s {
			h.Type(string(r))
			beat(45)
		}
	}

	h.Wait("Ask for a change")
	beat(600)
	caption("/ runs a command, and suggests its arguments")
	typed("/mo")
	h.Wait("switch model")
	beat(700)
	h.Key("tab").Wait("/model")
	h.Wait("haiku-5.5")
	beat(700)
	typed("op")
	beat(300)
	h.Key("enter").Wait("[effort]").Wait("max")
	beat(900)
	h.AssertSnapshot(snapshot.WithSuffix("effort"))
	typed("hi")
	beat(400)
	h.Key("enter").Wait("opus-5.6 · high")
	beat(700)
	h.EndCaption()

	caption("@ mentions a file")
	typed("Keep dialogs on top in @layer")
	h.Wait("in @layer").Wait("layer_test.go").WaitNot("layer.test")
	beat(900)
	h.AssertSnapshot(snapshot.WithSuffix("files"))
	h.EndCaption()
	h.Key("alt+i").Wait("ignored files on").Wait("layer.test")
	beat(900)
	h.Key("alt+i").Wait("ignored files off").WaitFor(suggested("layer.test"))
	h.Key("alt+g").Wait("generated files off").WaitFor(suggested("type_string.go"))
	beat(900)
	h.Key("down").Key("down").Key("tab").WaitNot("tab accept")
	caption("$ has the agent use a skill")
	h.Key("ctrl+t").Wait("stack.go ×")
	typed("and $ben")
	h.Wait("and $ben").Wait("measure before and after")
	beat(900)
	h.AssertSnapshot(snapshot.WithSuffix("skills"))
	h.Key("tab").WaitNot("tab accept")
	typed("it")
	beat(700)
	h.Key("enter").Wait("Working on your request")
	h.EndCaption()

	caption("Messages wait while it's busy, and can be changed")
	typed("also run go vet")
	h.Key("enter")
	typed("then /review it all")
	h.Key("enter").Wait("queued · 2")
	beat(700)
	h.Locate(reel.Contains("also run go vet")).LeftClick()
	h.Wait("queued · 1")
	typed(" ./...")
	beat(300)
	h.Key("enter").Wait("2 also run go vet ./...")
	beat(900)
	h.EndCaption()

	caption("Esc stops it, and the queue waits")
	h.Key("esc").Wait("paused").Wait("Stopped")
	beat(1200)
	h.AssertSnapshot(snapshot.WithSuffix("paused"))
	h.Locate(reel.Contains("×")).LeftClick()
	h.Wait("queued · 1")
	h.Locate(reel.Contains("×")).LeftClick()
	h.WaitNot("queued")
	h.EndCaption()

	caption("Hidden characters in a paste are dropped")
	h.Paste("Summarize\u200b this\u202e log")
	h.Wait("2 hidden characters removed")
	beat(1500)
	h.AssertSnapshot(snapshot.WithSuffix("hidden"))
	h.Key("shift+tab").Wait("▸ edit")
	beat(500)
	h.EndCaption()

	// The same composer in other looks.
	h.Key("ctrl+a").Key("backspace")
	typed("Draw the top layer last,")
	h.Key("ctrl+j")
	typed("and test it")
	h.Key("ctrl+t").Wait("stack.go ×")
	for _, l := range looks[1:] {
		h.Key("alt+s").Wait("look " + l.name)
		beat(1200)
		h.WaitSettle().AssertSnapshot(snapshot.WithSuffix(l.name))
		if l.name != "barred" {
			continue
		}
		for range 3 { // the bar takes the tone of each mode
			h.Key("shift+tab")
			beat(600)
		}
	}
	h.Key("alt+s").Wait("look boxed")
	beat(600)

	caption("Ctrl+c copies what's selected, and twice quits")
	h.Key("ctrl+a")
	beat(600)
	h.Key("ctrl+c").Wait("copied 36 characters")
	beat(1500)
	h.Key("ctrl+c")
	h.WaitFinished()
}

// TestChat plays the tour of the conversation.
func TestChat(t *testing.T) {
	m := newModel()
	m.timeless()
	if !demo.Recording() {
		m.pace = 2 * time.Millisecond
	}
	h := steep.NewHarness(t, m, demo.Options("chat", 100, 36, effects.Mouse())...)
	caption := func(s string) { h.Caption(s, effects.CaptionSide(effects.SideTop)) }
	beat := func(ms int) { h.Sleep(demo.Hold(time.Duration(ms) * time.Millisecond)) }
	shot := func(name string) { h.WaitSettle().AssertSnapshot(snapshot.WithSuffix(name)) }
	typed := func(s string) {
		for _, r := range s {
			h.Type(string(r))
			beat(40)
		}
		h.Key("enter")
	}

	h.Wait("Ask for a change")
	beat(600)
	shot("start")
	caption("It thinks, calls tools, and writes")
	typed("TestClose fails now and then. Why?")
	h.Wait("3 failed").Wait("150 runs").Wait("for more about layers").WaitNot("Working on")
	beat(1500)
	h.EndCaption()

	caption("Lines fade at the edges until they're scrolled to")
	for range 3 {
		h.Key("pgup")
		beat(900)
	}
	shot("scrolled")
	h.Key("pgdown")
	beat(900)
	h.Locate(reel.Contains("▼ latest")).LeftClick()
	h.Wait("for more about layers")
	// At the end of an answer, the rows that "Working" was on can be empty, which depends on how
	// fast it came in. They aren't after something else was in sight.
	shot("answer")
	h.EndCaption()

	caption("How much shows of the tools is up to the user")
	for _, tools := range []string{"full", "hidden", "brief"} {
		h.Key("alt+o").Wait("tools " + tools)
		beat(1400)
		shot(tools)
	}
	h.Locate(reel.Contains("for i in 1 2 3")).LeftClick()
	h.Wait("4.79s")
	beat(1500)
	shot("unfolded")
	h.Key("alt+o").Wait("tools preview")
	h.EndCaption()

	caption("So is everything else, and it shows at once")
	h.Key("ctrl+s").Wait("Two sides")
	beat(900)
	h.Key("down").Key("right").Key("right").WaitFor(picked("brief"))
	beat(900)
	for range 3 {
		h.Key("down")
		beat(150)
	}
	h.Key("left").WaitFor(picked("brief"))
	beat(900)
	shot("settings")
	for range 6 {
		h.Key("down")
		beat(150)
	}
	for _, name := range append(themeNames()[1:], themeNames()[0]) {
		h.Key("right").WaitFor(picked(name))
		beat(600)
	}
	h.Key("[").Key("r").Wait("reset Tools")
	beat(900)
	h.Key("end").Key("right").WaitFor(picked("center"))
	beat(900)
	h.Key("right").WaitFor(picked("right"))
	beat(900)
	h.Key("r").Wait("reset Values").Key("up").Key("left").WaitFor(picked("right"))
	beat(1200)
	h.Key("r").Wait("reset Names")
	beat(600)
	h.Key("esc").WaitNot("Two sides")
	beat(600)
	h.EndCaption()

	caption("F1 lists every key")
	h.Key("f1").Wait("type to filter")
	beat(1500)
	shot("help")
	h.Key("esc").WaitNot("type to filter")
	h.EndCaption()

	caption("Pictures and tables are drawn too")
	typed("How fast is Top now?")
	h.Wait("Nothing is allocated").WaitNot("Working on")
	beat(1800)
	h.EndCaption()

	for _, l := range looks[1:] {
		h.Key("alt+s").Wait("look " + l.name)
		beat(1200)
		shot(l.name)
	}
	h.Key("alt+s").Wait("look boxed")
	shot("picture")

	caption("A million lines open at once")
	typed("/resume")
	h.Wait("Task 2084").WaitNot("How fast")
	beat(900)
	shot("million")
	for range 4 {
		h.Key("pgup")
		beat(500)
	}
	beat(1200)
	h.EndCaption()

	caption("And all of them are searched as you type, also what's folded")
	h.Key("ctrl+f")
	beat(600)
	for _, r := range "pkg123" {
		h.Type(string(r))
		beat(120)
	}
	h.WaitFor(reel.Matches(regexp.MustCompile(`\d of \d{4} `)))
	beat(1200)
	h.Key("enter")
	for range 3 {
		h.Key("n")
		beat(700)
	}
	shot("found")
	h.Key("esc").WaitNot(" of 2089")
	beat(900)
	h.EndCaption()
	h.Key("ctrl+c").Key("ctrl+c")
	h.WaitFinished()
}

var _ chat.Finder = (*markdown.Prose)(nil)

// TestFind goes to every match in a conversation with Markdown, and checks that it's in sight and
// the only one that's marked as the current one.
func TestFind(t *testing.T) {
	t.Parallel()
	m := newModel()
	m.timeless()
	sc := m.theme.On(style.Background)
	rgb := func(c color.Color) [3]uint32 { r, g, b, _ := c.RGBA(); return [3]uint32{r, g, b} }
	current := rgb(sc.Tone(style.Warning, style.Solid, style.Idle).GetBackground())
	m.chat.SetMessages(session(3000)...)
	ui := bloom.New(bloom.WithTheme(m.theme))
	lit := func() string {
		var text strings.Builder
		c := canvas.Parse(ui.Render(70, 20, m.chat), ansi.GraphemeWidth)
		for y := range c.Height() {
			for x := range c.Width() {
				if cell := c.CellAt(x, y); cell != nil && cell.Style.Bg != nil && rgb(cell.Style.Bg) == current {
					text.WriteString(cell.Content)
				}
			}
		}
		return text.String()
	}
	lit()
	for _, text := range []string{"all tests pass", "done for package", "wait for", "s.closed = true"} {
		m.chat.ScrollToTop()
		if err := m.chat.Find(code.Query{Text: text}); err != nil {
			t.Fatal(err)
		}
		for cmd, _ := m.chat.Update(nil, nil); cmd != nil; {
			cmd, _ = m.chat.Update(cmd(), nil)
		}
		_, n := m.chat.Matches()
		if n < 7 {
			t.Errorf("%q: there are only %d", text, n)
		}
		for i := range n {
			if at, _ := m.chat.Matches(); at != i+1 {
				t.Fatalf("%q: it's at match %d, want %d", text, at, i+1)
			}
			if got := lit(); strings.ReplaceAll(got, " ", "") != strings.ReplaceAll(text, " ", "") {
				t.Fatalf("%q: match %d is %q", text, i+1, got)
			}
			m.chat.NextMatch()
		}
	}
}

// What's copied from one message to another is as it was written: lines that wrapped are whole,
// and what's beside the text isn't there.
func TestCopyAcross(t *testing.T) {
	t.Parallel()
	m := newModel()
	m.pace = time.Millisecond
	h := steep.NewHarness(t, m, steep.WithWindowSize(60, 40))
	h.Wait("Ask for a change")
	said := "Is there anything else that you'd change, before this goes in and the next release is made?"
	h.Type("/clear").Key("enter").Wait("one of these")
	for range 2 {
		h.Type("skip").Key("enter").Wait("Working on").WaitNot("Working on")
	}
	h.Type("/clear").Key("enter").WaitNot("skip")
	h.Type(said).Key("enter").Wait("merge it").WaitNot("Working on").WaitSettle()
	h.Locate(reel.Contains("Is there")).LeftDrag(h.Locate(reel.Contains("merge it.")).Offset(8, 0)).Key("ctrl+c").Wait("copied")
	want := said + `

claude
Bash go vet ./... && git status --short
 M layer/stack.go
 M layer/stack_test.go

go vet has nothing to say about it, and only the two files changed. I'd merge it.`
	h.Key("ctrl+c").WaitFinished()
	if m.last != want {
		t.Errorf("copied:\n%s\nwant:\n%s", m.last, want)
	}
}

// A command that can't run doesn't hold up the queue, or take the place of what's being written.
func TestReject(t *testing.T) {
	t.Parallel()
	m := newModel()
	m.prompt.SetMessage(prompt.Message{Text: "/model gpt"})
	bad := m.prompt.Message()
	m.prompt.SetText("draft").SetQueue(prompt.Message{Text: "next"})
	m.submit(prompt.SubmitMsg{Message: bad})
	if s := m.prompt.Text(); s != "draft" || m.prompt.Err() == nil || len(m.prompt.Queue()) != 0 {
		t.Errorf("draft %q, error %v, %d queued", s, m.prompt.Err(), len(m.prompt.Queue()))
	}
	m.prompt.SetText("")
	m.submit(prompt.SubmitMsg{Message: bad})
	if s := m.prompt.Text(); s != "/model gpt" || m.prompt.Err() == nil {
		t.Errorf("got back %q, error %v", s, m.prompt.Err())
	}
}

// A key after the first ctrl+c takes it back, and a second one right away leaves the clipboard
// as it was.
func TestInterrupt(t *testing.T) {
	t.Parallel()
	start := func(effects chat.Effects) (*steep.Harness, *model) {
		m := newModel()
		m.pace, m.set.Effects = time.Hour, effects
		m.apply()
		h := steep.NewHarness(t, m, steep.WithWindowSize(92, 24))
		h.Wait("Ask for a change")
		return h, m
	}

	h, m := start(chat.Lively)
	h.Type("hello").Key("ctrl+c").Wait("ctrl+c again to quit").WaitNot("copied")
	h.Key("ctrl+a").WaitNot("again to quit")
	h.Key("ctrl+c").Key("x").Wait("│ x") // typed over, but copied before that
	h.Key("ctrl+c").Key("ctrl+c")
	h.WaitFinished()
	if m.last != "hello" {
		t.Errorf("copied %q", m.last)
	}

	h, m = start(chat.Lively)
	h.Type("hello").Key("ctrl+a").Key("ctrl+c").Key("ctrl+c")
	h.WaitFinished()
	if m.last != "" {
		t.Errorf("copied %q on the way out", m.last)
	}

	// What's said can be selected too, and the keys still go to the composer.
	h, m = start(chat.Still)
	h.Type("say something to copy").Key("enter").Wait("Working on")
	h.Locate(reel.Contains("say something")).LeftDrag(h.Locate(reel.Contains("to copy")).Offset(6, 0)).
		Key("ctrl+c").Wait("copied 21 characters")
	h.Type("thanks").Wait("│ thanks")
	h.Key("ctrl+c").Key("ctrl+c")
	h.WaitFinished()
	if m.last != "say something to copy" {
		t.Errorf("copied %q of what was said", m.last)
	}
}

// suggested holds once the menu has the files of the layer again, without the one that's gone. A
// key that changes which are suggested empties the menu until they're read, and until then other
// keys go to what's under it.
func suggested(gone string) reel.Condition {
	return reel.ScreenFunc(func(screen string) bool {
		for _, name := range []string{"layer.go", "stack.go", "layer_test.go"} {
			if !strings.Contains(screen, "layer/"+name) {
				return false
			}
		}
		return !strings.Contains(screen, gone)
	})
}

// picked matches a setting that has the value, which is in the middle of the widest.
func picked(value string) reel.Condition {
	return reel.Matches(regexp.MustCompile(`‹ +` + value + ` +›`))
}

// The names and the values of the settings can be at other places in their columns.
func TestAlign(t *testing.T) {
	t.Parallel()
	m := newModel()
	m.pace = time.Hour
	h := steep.NewHarness(t, m, steep.WithWindowSize(110, 40))
	h.Wait("Ask for a change").Key("ctrl+s").Wait("  Detail        │ ‹ preview › ")
	h.Key("end").Key("right").Wait("│      ━━━●      ").Key("right").Wait("│           ━━━●")
	h.Key("up").Key("left").Wait("         Detail │")
	h.Key("r").Wait("  Detail        │")
	h.Key("esc").WaitNot("Two sides").Key("ctrl+c").Key("ctrl+c")
	h.WaitFinished()
}

// What's changed in the settings shows at once, and can be reset. Both esc and ctrl+s keep it.
func TestSettings(t *testing.T) {
	t.Parallel()
	m := newModel()
	m.pace = time.Hour
	h := steep.NewHarness(t, m, steep.WithWindowSize(110, 40))
	h.Wait("Ask for a change")
	was := m.set
	h.Key("ctrl+s").Wait("Two sides").Key("right").Wait("tokyo").WaitFor(picked("full"))
	h.Key("down").Key("right").Key("right").WaitFor(picked("brief"))
	h.Wait("● 2").Key("r").Wait("reset Commands").Key("esc").WaitNot("Two sides")
	h.Key("ctrl+s").Wait("Two sides").Key("up").Key("r").Wait("reset Detail")
	h.Key("right").WaitFor(picked("full")).Key("ctrl+s").WaitNot("Two sides")
	h.Key("alt+s").Wait("look ruled")
	h.Type("/theme nope").Key("enter").Wait("no such theme")
	h.Key("ctrl+a").Key("backspace").Type("/theme latte").Key("enter").WaitNot("/theme")
	h.Type("typed").Wait("typed") // the keys are for the composer again
	h.Key("ctrl+c").Key("ctrl+c")
	h.WaitFinished()
	want := was
	want.Tools, want.Look, want.Theme = chat.Full, 1, slices.Index(themeNames(), "latte")
	if m.set != want || m.shown != want {
		t.Errorf("the settings are\n%+v, and shown\n%+v, want\n%+v", m.set, m.shown, want)
	}
	o := m.chat.Options()
	if o.Tools != chat.Full || len(o.ToolsBy) != 0 {
		t.Errorf("the conversation has tools %v, and %v", o.Tools, o.ToolsBy)
	}
}

// A click on what the start suggests says it.
func TestStart(t *testing.T) {
	t.Parallel()
	m := newModel()
	m.pace = time.Millisecond
	h := steep.NewHarness(t, m, steep.WithWindowSize(60, 24), steep.WithTimeout(time.Minute)) // the race detector is slow
	h.Wait("Ask for a change").Locate(reel.Contains("How fast")).LeftClick()
	h.Wait("Nothing is allocated").WaitNot("Working on")
	h.Type("/clear").Key("enter").Wait("one of these").WaitNot("Nothing is")
	h.Key("tab").Key("enter").Wait("more about layers").WaitNot("Working on")
	h.Key("ctrl+c").Key("ctrl+c").WaitFinished()
}

// A conversation can be cleared while it's at a match, and then starts over without the search.
func TestFindCleared(t *testing.T) {
	t.Parallel()
	m := newModel()
	m.pace, m.set.Effects = time.Hour, chat.Still
	m.apply()
	m.chat.SetMessages(session(3000)...)
	h := steep.NewHarness(t, m, steep.WithWindowSize(100, 30))
	h.Wait("Ask for a change").Key("ctrl+f").Type("package")
	h.WaitFor(reel.Matches(regexp.MustCompile(`\d of \d+ `))).Key("enter").Key("tab")
	h.Type("/clear").Wait("│ /clear").Key("enter").Wait("one of these").WaitNot("Aa W")
	h.Type("hello").Key("enter").Wait("Working on")
	h.Key("ctrl+c").Key("ctrl+c").WaitFinished()
}

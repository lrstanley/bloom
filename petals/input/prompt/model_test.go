// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package prompt

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/input/textedit"
	"bloomfx.dev/petals/walk"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	tea "charm.land/bubbletea/v2"
)

// has fails the test unless each of parts is on screen, or with a "!" before it, isn't.
func (a *app) has(parts ...string) {
	a.t.Helper()
	got := a.draw()
	for _, p := range parts {
		s, not := strings.CutPrefix(p, "!")
		if strings.Contains(got, s) == not {
			a.t.Errorf("want %q on screen:\n%s", p, got)
		}
	}
}

// texts returns the texts of the messages sent.
func (a *app) texts() string {
	var out []string
	for _, m := range a.sent {
		out = append(out, m.Text)
	}
	return strings.Join(out, "|")
}

func TestSubmit(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.press("enter", " ", "enter")
	eq(t, "sent when blank", len(a.sent), 0)

	a.press("one", "ctrl+j", "two", "alt+enter", "enter")
	eq(t, "sent", a.texts(), " one\ntwo")
	eq(t, "text left", a.p.Text(), "")
	eq(t, "last change", a.changes[len(a.changes)-1], " one\ntwo\n")

	a.press("x")
	a.click("send enter")
	eq(t, "sent with the mouse", a.texts(), " one\ntwo|x")
}

func TestSubmitMsg(t *testing.T) {
	t.Parallel()
	m := New().SetID("p")
	m.Editor().Insert("hi")
	msg, ok := m.Submit()().(SubmitMsg)
	if !ok || msg.ID != "p" || msg.Text != "hi" {
		t.Errorf("sent %+v", msg)
	}
	m.SetBusy(true)
	if stop := m.Stop()(); stop != (StopMsg{ID: "p"}) {
		t.Errorf("sent %+v", stop)
	}
}

func TestCommands(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.press("/")
	a.has("/compact [focus]", "start a new conversation", "tab accept")
	a.press("re")
	a.has("/review", "!/compact")

	// Enter sends a command that needs nothing more.
	a.press("enter")
	eq(t, "sent", a.texts(), "/review")
	eq(t, "command", a.sent[0].Command().Name, "review")
	a.has("!review")

	// One with arguments waits for them.
	a.press("/mo", "enter")
	eq(t, "text", a.p.Text(), "/model ")
	a.press("opus  5", "enter")
	eq(t, "command", a.sent[1].Command().Name+":"+a.sent[1].Command().Args, "model:opus  5")

	// Tab only completes.
	a.press("/cl", "tab")
	eq(t, "text", a.p.Text(), "/clear ")
	eq(t, "sent", len(a.sent), 2)
	a.press("enter")
	eq(t, "command", a.sent[2].Command().Name, "clear")
	eq(t, "text", a.sent[2].Text, "/clear")
}

func TestCommandsAnywhere(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.press("fix it, then /rev")
	a.has("/review", "pending diff")
	a.press("enter")
	eq(t, "text", a.p.Text(), "fix it, then /review ")
	eq(t, "sent", len(a.sent), 0)

	// Once it's typed in full, there's nothing left for enter to complete.
	a.press("backspace", "backspace", "w", "enter")
	eq(t, "sent", a.texts(), "fix it, then /review")
	eq(t, "starts with", a.sent[0].Command().Name, "")

	a.press("a/")
	eq(t, "open within a word", a.p.menu.IsOpen(), false)

	// What's after the word stays.
	a.p.SetText("")
	a.press("(/rev)", "left", "w", "backspace", "tab")
	eq(t, "text", a.p.Text(), "(/review )")
}

func TestMessageCommands(t *testing.T) {
	t.Parallel()
	all := func(cmds []Command) string {
		var out []string
		for _, c := range cmds {
			out = append(out, fmt.Sprintf("%d%s%s(%s)", c.At, c.Trigger, c.Name, strings.ReplaceAll(c.Args, "\n", "|")))
		}
		return strings.Join(out, " ")
	}
	first := Commands(Item{Name: "clear"})
	first.First = true
	m := New().Sources(
		Source{Trigger: "$", Items: []Item{{Name: "review", Data: 7}, {Name: "v1.2"}}},
		Commands(Item{Name: "review"}, Item{Name: "compact"}),
		first,
		Source{Trigger: "@", Chip: true, Items: []Item{{Name: "go.mod"}}},
	)
	for _, tt := range []struct{ text, want, lead string }{
		{"/review", "0/review()", "review"},
		{"\n\n  /review  a\nb \n", "2/review(a|b)", "review"},
		{"see (/review), $review.", "5/review(), $review.) 15$review(.)", ""},
		{"x\n/compact $v1.2!", "2/compact($v1.2!) 11$v1.2(!)", ""},
		{"/clear /clear", "0/clear(/clear)", "clear"},
		{"x /clear", "", ""},
		{"/reviews a/review /etc/hosts / $ @go.mod", "", ""},
		{"日本 /review é", "7/review(é)", ""},
	} {
		msg := m.SetText(tt.text).Message()
		eq(t, fmt.Sprintf("commands of %q", tt.text), all(msg.Commands), tt.want)
		eq(t, fmt.Sprintf("the first of %q", tt.text), msg.Command().Name, tt.lead)
	}
	eq(t, "data", m.SetText("$review").Message().Command().Data, any(7))

	// A chip moves those after it, and those in it don't count.
	m.SetText("a ")
	m.InsertChip(textedit.Chip{Label: "pasted", Text: "one\n/review\nthree"}, nil)
	m.Editor().Insert(" /review b")
	msg := m.Message()
	eq(t, "with a chip", all(msg.Commands), "20/review(b)")
	eq(t, "text there", msg.Text[20:], "/review b")
}

func TestCommandsFirst(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cmds := sources()[0]
	cmds.Trigger, cmds.First = ":", true
	a.p.Sources(cmds)
	for _, s := range []string{"see :", "x\n:", "a:", "(:", "/"} {
		a.p.SetText(s[:len(s)-1])
		a.press(s[len(s)-1:])
		eq(t, "open after "+s, a.p.menu.IsOpen(), false)
	}
	a.p.SetText("\n  ")
	a.press(":cle", "enter")
	eq(t, "command", a.sent[0].Command().Name, "clear")
	a.p.SetText("see :clear").Submit()
	eq(t, "commands", len(a.sent[1].Commands), 0)
}

// A command that was searched for is known once it's picked.
func TestCommandsFound(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.p.Sources(Source{Trigger: "%", Find: func(context.Context, string) ([]Item, error) {
		return []Item{{Name: "branch", Data: "main"}}, nil
	}})
	a.press("on %br", "tab", "enter")
	if c := a.sent[0].Commands; len(c) != 1 || c[0].Name != "branch" || c[0].Data != "main" {
		t.Errorf("commands: %+v", c)
	}
}

func TestMenuKeys(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.press("/", "down", "down", "up", "tab")
	eq(t, "text", a.p.Text(), "/clear ")

	a.p.SetText("")
	a.press("/", "esc")
	eq(t, "open after esc", a.p.menu.IsOpen(), false)
	a.press("c")
	eq(t, "open in the same word", a.p.menu.IsOpen(), false)
	a.press("backspace", "backspace", "/")
	eq(t, "open in the next word", a.p.menu.IsOpen(), true)

	a.press("zzz")
	eq(t, "open without a match", a.p.menu.IsOpen(), false)
	a.press("backspace", "backspace", "backspace")
	eq(t, "open again", a.p.menu.IsOpen(), true)

	a.press("home")
	eq(t, "open at the start", a.p.menu.IsOpen(), false)
	a.press("end")
	eq(t, "opened by moving", a.p.menu.IsOpen(), false)
}

func TestMenuMouse(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.press("/")
	a.click("switch model")
	eq(t, "text", a.p.Text(), "/model ")
	eq(t, "focused", a.p.Focused(), true)

	a.p.SetText("")
	a.press("/")
	a.click("transcript")
	eq(t, "open after a click elsewhere", a.p.menu.IsOpen(), false)
	eq(t, "focused", a.p.Focused(), false)
	a.click("╭") // the frame, outside the text
	a.press("x")
	eq(t, "text", a.p.Text(), "/x")
}

func TestFiles(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.press("fix @rout")
	a.has("files", "▸ internal/router/", "◆ internal/router/router.go", "!node_modules", "!.git")
	a.press("down", "down", "up", "up", "enter")
	eq(t, "text", a.p.Text(), "fix @internal/router/ ")
	eq(t, "sent", len(a.sent), 0)
	a.press("(@notes", "tab", "backspace", ")", "enter")
	eq(t, "sent", a.texts(), `fix @internal/router/ (@"internal/store/my notes.md")`)
	if chips := a.sent[0].Chips; len(chips) != 2 || chips[0].Label != "@internal/router/" {
		t.Errorf("chips: %+v", chips)
	}
	eq(t, "shown", strings.ReplaceAll(a.sent[0].Shown(), "\u00a0", " "), "fix @internal/router/ (@internal/store/my notes.md)")

	a.press("me@rout")
	eq(t, "open within a word", a.p.menu.IsOpen(), false)
}

func TestFilesWith(t *testing.T) {
	t.Parallel()
	names := func(s Source) string {
		var out []string
		err := s.Load(t.Context(), func(items ...Item) {
			for _, it := range items {
				out = append(out, it.Name)
			}
		})
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(out, " ")
	}
	eq(t, "files", names(Files(tree)), ".gitignore README.md cmd/ go.mod internal/ cmd/serve/ internal/router/ internal/store/ cmd/serve/main.go "+
		"internal/router/match.go internal/router/router.go internal/store/my notes.md")
	eq(t, "with those ignored, at the top", names(FilesWith(tree, walk.Options{Skip: walk.Hidden, Omit: func(name string, _ fs.DirEntry) bool {
		return strings.Contains(name, "/")
	}})), "README.md cmd/ go.mod internal/ node_modules/")

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := Files(tree).Load(ctx, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("err: %v", err)
	}
	if err := Files(fstest.MapFS{}).Load(t.Context(), nil); err != nil {
		t.Errorf("empty: %v", err)
	}
}

// What's loaded shows as it comes, and is matched to what's typed meanwhile.
func TestLoad(t *testing.T) {
	t.Parallel()
	more, ended := make(chan []Item), make(chan struct{})
	a := newApp(t)
	a.p.Sources(Source{Trigger: "@", Items: []Item{{Name: "here"}}, Load: func(ctx context.Context, send func(...Item)) error {
		defer close(ended)
		for {
			select {
			case items := <-more:
				send(items...)
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}})
	cmd, _ := a.p.HandleKey(press('@'), a.ui.Frame())
	msgs := make(chan tea.Msg, 100)
	var run func(tea.Cmd)
	run = func(cmd tea.Cmd) {
		if cmd == nil {
			return
		}
		go func() {
			switch msg := cmd().(type) {
			case tea.BatchMsg:
				for _, c := range msg {
					run(c)
				}
			default:
				msgs <- msg
			}
		}()
	}
	run(cmd)
	until := func(n int) {
		t.Helper()
		for a.p.finder.Matches() != n {
			select {
			case msg := <-msgs:
				next, _ := a.p.Update(msg, a.ui.Frame())
				run(next)
			case <-time.After(5 * time.Second):
				t.Fatalf("it has %d, want %d", a.p.finder.Matches(), n)
			}
		}
		a.draw()
	}
	until(1)
	a.has("@here")
	more <- []Item{{Name: "there", Args: []Arg{{Name: "x"}}}, {Name: "other"}}
	until(3)
	a.has("@there <x>", "@other")
	cmd, _ = a.p.HandleKey(press('t'), a.ui.Frame())
	run(cmd)
	until(2)
	cmd, _ = a.p.HandleKey(press('h'), a.ui.Frame())
	run(cmd)
	more <- []Item{{Name: "then"}, {Name: "no"}}
	until(3)
	a.p.HandleKey(keys["tab"], a.ui.Frame())
	eq(t, "text", a.p.Text(), "@then ")
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Error("it's still loading")
	}
}

// The sources can change while the menu is open.
func TestSuggest(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.press("@node")
	eq(t, "open", a.p.menu.IsOpen(), false)
	a.p.Sources(FilesWith(tree, walk.Options{}))
	a.run(a.p.Suggest(a.ui.Frame()))
	a.draw()
	a.has("◆ node_modules/x/index.js")
	a.press("esc")
	eq(t, "open after esc", a.p.menu.IsOpen(), false)
	a.run(a.p.Suggest(a.ui.Frame()))
	eq(t, "open again", a.p.menu.IsOpen(), true)
}

// What a search finds is dropped once something else was typed.
func TestFindLate(t *testing.T) {
	t.Parallel()
	var ctxs []context.Context
	m := New().Sources(Source{Trigger: "@", Find: func(ctx context.Context, typed string) ([]Item, error) {
		ctxs = append(ctxs, ctx)
		if typed == "x" {
			return nil, errors.New("no luck")
		}
		return []Item{{Name: "a" + typed}}, nil
	}})
	search := func(r rune) tea.Cmd {
		cmd, _ := m.HandleKey(press(r), nil)
		return func() tea.Msg {
			for _, c := range cmd().(tea.BatchMsg) {
				if msg, ok := c().(foundMsg); ok {
					return msg
				}
			}
			t.Fatal("no search")
			return nil
		}
	}
	first := search('@')()
	second := search('a')
	eq(t, "canceled", ctxs[0].Err(), context.Canceled)
	m.Update(first, nil)
	eq(t, "rows of the first", m.finder.Matches(), 0)
	m.Update(second(), nil)
	eq(t, "rows of the second", m.finder.Matches(), 1)

	m.SetText("")
	search('@')
	m.Update(search('x')(), nil)
	if s, bad := m.status(); s != "no luck" || !bad {
		t.Errorf("status %q", s)
	}
}

func TestQueue(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.press("one", "enter")
	a.p.SetBusy(true)
	a.press("two", "enter", "three", "enter")
	eq(t, "sent", a.texts(), "one")
	a.has("queued · 2", "1 two", "2 three", "stop esc")

	a.p.SetBusy(false)
	eq(t, "sent", a.texts(), "one|two")
	a.p.SetBusy(true)

	// Up takes the last one back.
	a.press("up")
	eq(t, "text", a.p.Text(), "three")
	eq(t, "queued", len(a.p.Queue()), 0)
	a.press("!", "enter")
	a.p.SetBusy(false)
	eq(t, "sent", a.texts(), "one|two|three!")
	a.p.SetBusy(false)
	eq(t, "sent", len(a.sent), 3)
}

func TestQueueMouse(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.p.SetBusy(true)
	a.press("two", "enter", "three", "enter", "draft")
	a.click("two") // swaps it with the draft
	eq(t, "text", a.p.Text(), "two")
	a.has("1 draft", "2 three")
	a.click("×")
	a.has("queued · 1", "1 three")
}

// A message goes back into the composer with the mode it was sent in, which the program hears of.
func TestQueueMode(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.p.Modes(Mode{Name: "plan"}, Mode{Name: "edit"}).SetBusy(true)
	a.press("two", "enter", "shift+tab", "three", "enter", "up")
	eq(t, "modes", strings.Join(a.modes, " "), "edit")
	a.press("!")
	a.click("two")
	eq(t, "mode", a.p.Mode(), "plan")
	eq(t, "modes", strings.Join(a.modes, " "), "edit plan")
}

func TestStop(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	_, used := a.p.HandleKey(keys["esc"], nil)
	eq(t, "esc used", used, false)

	a.p.SetBusy(true)
	a.press("two", "enter", "/", "esc")
	eq(t, "stops with the menu open", a.stops, 0)
	a.press("esc", "backspace")
	eq(t, "stops", a.stops, 1)
	a.p.SetBusy(false)
	a.has("paused", "send next enter")
	eq(t, "sent", len(a.sent), 0)

	a.press("enter")
	eq(t, "sent", a.texts(), "two")

	// What's sent after a stop goes first, and then the queue goes on.
	a.p.SetBusy(true)
	a.press("three", "enter")
	a.click("stop esc")
	a.p.SetBusy(false)
	a.press("four", "enter")
	a.p.SetBusy(true)
	a.p.SetBusy(false)
	eq(t, "sent", a.texts(), "two|four|three")
}

func TestHistory(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	h := input.NewHistory("/clear")
	a.p.History(h)
	a.press("one", "enter", "draft", "up")
	eq(t, "text", a.p.Text(), "one")
	a.press("up")
	eq(t, "text", a.p.Text(), "/clear")
	eq(t, "open", a.p.menu.IsOpen(), false)
	a.press("down", "down")
	eq(t, "text", a.p.Text(), "draft")
	a.press("up", "enter")
	eq(t, "history", strings.Join(h.Values(), "|"), "/clear|one")
	a.press("up")
	eq(t, "text", a.p.Text(), "one")
}

func TestAttachments(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.p.Attach(Attachment{Name: "a.go", Data: 1}, Attachment{Name: "b.go"}, Attachment{Name: "c\x1b[31m.go"})
	a.has("▣ a.go ×", "▣ c")
	a.click("×")
	a.has("!a.go", "b.go")
	a.press("x", "backspace", "backspace")
	eq(t, "attached", len(a.p.Attachments()), 1)
	a.press("enter")
	eq(t, "sent", a.sent[0].Attachments[0].Name, "b.go")
	eq(t, "attached", len(a.p.Attachments()), 0)
}

func TestModes(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.p.Modes(Mode{Name: "plan"}, Mode{Name: "edit"}, Mode{Name: "auto"}).SetMode("auto")
	a.has("▸ auto")
	a.press("shift+tab", "x")
	a.click("edit")
	eq(t, "modes", strings.Join(a.modes, " "), "plan edit")
	eq(t, "focused", a.p.Focused(), true)
	a.press("enter")
	eq(t, "sent in", a.sent[0].Mode, "edit")
	a.p.Modes(Mode{Name: "ask"}, Mode{Name: "edit"})
	eq(t, "mode", a.p.Mode(), "edit")
	a.p.Modes()
	eq(t, "mode", a.p.Mode(), "")
}

func TestBadge(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	n := 0
	a.p.Badge("sonnet").OnBadge(func() tea.Cmd { n++; return nil })
	a.draw()
	a.press("alt+p")
	a.click("sonnet")
	eq(t, "picked", n, 2)
}

func TestHiddenCharacters(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.paste("fix\u200b it \U000e0041\U000e0042👩\u200d🔧")
	eq(t, "text", a.p.Text(), "fix it 👩\u200d🔧")
	a.has("3 hidden characters removed")
	a.press("!")
	a.has("!hidden")
	a.paste("\u200b") // nothing else in it
	a.has("1 hidden character removed")
}

func TestPaste(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	long := strings.Repeat("line\n", 20)
	a.paste(long)
	a.has("Pasted text")
	a.press("enter")
	eq(t, "text", a.sent[0].Text, strings.TrimSpace(long))
	eq(t, "chips", len(a.sent[0].Chips), 1)

	// It comes back as it was.
	a.p.SetMessage(a.sent[0].Message).SetErr(errors.New("offline"))
	a.has("Pasted text", "offline")
	a.press("x")
	a.has("!offline")
}

func TestInsertChip(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	_, ok := a.p.InsertChip(textedit.Chip{Label: "image 1", Data: 7}, a.ui.Frame())
	eq(t, "inserted", ok, true)
	a.press("enter")
	eq(t, "sent", len(a.sent), 1)
	eq(t, "data", a.sent[0].Chips[0].Data.(int), 7)
}

func TestDisabled(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.p.SetText("x").Disabled(true)
	a.draw()
	a.press("y", "enter")
	eq(t, "text", a.p.Text(), "x")
	eq(t, "sent", len(a.sent), 0)
	a.has("!send")
}

func TestRebind(t *testing.T) {
	t.Parallel()
	km, err := key.NewMap(map[string][]string{"prompt.submit": {"ctrl+j"}, "prompt.newline": {"enter"}})
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(t)
	a.p.Rebind(km)
	a.draw()
	a.press("a", "enter", "b", "ctrl+j")
	eq(t, "sent", a.texts(), "a\nb")
	a.has("enter newline", "send ctrl+j")
}

func TestNewlineHint(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.has("alt+enter newline")
	a.send(tea.KeyboardEnhancementsMsg{Flags: 1})
	a.has("shift+enter newline")
}

func TestCounters(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ text, tokens, characters string }{
		{"", "", ""},
		{"a", "~1 token", "1 character"},
		{"12345678", "~2 tokens", "8 characters"},
		{"日本", "~2 tokens", "2 characters"},
		{"e\u0301", "~2 tokens", "1 character"},
	} {
		eq(t, c.text, Tokens(c.text), c.tokens)
		eq(t, c.text, Characters(c.text), c.characters)
	}
}

// Keys are for the composer's own bindings first.
func TestKeysShown(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.p.SetBusy(true)
	a.draw()
	var ids []string
	for _, scope := range a.ui.Bindings() {
		for _, b := range scope.Bindings {
			ids = append(ids, b.ID)
		}
	}
	for _, id := range []string{"prompt.submit", "prompt.stop", "prompt.newline"} {
		if !slices.Contains(ids, id) {
			t.Errorf("no %s in %v", id, ids)
		}
	}
}

// The composer grows upward from the bottom, and gives way where there's no room.
func TestHeights(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.p.SetBusy(true)
	a.p.SetText("one").Submit()
	a.p.SetText(strings.Repeat("line\n", 30) + "last")
	for h := 20; h >= 3; h-- {
		a.ui.Update(tea.WindowSizeMsg{Width: 40, Height: h})
		got := strings.Split(a.draw(), "\n")
		if len(got) != h || !strings.HasPrefix(got[h-1], "╰") || !strings.Contains(strings.Join(got, "\n"), "last") {
			t.Errorf("%d rows:\n%s", h, strings.Join(got, "\n"))
		}
	}
}

// It draws at any width, down to none, without a panic.
func TestNarrow(t *testing.T) {
	t.Parallel()
	for w := range 30 {
		m := scenes()["look-inset"]()
		m.Look(Boxed)
		bloom.Render(w, 12, m)
		m = scenes()["commands"]()
		bloom.Render(w, 12, m)
	}
}

func TestArgs(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	var asked []string
	a.p.Sources(
		Commands(
			Item{Name: "model", Args: []Arg{
				{Name: "name", Items: []Item{{Name: "opus-5.6"}, {Name: "haiku-5.5"}, {Name: "my own"}}},
				{Name: "effort", Optional: true, From: func(before []string) Source {
					asked = append(asked, strings.Join(before, "+"))
					if before[0] == "haiku-5.5" {
						return Source{} // it has none
					}
					return Source{Title: "effort", Items: []Item{{Name: "low"}, {Name: "high", Detail: "slow"}}}
				}},
			}},
			Item{Name: "open", Args: []Arg{{Name: "file", From: func([]string) Source { return Files(tree) }}, {Name: "why"}}},
			Item{Name: "compact", Args: []Arg{{Name: "focus", Optional: true}}},
		),
	)
	a.press("/mo")
	a.has("/model <name> [effort]")
	a.press("tab")
	a.has("<name>", "opus-5.6", "haiku-5.5")
	a.press("op", "enter")
	eq(t, "text", a.p.Text(), "/model opus-5.6 ")
	a.has("effort", "low", "high", "slow")
	a.press("hi", "enter") // the last one sends it
	eq(t, "sent", a.texts(), "/model opus-5.6 high")
	eq(t, "args", a.sent[0].Command().Args, "opus-5.6 high")

	// What's optional can be left out, and is only taken once it's pointed at.
	a.press("/model my", "tab")
	eq(t, "text", a.p.Text(), `/model "my own" `)
	a.has("effort", "send enter")
	eq(t, "asked with", asked[len(asked)-1], "my own")
	a.press("enter")
	eq(t, "sent", strings.TrimSpace(a.sent[1].Text), `/model "my own"`)
	eq(t, "fields", strings.Join(a.sent[1].Command().Fields(), "|"), "my own")
	a.press("/model opus-5.6 ", "down", "enter")
	eq(t, "sent", a.sent[2].Text, "/model opus-5.6 high")

	// Typed in full, it needs nothing from the menu. Nor does one without suggestions.
	a.press("/model opus-5.6", "enter")
	eq(t, "sent", a.sent[3].Text, "/model opus-5.6")
	a.press("/model haiku-5.5 ")
	eq(t, "open with nothing to suggest", a.p.menuOpen(), false)
	a.press("enter", "/compact", "enter")
	eq(t, "sent", len(a.sent), 6)
	a.press("/compact the ")
	eq(t, "open for any text", a.p.menuOpen(), false)
	a.p.SetText("")

	// Going back to one changes only that.
	a.press("/model opus-5.6 low", "left", "left", "left", "left", "backspace", "backspace", "backspace")
	a.has("opus-5.6")
	a.press("tab")
	eq(t, "text", a.p.Text(), "/model opus-5.6 low")
	a.p.SetText("")

	// An argument can be a chip.
	a.press("/model ")
	a.p.InsertChip(textedit.Chip{Label: "a file", Text: `"my own"`}, nil)
	a.press(" ")
	eq(t, "asked with", asked[len(asked)-1], "my own")
	a.p.SetText("")

	// What's after the caret stays, if it can't be told whether it's part of the argument.
	a.press("/model  keep this")
	for range len(" keep this") {
		a.press("left")
	}
	a.press("\"my", "tab")
	eq(t, "text", a.p.Text(), `/model "my own" keep this`)
	a.p.SetText("")

	// A source such as the files works too, and its directories stay text.
	a.press("/open notes")
	a.has("○", "internal/store/my notes.md")
	a.press("enter")
	eq(t, "text", a.p.Text(), `/open "internal/store/my notes.md" `)
	eq(t, "chips", len(a.p.Editor().Chips()), 0)
	a.p.SetText("")

	// Within a message, enter only takes what was begun.
	a.press("then /model ")
	a.has("opus-5.6")
	a.press("enter")
	eq(t, "sent", strings.TrimSpace(a.sent[6].Text), "then /model")
	a.press("then /model hai", "enter")
	eq(t, "text", a.p.Text(), "then /model haiku-5.5 ")
}

func TestFields(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"":                  "",
		" a  b\n c ":        "a|b|c",
		`"a b" c`:           "a b|c",
		`a"b c`:             `a"b|c`,
		`"not closed yet`:   "not closed yet",
		`"" x`:              "|x",
		"日本 \"é ü\"\u00a0z": "日本|é ü|z",
	} {
		eq(t, fmt.Sprintf("fields of %q", in), strings.Join(Command{Args: in}.Fields(), "|"), want)
	}
}

func TestNote(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.p.SetNote("ctrl+c again\x1b to exit")
	a.has("ctrl+c again␛ to exit", "!newline")
	a.press("x")
	a.has("again")
	a.p.SetNote("")
	a.has("newline", "!again")
}

// A look that names only the mode that's on goes to the next one with a click.
func TestOneMode(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.p.Modes(Mode{Name: "plan"}, Mode{Name: "edit"}, Mode{Name: "auto"})
	for _, look := range []Look{Ruled, Barred, Filled} {
		a.p.Look(look).SetMode("plan")
		a.has("plan", "!edit", "!auto")
		for _, next := range []string{"edit", "auto", "plan"} {
			was := a.p.Mode()
			a.click(was)
			eq(t, look.String()+" after "+was, a.p.Mode(), next)
			a.has(next)
		}
	}
}

func TestLooks(t *testing.T) {
	t.Parallel()
	all := Looks()
	eq(t, "the last look", all[len(all)-1], Filled)
	eq(t, "its name", Filled.String(), "filled")
	eq(t, "one that isn't there", Look(99).String(), "look(99)")
}

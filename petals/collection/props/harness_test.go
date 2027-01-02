// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package props

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/control/dropdown"
	"bloomfx.dev/petals/input"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// harness draws an inspector with a root, and runs its commands the way a program does, in
// the time of a synctest bubble.
type harness struct {
	t       *testing.T
	r       *bloom.Root
	focus   bloom.Focus
	m       *Model
	w, h    int
	out     string
	changes []string // as "key=value", or "-key" for one that was unset
}

// bubble runs fn with a harness that draws m at w×h, with the focus on it.
func bubble(t *testing.T, w, h int, m func() *Model, fn func(hs *harness)) {
	t.Helper()
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		hs := &harness{t: t, m: m(), w: w, h: h}
		hs.r = bloom.New(bloom.WithFocus(&hs.focus))
		hs.m.FocusFrom(&hs.focus).Focus()
		hs.draw()
		defer time.Sleep(time.Hour) // for the timers to end
		fn(hs)
	})
}

func (hs *harness) draw() {
	lines := strings.Split(ansi.Strip(hs.r.Render(hs.w, hs.h, hs.m)), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	hs.out = strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

func (hs *harness) send(msgs ...tea.Msg) {
	for _, msg := range msgs {
		if c, ok := msg.(ChangeMsg); ok {
			for _, c := range c.Changes {
				if c.Unset {
					hs.changes = append(hs.changes, "-"+c.Key)
				} else {
					hs.changes = append(hs.changes, fmt.Sprintf("%s=%v", c.Key, c.Value))
				}
			}
		}
		cmd := hs.r.Update(msg)
		more, _ := hs.m.Update(msg, hs.r.Frame())
		hs.draw()
		hs.run(tea.Batch(cmd, more))
	}
}

// run runs cmd, and handles the messages that it has by now. A timer's comes as time passes,
// when nothing needs it anymore.
func (hs *harness) run(cmd tea.Cmd) {
	var mu sync.Mutex
	var got []tea.Msg
	var start func(cmd tea.Cmd)
	start = func(cmd tea.Cmd) {
		if cmd == nil {
			return
		}
		go func() {
			msg := cmd()
			if batch, ok := msg.(tea.BatchMsg); ok {
				for _, c := range batch {
					start(c)
				}
				return
			}
			mu.Lock()
			defer mu.Unlock()
			got = append(got, msg)
		}()
	}
	start(cmd)
	synctest.Wait()
	mu.Lock()
	msgs := slices.Clone(got)
	mu.Unlock()
	hs.send(slices.DeleteFunc(msgs, func(m tea.Msg) bool { return m == nil })...)
	hs.draw()
}

// press presses each of keys, which are characters or the names of keys.
func (hs *harness) press(keys ...string) {
	for _, k := range keys {
		hs.send(press(k))
	}
}

// typed types each character of s.
func (hs *harness) typed(s string) {
	for _, r := range s {
		hs.press(string(r))
	}
}

func press(k string) tea.KeyPressMsg {
	named := map[string]rune{
		"up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight,
		"home": tea.KeyHome, "end": tea.KeyEnd, "enter": tea.KeyEnter, "esc": tea.KeyEscape,
		"tab": tea.KeyTab, "backspace": tea.KeyBackspace, "space": tea.KeySpace,
	}
	if k == "shift+tab" {
		return tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	}
	if c, ok := strings.CutPrefix(k, "ctrl+"); ok {
		return tea.KeyPressMsg{Code: rune(c[0]), Mod: tea.ModCtrl}
	}
	if code, ok := named[k]; ok {
		return tea.KeyPressMsg{Code: code}
	}
	code, _ := utf8.DecodeRuneInString(k)
	return tea.KeyPressMsg{Code: code, Text: k}
}

// at returns the cell where s starts on screen, on the first line that has line in it.
func (hs *harness) at(line, s string) tea.Mouse {
	hs.t.Helper()
	for y, l := range strings.Split(hs.out, "\n") {
		if !strings.Contains(l, line) {
			continue
		}
		if before, _, ok := strings.Cut(l, s); ok {
			return tea.Mouse{X: ansi.StringWidth(before), Y: y, Button: tea.MouseLeft}
		}
	}
	hs.t.Fatalf("no %q on a line with %q in\n%s", s, line, hs.out)
	return tea.Mouse{}
}

// click clicks s on the line that has line in it.
func (hs *harness) click(line, s string) {
	hs.t.Helper()
	at := hs.at(line, s)
	hs.send(tea.MouseMotionMsg{X: at.X, Y: at.Y}, tea.MouseClickMsg(at), tea.MouseReleaseMsg(at))
}

func (hs *harness) hover(line string) {
	hs.t.Helper()
	at := hs.at(line, line)
	hs.send(tea.MouseMotionMsg{X: at.X, Y: at.Y})
}

func (hs *harness) has(want ...string) {
	hs.t.Helper()
	for _, s := range want {
		if !strings.Contains(hs.out, s) {
			hs.t.Fatalf("no %q in\n%s", s, hs.out)
		}
	}
}

func (hs *harness) hasNot(not ...string) {
	hs.t.Helper()
	for _, s := range not {
		if strings.Contains(hs.out, s) {
			hs.t.Fatalf("%q in\n%s", s, hs.out)
		}
	}
}

// line returns the line that has s in it, without the spaces around it.
func (hs *harness) line(s string) string {
	hs.t.Helper()
	return strings.TrimSpace(strings.Split(hs.out, "\n")[hs.at(s, s).Y])
}

// wantChanges checks what was sent since the last time.
func (hs *harness) wantChanges(want ...string) {
	hs.t.Helper()
	if !slices.Equal(hs.changes, want) {
		hs.t.Fatalf("the changes are %q, want %q\n%s", hs.changes, want, hs.out)
	}
	hs.changes = nil
}

func (hs *harness) wantCursor(want string) {
	hs.t.Helper()
	if got, _ := hs.m.Cursor(); got != want {
		hs.t.Fatalf("the cursor is on %q, want %q\n%s", got, want, hs.out)
	}
}

func (hs *harness) wantValue(key string, want any) {
	hs.t.Helper()
	if got := hs.m.Value(key); got != want {
		hs.t.Fatalf("%s is %v (%T), want %v", key, got, got, want)
	}
}

func (hs *harness) wantModified(want ...string) {
	hs.t.Helper()
	if got := hs.m.Modified(); !slices.Equal(got, want) {
		hs.t.Fatalf("set are %q, want %q", got, want)
	}
}

func (hs *harness) pass(d time.Duration) { time.Sleep(d); hs.draw() }

// config is what the settings of [editor] are bound to.
type config struct {
	Tab      int
	Spaces   bool
	Wrap     string
	Language string
	Save     string
	Exclude  string
	Contrast int
	Size     *int // nil while it isn't set
}

func options(values ...string) []control.Option[string] {
	out := make([]control.Option[string], len(values))
	for i, v := range values {
		out[i] = control.Option[string]{Label: v, Value: v}
	}
	return out
}

// editor returns settings with each kind of control, as the file {"tab": 2, "wrap": "off"}
// has them. The latter is the default.
func editor(c *config) *Model {
	*c = config{Tab: 2, Spaces: true, Wrap: "off", Save: "off", Exclude: "dist", Contrast: 50}
	file := map[string]bool{"tab": true, "wrap": true}
	return New(
		Category("Editor",
			Setting("tab", "Tab size", input.NewNumber().Min(1).Max(8)).Bind(&c.Tab).Default(4).
				Help("How many columns a tab takes."),
			Setting("spaces", "Insert spaces", control.NewSwitch("")).Bind(&c.Spaces).Default(true).
				Help("Insert spaces when tab is pressed."),
			Setting("wrap", "Word wrap", control.NewChoice(options("off", "window", "column")...).Look(control.Cycle)).
				Bind(&c.Wrap).Default("off").Help("Where a long line goes on."),
			Category("Language",
				Setting("lang", "Server", input.NewText()).Bind(&c.Language).Default("").
					Help("The command that starts it."),
			),
		).Help("How text is typed."),
		Category("Files",
			Setting("save", "Auto save", dropdown.New(
				dropdown.Option[string]{Label: "off", Value: "off"},
				dropdown.Option[string]{Label: "after a delay", Value: "delay"},
			)).Bind(&c.Save).Default("off").Help("When a file is saved by itself."),
			Setting("exclude", "Exclude", input.NewText()).Bind(&c.Exclude).Default("dist").Terms("ignore hide").
				Help("What's left out of the tree."),
		),
		Category("Looks",
			Setting("contrast", "Contrast", control.NewSlider()).Bind(&c.Contrast).Default(50).
				Help("How much the text stands out."),
			Setting("size", "Font size", input.NewNumber().Min(6).Max(40)).Bind(&c.Size).Default(12).
				Help("How tall the text is."),
		),
	).IsSet(func(key string) bool { return file[key] })
}

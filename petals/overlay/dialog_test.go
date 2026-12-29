// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package overlay

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/input"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"getsteep.dev/steep/snapshot"
	"github.com/charmbracelet/x/ansi"
)

// desk is a w×h screen of a focusable node "page" with a dialog over it. A
// Root routes its keys and the mouse.
type desk struct {
	t     *testing.T
	ui    *bloom.Root
	focus bloom.Focus
	d     []*Dialog // the outermost is last
	w, h  int
	sent  []tea.Msg // the messages of the dialogs' commands
}

// newDesk returns a desk with the focus on its page, and ds over it. Nothing
// moves on it, so a frame shows a dialog at once.
func newDesk(t *testing.T, w, h int, ds ...*Dialog) *desk {
	t.Helper()
	s := &desk{t: t, d: ds, w: w, h: h}
	theme := style.New(style.Default().Palette(), style.WithMotion(anim.Off))
	s.ui = bloom.New(bloom.WithFocus(&s.focus), bloom.WithTheme(theme))
	for _, d := range ds {
		d.Focus(&s.focus)
	}
	s.focus.Set("page")
	s.draw()
	return s
}

func (s *desk) draw() string {
	page := bloom.Child(bloom.Column(bloom.Fill(bloom.Text("page").ID("page").Focusable())))
	for _, d := range s.d {
		page = d.Attach(page)
	}
	return trimmed(s.ui.Render(s.w, s.h, page))
}

// run runs cmd, keeps what it sends, and draws the next frame.
func (s *desk) run(cmd tea.Cmd) {
	s.collect(cmd)
	s.draw()
}

func (s *desk) collect(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case nil:
	case tea.BatchMsg:
		for _, c := range msg {
			s.collect(c)
		}
	case AnswerMsg:
		s.sent = append(s.sent, msg)
	}
}

func (s *desk) send(msg tea.Msg) {
	cmds := []tea.Cmd{s.ui.Update(msg)}
	for _, d := range s.d {
		cmd, _ := d.Update(msg, s.ui.Frame())
		cmds = append(cmds, cmd)
	}
	s.run(tea.Batch(cmds...))
}

// press presses each of keys, which are names such as "enter", or letters.
func (s *desk) press(keys ...string) {
	for _, k := range keys {
		s.send(keyPress(k))
	}
}

func (s *desk) write(text string) {
	for _, r := range text {
		s.send(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

// answers returns the answers sent since the last call.
func (s *desk) answers() []AnswerMsg {
	var out []AnswerMsg
	for _, m := range s.sent {
		out = append(out, m.(AnswerMsg))
	}
	s.sent = nil
	return out
}

func (s *desk) wantFocus(id bloom.ID) {
	s.t.Helper()
	if got := s.focus.Current(); got != id {
		s.t.Errorf("the focus is on %q, want %q", got, id)
	}
}

func keyPress(k string) tea.KeyPressMsg {
	switch k {
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	case "shift+tab":
		return tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	case "left":
		return tea.KeyPressMsg{Code: tea.KeyLeft}
	case "right":
		return tea.KeyPressMsg{Code: tea.KeyRight}
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "pgup":
		return tea.KeyPressMsg{Code: tea.KeyPgUp}
	case "pgdown":
		return tea.KeyPressMsg{Code: tea.KeyPgDown}
	case "backspace":
		return tea.KeyPressMsg{Code: tea.KeyBackspace}
	}
	return tea.KeyPressMsg{Code: rune(k[0]), Text: k}
}

// trimmed returns s without its styles or the spaces at the ends of its lines.
func trimmed(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n")
}

var (
	yes = key.Register(key.New("test.yes", "yes", "y"))
	no  = key.New("test.no", "no", "n")
)

func confirm() *Dialog {
	return NewDialog(nil, "Discard changes?").Text("Unsaved edits.").Action("Discard", yes, nil)
}

func TestDialogAnswers(t *testing.T) {
	t.Parallel()

	threeWay := func() *Dialog {
		return NewDialog(nil, "Save?").Action("Don't save", no, nil).Action("Save", yes, nil)
	}
	alert := func() *Dialog { return NewDialog(nil, "Done").Text("All of it.") }
	danger := func() *Dialog { return confirm().Tone(style.Danger) }
	for _, tt := range []struct {
		name string
		d    *Dialog
		keys []string
		want string // the action, or "" for backing out
	}{
		{"its key", confirm(), []string{"y"}, "Discard"},
		{"esc", confirm(), []string{"esc"}, ""},
		{"enter on the main action", confirm(), []string{"enter"}, "Discard"},
		{"enter where it does harm", danger(), []string{"enter"}, ""},
		{"right and enter", danger(), []string{"right", "enter"}, "Discard"},
		{"right stops at the end", danger(), []string{"right", "right", "enter"}, "Discard"},
		{"tab goes around", danger(), []string{"tab", "tab", "enter"}, ""},
		{"second of three", threeWay(), []string{"left", "enter"}, "Don't save"},
		{"key of the second", threeWay(), []string{"n"}, "Don't save"},
		{"alert", alert(), []string{"enter"}, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s := newDesk(t, 50, 12, tt.d)
			s.run(tt.d.Open())
			if s.focus.Scope() != tt.d.ID() {
				t.Error("the dialog didn't take the focus")
			}
			s.press(tt.keys...)
			if got, want := s.answers(), []AnswerMsg{{ID: tt.d.ID(), Action: tt.want}}; !slices.Equal(got, want) {
				t.Errorf("answers %+v, want %+v", got, want)
			}
			if tt.d.IsOpen() || strings.Contains(s.draw(), "╭") {
				t.Error("the dialog is still open")
			}
			s.wantFocus("page")
		})
	}
}

func TestDialogActionRuns(t *testing.T) {
	t.Parallel()

	var got []string
	d := NewDialog(nil, "Sure?").
		Action("Go", yes, func(a AnswerMsg) tea.Cmd { got = append(got, a.Action); return nil }).
		OnCancel(func() tea.Cmd { got = append(got, "canceled"); return nil })
	s := newDesk(t, 40, 10, d)
	s.run(d.Open())
	s.press("y")
	s.run(d.Open())
	s.press("esc")
	if want := []string{"Go", "canceled"}; !slices.Equal(got, want) {
		t.Errorf("ran %v, want %v", got, want)
	}
	if a := s.answers(); a != nil {
		t.Errorf("sent %v, though both have a function", a)
	}

	// Pressing a button again, before the next frame, answers only once.
	s.run(d.Open())
	b := d.Buttons()[1]
	b.Press()
	b.Press()
	d.Buttons()[0].Press()
	if len(got) != 3 {
		t.Errorf("a closed dialog answered: %v", got)
	}

	// Close says nothing.
	s.run(d.Open())
	s.run(d.Close())
	if len(got) != 3 || d.IsOpen() {
		t.Errorf("after Close: ran %v, open %v", got, d.IsOpen())
	}
	s.wantFocus("page")
}

func TestDialogDismiss(t *testing.T) {
	t.Parallel()

	var asked []Reason
	d := confirm().OnDismiss(func(r Reason) bool { asked = append(asked, r); return r == Escape })
	s := newDesk(t, 40, 10, d)
	click := func(x, y int) {
		s.send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
		s.send(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
	}
	s.run(d.Open())
	click(0, 0)
	if !d.IsOpen() {
		t.Error("a click outside closed it, though OnDismiss said no")
	}
	// A click in the dialog isn't one outside.
	r, _ := s.ui.Frame().Rect(d.ID())
	click(r.Min.X+2, r.Min.Y+1)
	s.press("esc")
	if d.IsOpen() || !slices.Equal(asked, []Reason{ClickOutside, Escape}) {
		t.Errorf("open %v, asked %v", d.IsOpen(), asked)
	}

	// The button always closes it.
	s.run(d.OnDismiss(func(Reason) bool { return false }).Open())
	r, _ = s.ui.Frame().Rect(d.Buttons()[0].ID())
	click(r.Min.X+1, r.Min.Y)
	if d.IsOpen() {
		t.Error("the button that backs out didn't close it")
	}

	s.run(d.OnDismiss(nil).Open())
	click(0, 0)
	if d.IsOpen() {
		t.Error("a click outside didn't close it")
	}
}

func TestDialogInput(t *testing.T) {
	t.Parallel()

	in := input.NewText().Validate(func(v string) error {
		if v == "taken" {
			return errors.New("already taken")
		}
		return nil
	})
	d := NewDialog(nil, "Rename").Input(in).Action("Rename", key.Binding{}, nil)
	s := newDesk(t, 50, 12, d)
	in.SetValue("take")
	s.run(d.Open())
	s.wantFocus(in.ID())
	s.write("n")
	s.press("enter")
	if out := s.draw(); !d.IsOpen() || !strings.Contains(out, "already taken") {
		t.Errorf("an invalid value was accepted, or its error isn't shown:\n%s", out)
	}
	// The button checks it too, and gives the focus back to the input.
	s.press("tab", "tab", "enter")
	if !d.IsOpen() {
		t.Error("the button accepted an invalid value")
	}
	s.wantFocus(in.ID())
	s.write("2")
	s.press("enter")
	if got, want := s.answers(), []AnswerMsg{{ID: d.ID(), Action: "Rename", Value: "taken2"}}; !slices.Equal(got, want) {
		t.Errorf("answers %+v, want %+v", got, want)
	}

	// An error from last time is gone, and backing out has no value.
	in.SetValue("taken")
	s.run(d.Open())
	s.press("enter", "esc")
	s.run(d.Open())
	if out := s.draw(); strings.Contains(out, "already") {
		t.Errorf("opened with an old error:\n%s", out)
	}
	s.press("esc")
	if got := s.answers(); len(got) != 2 || got[1] != (AnswerMsg{ID: d.ID()}) {
		t.Errorf("backing out sent %+v", got)
	}
}

func TestDialogRequire(t *testing.T) {
	t.Parallel()

	d := NewDialog(nil, "Delete?").Tone(style.Danger).Require("prod").Action("Delete", key.Binding{}, nil)
	s := newDesk(t, 50, 12, d)
	s.run(d.Open())
	if out := s.draw(); !strings.Contains(out, "Type prod to confirm.") {
		t.Errorf("it doesn't say what to type:\n%s", out)
	}
	s.press("enter")
	s.write("pro")
	s.press("enter")
	if out := s.draw(); !d.IsOpen() || !strings.Contains(out, "doesn't match yet") {
		t.Errorf("accepted part of it, or didn't say so:\n%s", out)
	}
	s.write("X")
	if out := s.draw(); !strings.Contains(out, "✗ doesn't match") {
		t.Errorf("didn't say that it doesn't match:\n%s", out)
	}

	// It's typed anew each time.
	s.press("esc")
	s.answers()
	s.run(d.Open())
	s.write("prod")
	if out := s.draw(); strings.Contains(out, "match") {
		t.Errorf("a match isn't recognized:\n%s", out)
	}
	s.press("enter")
	if got, want := s.answers(), []AnswerMsg{{ID: d.ID(), Action: "Delete", Value: "prod"}}; !slices.Equal(got, want) {
		t.Errorf("answers %+v, want %+v", got, want)
	}

	// The text to type can change while the button is on screen.
	d.Require("")
	s.run(d.Open())
	if d.Buttons()[1].IsDisabled() || strings.Contains(s.draw(), "Type") {
		t.Error("it still asks for the name")
	}
}

func TestDialogScrolls(t *testing.T) {
	t.Parallel()

	lines := make([]string, 20)
	for i := range lines {
		lines[i] = "line " + string(rune('a'+i))
	}
	d := NewDialog(nil, "News").Text(strings.Join(lines, "\n"))
	s := newDesk(t, 40, 12, d)
	s.run(d.Open())
	has := func(want ...string) {
		t.Helper()
		out := s.draw()
		for _, w := range want {
			if !strings.Contains(out, w) {
				t.Errorf("%q isn't in sight:\n%s", w, out)
			}
		}
	}
	has("line a", "Close", "News", "┃")
	s.press("down")
	if strings.Contains(s.draw(), "line a") {
		t.Error("down didn't scroll")
	}
	s.press("pgdown", "pgdown", "pgdown", "pgdown", "pgdown", "pgdown")
	has("line t")
	// It doesn't go past the end, so one step back shows.
	s.press("up")
	has("line s")
	if strings.Contains(s.draw(), "line t") {
		t.Error("up from the end didn't scroll")
	}
	s.press("down")

	// In a taller screen the end stays at the bottom, and all of it can fit.
	s.h = 16
	has("line t", "line m")
	s.h = 40
	has("line a", "line t")
	if strings.Contains(s.draw(), "┃") {
		t.Error("a scrollbar shows, though everything fits")
	}

	// It starts at the top each time. The wheel scrolls it.
	s.h = 12
	s.run(d.Close())
	s.run(d.Open())
	has("line a")
	r, _ := s.ui.Frame().Rect(d.ID())
	s.send(tea.MouseWheelMsg{X: r.Min.X + 4, Y: r.Min.Y + 3, Button: tea.MouseWheelDown})
	has("line d")
}

// TestDialogScrollsUnpadded checks that the end of the text can be scrolled to
// in a box without padding, where the scrollbar takes a column from the text.
func TestDialogScrollsUnpadded(t *testing.T) {
	t.Parallel()

	d := NewDialog(nil, "News").Text(strings.Repeat(strings.Repeat("x", 38)+" ", 8)+"the end").Max(40, 8)
	d.StylesFunc(func(sc style.Scope) DialogStyles {
		st := DefaultDialogStyles(sc)
		st.Box = st.Box.Padding(0)
		return st
	})
	s := newDesk(t, 60, 12, d)
	s.run(d.Open())
	for range 10 {
		s.press("pgdown")
	}
	if out := s.draw(); !strings.Contains(out, "the end") {
		t.Errorf("the end is out of reach:\n%s", out)
	}
}

// TestDialogBodyFocus checks that a node in the body scrolls into sight when
// it gets the focus.
func TestDialogBodyFocus(t *testing.T) {
	t.Parallel()

	rows := make([]bloom.Child, 12)
	for i := range rows {
		rows[i] = bloom.Text("row " + string(rune('a'+i))).ID(bloom.ID("row-" + string(rune('a'+i)))).Focusable()
	}
	d := NewDialog(nil, "Pick").Body(bloom.Column(rows...)).Action("OK", yes, nil)
	s := newDesk(t, 40, 11, d)
	s.run(d.Open())
	s.wantFocus(d.Buttons()[1].ID())
	s.press("tab")
	s.wantFocus("row-a")
	for range 11 {
		s.press("tab")
	}
	s.wantFocus("row-l")
	if out := s.draw(); !strings.Contains(out, "row l") {
		t.Errorf("the row with the focus is out of sight:\n%s", out)
	}
}

// TestDialogBodyFocusedFirst checks that a node of the body that gets the focus
// right after the dialog opens, before a frame shows it, scrolls into sight.
func TestDialogBodyFocusedFirst(t *testing.T) {
	t.Parallel()

	d := NewDialog(nil, "Terms").Text(strings.Repeat("line\n", 20)).Body(bloom.Text("I agree").ID("agree").Focusable())
	s := newDesk(t, 40, 11, d)
	cmd := d.Open()
	s.focus.Set("agree")
	d.Update(nil, s.ui.Frame())
	s.run(cmd)
	s.send(nil)
	if out := s.draw(); !strings.Contains(out, "I agree") {
		t.Errorf("the node with the focus is out of sight:\n%s", out)
	}
}

// BenchmarkDialogText draws a dialog with a long text, which mustn't be wrapped
// again for every frame.
func BenchmarkDialogText(b *testing.B) {
	d := NewDialog(nil, "News").Text(strings.Repeat("Deploys start twice as fast as before. ", 1000))
	d.Open()
	ui := bloom.New()
	for b.Loop() {
		ui.Render(120, 40, d.Attach(bloom.Text("page")))
	}
}

func TestDialogsStack(t *testing.T) {
	t.Parallel()

	over := NewDialog(nil, "Overwrite?").Action("Overwrite", yes, nil)
	under := NewDialog(nil, "Save?").KeepOpen(true).Action("Save", yes, func(AnswerMsg) tea.Cmd { return over.Open() })
	s := newDesk(t, 50, 14, under, over)
	s.run(under.Open())
	s.press("y")
	if !under.IsOpen() || !over.IsOpen() || s.focus.Scope() != over.ID() {
		t.Fatalf("open: %v and %v, with the focus in %q", under.IsOpen(), over.IsOpen(), s.focus.Scope())
	}
	// Esc closes the top one only, and the focus goes back to what opened it.
	s.press("esc")
	if !under.IsOpen() || over.IsOpen() {
		t.Error("esc didn't close only the top dialog")
	}
	s.wantFocus(under.Buttons()[1].ID())

	// The one under it can close first. The focus then stays in the top one,
	// and goes back to the page after that.
	s.press("y")
	s.run(under.Close())
	if s.focus.Scope() != over.ID() {
		t.Errorf("closing the lower dialog moved the focus to %q", s.focus.Current())
	}
	s.press("esc")
	s.wantFocus("page")
	if n := len(s.focus.Scopes()); n != 0 {
		t.Errorf("%d scopes left", n)
	}
}

func TestDialogKeepOpen(t *testing.T) {
	t.Parallel()

	var d *Dialog
	runs := 0
	d = NewDialog(nil, "Delete?").KeepOpen(true).Action("Delete", yes, func(AnswerMsg) tea.Cmd {
		runs++
		d.Buttons()[1].SetLoading(true)
		return nil
	})
	s := newDesk(t, 40, 10, d)
	s.run(d.Open())
	s.press("y", "y", "enter")
	if !d.IsOpen() || runs != 1 {
		t.Errorf("open %v after %d runs, want it open after 1", d.IsOpen(), runs)
	}
}

// TestDialogHandleKey checks a program that gives the dialog its keys itself.
func TestDialogHandleKey(t *testing.T) {
	t.Parallel()

	d := NewDialog(nil, "Delete?").Require("ab").Action("Delete", yes, nil)
	frame := bloom.Solve(40, 12, d.Attach(bloom.Text("page")))
	if _, used := d.HandleKey(keyPress("esc"), frame); used {
		t.Error("a closed dialog used a key")
	}
	d.Open()
	frame = bloom.Solve(40, 12, d.Attach(bloom.Text("page")))
	for _, k := range []string{"a", "b"} {
		if _, used := d.HandleKey(keyPress(k), frame); !used {
			t.Errorf("%s wasn't typed", k)
		}
	}
	cmd, used := d.HandleKey(keyPress("enter"), frame)
	if !used || cmd == nil || d.IsOpen() {
		t.Fatalf("enter: used %v, open %v", used, d.IsOpen())
	}
}

// TestDialogRebind checks that a new key works and shows on the buttons.
func TestDialogRebind(t *testing.T) {
	t.Parallel()

	km, err := key.NewMap(map[string][]string{"dialog.close": {"q"}, "test.yes": {"z"}})
	if err != nil {
		t.Fatal(err)
	}
	// It reaches the actions that are added after it.
	d := NewDialog(nil, "Discard?").Rebind(km).Action("Discard", yes, nil)
	s := newDesk(t, 40, 10, d)
	s.run(d.Open())
	if out := s.draw(); !strings.Contains(out, "Cancel q") {
		t.Errorf("the button doesn't show the new key:\n%s", out)
	}
	s.press("esc")
	if !d.IsOpen() {
		t.Error("the old key still works")
	}
	s.press("q")
	if d.IsOpen() {
		t.Error("the new key doesn't work")
	}
	s.answers()
	s.run(d.Open())
	s.press("y", "z")
	if got := s.answers(); len(got) != 1 || got[0].Action != "Discard" || d.IsOpen() {
		t.Errorf("the action's new key sent %+v", got)
	}
}

// TestDialogButtonStyles checks that a button keeps the look that a program
// gives it, while the dialog is used.
func TestDialogButtonStyles(t *testing.T) {
	t.Parallel()

	d := NewDialog(nil, "Delete?").Require("ab").Action("Delete", key.Binding{}, nil)
	d.Buttons()[1].StylesFunc(func(sc style.Scope) control.ButtonStyles {
		st := control.ButtonStylesFor(sc, style.Danger, style.Solid)
		st.Open, st.Close = "<", ">"
		return st
	})
	s := newDesk(t, 50, 12, d)
	s.run(d.Open())
	s.write("ab")
	if out := s.draw(); !strings.Contains(out, "<") {
		t.Errorf("the button lost its look:\n%s", out)
	}
}

func TestDialogFrames(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("Deploys start twice as fast as before. ", 8)
	dialogs := map[string]func() *Dialog{
		"confirm": func() *Dialog {
			return confirm().Text("Unsaved edits in 3 files.").Detail("This can't be undone.").Tone(style.Warning)
		},
		"alert": func() *Dialog { return NewDialog(nil, "What's new").Text(long) },
		"prompt": func() *Dialog {
			return NewDialog(nil, "Rename file").Detail("New name for config.yaml").
				Input(input.NewText().SetValue("settings.yaml")).Action("Rename", key.Binding{}, nil)
		},
		"typed": func() *Dialog {
			return NewDialog(nil, "Delete service?").Tone(style.Danger).Text("Its volumes will be gone too.").
				Require("payments-prod").Action("Delete", key.Binding{}, nil)
		},
		"three": func() *Dialog {
			return NewDialog(nil, "Save before you quit? It takes a moment").
				Action("Don't save", no, nil).Action("Save", yes, nil)
		},
	}
	sizes := map[string][2]int{"wide": {64, 14}, "narrow": {30, 14}, "short": {48, 7}}
	palettes := map[string]style.Palette{
		"truecolor": style.Derive(style.Colors{
			Bg: lipgloss.Color("#1a1b26"), Fg: lipgloss.Color("#c0caf5"), Paint: true,
		}, style.DepthTrue),
		"16":      style.Derive(style.Colors{}, style.Depth16),
		"nocolor": style.Derive(style.Colors{}, style.DepthNone),
	}
	for name, dialog := range dialogs {
		for size, at := range sizes {
			for depth, palette := range palettes {
				if size != "wide" && depth != "truecolor" {
					continue
				}
				t.Run(name+"-"+size+"-"+depth, func(t *testing.T) {
					t.Parallel()
					d := dialog()
					s := newDesk(t, at[0], at[1], d)
					s.ui.SetTheme(style.New(palette, style.WithMotion(anim.Off)))
					s.run(d.Open())
					if name == "typed" {
						s.write("payx")
					}
					page := bloom.Text(strings.Repeat("The page under it. ", 60))
					snapshot.RequireEqual(t, s.ui.Render(s.w, s.h, d.Attach(page)))
				})
			}
		}
	}
}

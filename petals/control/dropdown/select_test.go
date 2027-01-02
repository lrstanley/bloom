// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package dropdown

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/internal/typeahead"
	tea "charm.land/bubbletea/v2"
)

func TestValue(t *testing.T) {
	t.Parallel()

	s := New(regions()...)
	if v, ok := s.Value(); ok || v != "" || s.Index() != -1 {
		t.Fatalf("new select has %q, %v, at %d; want nothing", v, ok, s.Index())
	}
	if !s.SetValue("eu-west-3") || s.Index() != 2 {
		t.Fatalf("SetValue(eu-west-3) is at %d, want 2", s.Index())
	}
	if s.SetValue("nowhere") || s.Index() != 2 {
		t.Fatalf("SetValue of no option changed the value to %d", s.Index())
	}
	// The program can pick a disabled option, although the user can't.
	if !s.SetValue("ap-northeast-2") {
		t.Fatal("SetValue of a disabled option failed")
	}
	s.SetValue("eu-west-1")

	// SetOptions keeps the value if one of the new options has it.
	s.SetOptions(regions()[:2]...)
	if v, _ := s.Value(); v != "eu-west-1" {
		t.Fatalf("value after SetOptions is %q, want eu-west-1", v)
	}
	s.SetOptions(regions()[2:]...)
	if _, ok := s.Value(); ok {
		t.Fatal("value kept after SetOptions without it")
	}
	s.Select(0).Clear()
	if s.Index() != -1 {
		t.Fatalf("Clear left %d", s.Index())
	}
}

func TestPickWithKeys(t *testing.T) {
	t.Parallel()

	s := New(regions()...).Preview(true)
	s.SetValue("eu-central-1")
	r := newRig(s, 40, 16, 1)

	r.key("enter")
	if !s.IsOpen() {
		t.Fatal("enter didn't open the menu")
	}
	if got := r.take(); len(got) != 0 {
		t.Fatalf("opening sent %v", got)
	}
	// Down previews Paris in the field and sends a PreviewMsg for the page.
	r.key("down")
	if got := r.take(); len(got) != 1 || got[0] != (PreviewMsg[string]{ID: s.ID(), Index: 2, Value: "eu-west-3"}) {
		t.Fatalf("down sent %v, want a preview of Paris", got)
	}
	if out := r.draw(); !strings.Contains(strings.Split(out, "\n")[1], "Paris") {
		t.Fatalf("field doesn't preview Paris:\n%s", out)
	}
	if v, _ := s.Value(); v != "eu-central-1" {
		t.Fatalf("previewing changed the value to %q", v)
	}

	// Enter picks Paris and closes the menu.
	r.key("enter")
	if s.IsOpen() {
		t.Fatal("enter didn't close the menu")
	}
	if got := r.take(); len(got) != 1 || got[0] != (ChangeMsg[string]{ID: s.ID(), Index: 2, Value: "eu-west-3", Text: "Paris"}) {
		t.Fatalf("enter sent %v, want a change to Paris", got)
	}
}

func TestEscRestores(t *testing.T) {
	t.Parallel()

	s := New(regions()...).Preview(true)
	s.SetValue("eu-central-1")
	r := newRig(s, 40, 16, 1)
	r.key("enter").key("down").key("down")
	r.take()
	if out := r.draw(); !strings.Contains(out, "esc restores") {
		t.Fatalf("a preview doesn't say how to restore:\n%s", out)
	}

	r.key("esc")
	if s.IsOpen() {
		t.Fatal("esc didn't close the menu")
	}
	want := PreviewMsg[string]{ID: s.ID(), Index: 1, Value: "eu-central-1", Restored: true}
	if got := r.take(); len(got) != 1 || got[0] != want {
		t.Fatalf("esc sent %v, want %v", got, want)
	}
	if v, _ := s.Value(); v != "eu-central-1" {
		t.Fatalf("value after esc is %q", v)
	}
	if out := r.draw(); !strings.Contains(out, "Frankfurt") {
		t.Fatalf("field doesn't show Frankfurt again:\n%s", out)
	}
}

func TestPreviewOff(t *testing.T) {
	t.Parallel()

	// Previewing is off by default. The field then keeps the value
	// picked, no PreviewMsg is sent, and the menu doesn't say how to put
	// the value back.
	s := New(regions()...)
	s.SetValue("eu-central-1")
	r := newRig(s, 40, 16, 1)
	r.key("enter").key("down")
	if got := r.take(); len(got) != 0 {
		t.Fatalf("preview off sent %v", got)
	}
	out := r.draw()
	if line := strings.Split(out, "\n")[1]; !strings.Contains(line, "Frankfurt") {
		t.Fatalf("preview off shows %q in the field", line)
	}
	if strings.Contains(out, "restores") {
		t.Fatalf("preview off says how to restore:\n%s", out)
	}
	r.key("esc")
	if got := r.take(); len(got) != 0 {
		t.Fatalf("closing with preview off sent %v", got)
	}
}

func TestNothingPicked(t *testing.T) {
	t.Parallel()

	// When the menu opens with nothing picked, the cursor is on the first
	// option. The field keeps the placeholder until the cursor moves.
	s := New(regions()...).Placeholder("Pick a region")
	r := newRig(s, 40, 16, 1)
	r.key("enter")
	if line := strings.Split(r.draw(), "\n")[1]; !strings.Contains(line, "Pick a region") {
		t.Fatalf("field on opening shows %q", line)
	}
	r.key("enter")
	if v, _ := s.Value(); v != "eu-west-1" {
		t.Fatalf("enter picked %q, want the first option", v)
	}
}

func TestTypeaheadNothingPicked(t *testing.T) {
	t.Parallel()

	// With nothing picked, the first letter finds the first option that
	// starts with it. That can be the option the cursor is on when the
	// menu opens.
	s := New(
		Option[string]{Value: "apple", Label: "Apple"},
		Option[string]{Value: "avocado", Label: "Avocado"},
		Option[string]{Value: "cherry", Label: "Cherry"},
	)
	r := newRig(s, 40, 8, 1)
	r.key("a")
	if i := s.cursor(); i != 0 {
		t.Fatalf("a moved the cursor to %d, want Apple", i)
	}
}

func TestClosedElsewhereRestores(t *testing.T) {
	t.Parallel()

	// If something other than the select's keys or Close closes the menu,
	// the next message the select handles puts back the value it previewed.
	for name, closeMenu := range map[string]func(*Select[string]){
		"blur":    func(s *Select[string]) { s.Blur() },
		"options": func(s *Select[string]) { s.SetOptions(regions()...) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := New(regions()...).Preview(true)
			s.SetValue("eu-central-1")
			r := newRig(s, 40, 16, 1)
			r.key("enter").key("down")
			r.take()
			closeMenu(s)
			cmd, _ := s.Update(nil, r.ui.Frame())
			r.run(cmd)
			want := PreviewMsg[string]{ID: s.ID(), Index: 1, Value: "eu-central-1", Restored: true}
			if got := r.take(); len(got) != 1 || got[0] != want {
				t.Fatalf("closing sent %v, want %v", got, want)
			}
		})
	}
}

func TestTypeahead(t *testing.T) {
	t.Parallel()

	s := New(regions()...)
	s.SetValue("eu-west-1")
	r := newRig(s, 40, 16, 1)

	// A letter opens the menu and moves the cursor to the option it starts.
	r.key("p")
	if !s.IsOpen() {
		t.Fatal("a letter didn't open the menu")
	}
	if i := s.cursor(); i != 2 {
		t.Fatalf("p moved the cursor to %d, want Paris", i)
	}
	if out := r.draw(); !strings.Contains(out, "─ p ─") {
		t.Fatalf("what's typed isn't on the menu's edge:\n%s", out)
	}
	// Another letter narrows the search from there. If nothing matches, the
	// cursor stays.
	r.key("a").key("z")
	if i := s.cursor(); i != 2 {
		t.Fatalf("paz moved the cursor to %d", i)
	}
	// After the wait, typing starts over. It passes over the
	// disabled option.
	s.typed = typeahead.Buffer{}
	r.key("s")
	if i := s.cursor(); i != 2 {
		t.Fatalf("s moved the cursor to %d, onto the disabled Seoul", i)
	}
}

func TestTypeaheadSpace(t *testing.T) {
	t.Parallel()

	s := New(
		Option[string]{Value: "nj", Label: "New Jersey"},
		Option[string]{Value: "ny", Label: "New York"},
	)
	r := newRig(s, 40, 8, 1)
	r.key("n").key("e").key("w").key("space").key("y")
	if !s.IsOpen() {
		t.Fatal("space while typing picked")
	}
	if i := s.cursor(); i != 1 {
		t.Fatalf(`"new y" moved the cursor to %d, want New York`, i)
	}
	// Once typing has stopped, space picks.
	s.typed = typeahead.Buffer{}
	r.key("space")
	if v, _ := s.Value(); v != "ny" || s.IsOpen() {
		t.Fatalf("space picked %q, open %v", v, s.IsOpen())
	}
}

func TestTypeaheadPasses(t *testing.T) {
	t.Parallel()

	// While the menu is closed, a letter that no option starts with is left
	// to the program, for example for its own keys. While it's open, the
	// menu takes the letter.
	s := New(regions()...)
	r := newRig(s, 40, 16, 1)
	if _, used := r.ui.Key(press("x")); used || s.IsOpen() {
		t.Fatalf("x, which starts no option, was used: open %v", s.IsOpen())
	}
	r.key("enter")
	if _, used := r.ui.Key(press("x")); !used || !s.IsOpen() {
		t.Fatalf("x in the open menu used %v, open %v", used, s.IsOpen())
	}
}

func TestTypeaheadOff(t *testing.T) {
	t.Parallel()

	s := New(regions()...).Typeahead(false)
	r := newRig(s, 40, 16, 1)
	r.key("p")
	if s.IsOpen() {
		t.Fatal("a letter opened a select without typeahead")
	}
}

func TestClear(t *testing.T) {
	t.Parallel()

	s := New(regions()...).Clearable(true)
	s.SetValue("eu-west-1")
	r := newRig(s, 40, 16, 1)
	if line := strings.Split(r.draw(), "\n")[1]; !strings.Contains(line, "×") {
		t.Fatalf("clearable field has no clear button: %q", line)
	}
	r.key("backspace")
	if _, ok := s.Value(); ok {
		t.Fatal("backspace didn't clear")
	}
	if got := r.take(); len(got) != 1 || got[0] != (ChangeMsg[string]{ID: s.ID(), Index: -1}) {
		t.Fatalf("clearing sent %v", got)
	}
	if line := strings.Split(r.draw(), "\n")[1]; strings.Contains(line, "×") {
		t.Fatalf("empty field shows the clear button: %q", line)
	}

	// Backspace does nothing in a select that isn't clearable.
	s.Clearable(false).SetValue("eu-west-1")
	r.key("backspace")
	if _, ok := s.Value(); !ok {
		t.Fatal("backspace cleared a select that isn't clearable")
	}
}

func TestRequired(t *testing.T) {
	t.Parallel()

	s := New(regions()...).Required(true)
	if !errors.Is(s.Err(), ErrRequired) || s.ShowsErr() {
		t.Fatalf("required select: err %v, shows %v", s.Err(), s.ShowsErr())
	}
	if !errors.Is(s.Check(), ErrRequired) || !s.ShowsErr() {
		t.Fatal("Check didn't show the error")
	}
	r := newRig(s, 40, 16, 1)
	if out := r.draw(); !strings.Contains(out, "required") {
		t.Fatalf("error not shown:\n%s", out)
	}
	s.SetValue("eu-west-1")
	if s.Err() != nil || s.ShowsErr() {
		t.Fatal("picked, the select is still invalid")
	}
}

func TestStatusBlocks(t *testing.T) {
	t.Parallel()

	at := time.Unix(0, 0)
	s := New(regions()...).Status(feedback.Denied, "needs a paid plan")
	s.now = func() time.Time { return at }
	s.SetValue("eu-west-1")
	r := newRig(s, 40, 16, 1)
	if !s.Focused() {
		t.Fatal("a select whose status blocks it can't take focus")
	}
	r.key("enter")
	if s.IsOpen() {
		t.Fatal("enter opened a select its status blocks")
	}
	if !s.pinned() {
		t.Fatal("enter didn't show why")
	}
	r.key("d")
	if s.IsOpen() {
		t.Fatal("typing opened a select its status blocks")
	}
	at = at.Add(3 * time.Second)
	if s.pinned() {
		t.Fatal("why still shows after a while")
	}
	if out := r.draw(); !strings.Contains(out, "⊘") || strings.Contains(out, "▾") {
		t.Fatalf("status isn't marked in place of the arrow:\n%s", out)
	}
}

func TestDisabled(t *testing.T) {
	t.Parallel()

	s := New(regions()...)
	r := newRig(s, 40, 16, 1)
	s.Disabled(true)
	if s.Focused() || s.Focus() != nil || s.Focused() {
		t.Fatal("disabled select has focus")
	}
	s.Open()
	if s.IsOpen() {
		t.Fatal("disabled select opened")
	}
	r.key("enter")
	if s.IsOpen() {
		t.Fatal("enter opened a disabled select")
	}
}

func TestFocusLeaves(t *testing.T) {
	t.Parallel()

	// Tab moves the focus out of the select. That closes the menu and puts
	// back the value it previewed.
	s := New(regions()...).Preview(true)
	s.SetValue("eu-west-1")
	r := newRig(s, 40, 16, 1)
	other := bloom.ID("other")
	r.key("enter").key("down")
	r.take()
	r.focus.Set(other)
	r.run(func() tea.Msg { return nil })
	cmd, _ := s.Update(nil, r.ui.Frame())
	r.run(cmd)
	if s.IsOpen() {
		t.Fatal("the menu stayed open as the focus left")
	}
	want := PreviewMsg[string]{ID: s.ID(), Index: 0, Value: "eu-west-1", Restored: true}
	if got := r.take(); len(got) != 1 || got[0] != want {
		t.Fatalf("focus leaving sent %v, want %v", got, want)
	}
}

func TestOwnKeys(t *testing.T) {
	t.Parallel()

	// A program that routes keys itself passes them to HandleKey.
	s := New(regions()...)
	s.SetValue("eu-west-1")
	s.Styles(still(s.st()))
	r := bloom.New()
	draw := func() { r.Render(40, 16, bloom.Column(bloom.Fixed(1, s), bloom.Fill(nil))) }
	draw()
	send := func(k string) tea.Cmd {
		cmd, used := s.HandleKey(press(k), r.Frame())
		if !used {
			t.Fatalf("HandleKey didn't use %s", k)
		}
		draw()
		return cmd
	}
	send("enter")
	send("down")
	cmd := send("enter")
	if v, _ := s.Value(); v != "eu-central-1" || s.IsOpen() {
		t.Fatalf("keys through HandleKey picked %q, open %v", v, s.IsOpen())
	}
	if msgs := flatten(cmd); !slices.Contains(msgs, tea.Msg(ChangeMsg[string]{ID: s.ID(), Index: 1, Value: "eu-central-1", Text: "Frankfurt"})) {
		t.Fatalf("pick sent %v", msgs)
	}
	send("enter")
	send("esc")
	if s.IsOpen() {
		t.Fatal("esc through HandleKey didn't close")
	}
	if _, used := s.HandleKey(press("tab"), r.Frame()); used {
		t.Fatal("HandleKey used tab")
	}
}

// flatten runs cmd and the commands of any batch in it, and returns
// their messages.
func flatten(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	if b, ok := msg.(tea.BatchMsg); ok {
		var out []tea.Msg
		for _, c := range b {
			out = append(out, flatten(c)...)
		}
		return out
	}
	return []tea.Msg{msg}
}

func TestRebind(t *testing.T) {
	t.Parallel()

	km, err := key.NewMap(map[string][]string{
		"select.open":         {"o"},
		"collection.activate": {"p"},
	})
	if err != nil {
		t.Fatal(err)
	}
	s := New(regions()...).Rebind(km)
	r := newRig(s, 40, 16, 1)
	r.key("enter")
	if s.IsOpen() {
		t.Fatal("enter opened the menu after it was rebound")
	}
	s.Typeahead(false)
	r.key("o")
	if !s.IsOpen() {
		t.Fatal("the rebound key didn't open the menu")
	}
	r.key("down").key("p")
	if v, _ := s.Value(); v != "eu-central-1" {
		t.Fatalf("the rebound pick picked %q", v)
	}
}

func TestCallbacks(t *testing.T) {
	t.Parallel()

	var changed []int
	var previewed []int
	s := New(regions()...).
		OnChange(func(m ChangeMsg[string]) tea.Cmd { changed = append(changed, m.Index); return nil }).
		OnPreview(func(m PreviewMsg[string]) tea.Cmd { previewed = append(previewed, m.Index); return nil })
	r := newRig(s, 40, 16, 1)
	r.key("enter").key("down").key("enter")
	if !slices.Equal(changed, []int{1}) || !slices.Equal(previewed, []int{1}) {
		t.Fatalf("changed %v, previewed %v", changed, previewed)
	}
	if got := r.take(); len(got) != 0 {
		t.Fatalf("with callbacks, the select sent %v", got)
	}
}

func TestLabelFromValue(t *testing.T) {
	t.Parallel()

	// An option without a label gets its value as its label. The slice the
	// caller passed isn't changed.
	opts := []Option[int]{{Value: 8080}, {Value: 443, Label: "https"}}
	s := New(opts...)
	if got := s.opts[0].Label + "," + s.opts[1].Label; got != "8080,https" {
		t.Errorf("select labels = %q", got)
	}
	if opts[0].Label != "" {
		t.Errorf("options given changed: %+v", opts[0])
	}
	c := NewCombo(opts...).Recent(1).SetRecent(Option[int]{Value: 22})
	c.SetValue(8080)
	if c.Text() != "8080" || c.RecentOptions()[0].Label != "22" {
		t.Errorf("combo text %q, recent %+v", c.Text(), c.RecentOptions())
	}
}

// A menu that closes gives the focus back to the field, which Blur takes it from.
func TestBlurOpen(t *testing.T) {
	t.Parallel()

	r := newRig(New(regions()...), 40, 16, 1)
	r.key("enter")
	if !r.s.IsOpen() {
		t.Fatal("the menu didn't open")
	}
	r.s.Blur()
	if r.s.IsOpen() || !r.focus.Current().IsZero() {
		t.Fatalf("open %v, with the focus on %q", r.s.IsOpen(), r.focus.Current())
	}
}

// StepBy passes over what can't be picked, and stops at the ends.
func TestStepBy(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ from, n, want int }{
		{0, 1, 2},
		{2, -1, 0},
		{0, 9, 3},
		{3, 1, 3},
		{0, -1, 0},
		{3, -2, 0},
		{-1, 1, 0},
		{-1, -1, 3},
		{2, 0, 2},
	} {
		sent := 0
		m := New(Option[string]{Value: "a"}, Option[string]{Value: "b", Disabled: true}, Option[string]{Value: "c"}, Option[string]{Value: "d"}).
			Select(tt.from).OnChange(func(ChangeMsg[string]) tea.Cmd { sent++; return nil })
		m.StepBy(tt.n)
		want := 0
		if tt.want != tt.from {
			want = 1
		}
		if m.Index() != tt.want || sent != want {
			t.Errorf("%d from %d is %d, sent %d times, want %d", tt.n, tt.from, m.Index(), sent, tt.want)
		}
	}
	m := New(Option[int]{Value: 1}, Option[int]{Value: 2}).Select(0).Status(feedback.Denied, "")
	m.StepBy(1)
	if m.Index() != 0 {
		t.Error("it stepped while it is denied")
	}
}

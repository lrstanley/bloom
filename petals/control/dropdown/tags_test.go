// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package dropdown

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/overlay"
	tea "charm.land/bubbletea/v2"
)

// topics returns the options for the tests of tags.
func topics() []Option[string] {
	return []Option[string]{
		{Value: "lipgloss", Detail: "4,102"},
		{Value: "lipgloss-v2", Detail: "310"},
		{Value: "lipgloss-table", Detail: "58"},
		{Value: "golang", Label: "Go", Detail: "98,200"},
	}
}

var errSpaces = errors.New("no spaces allowed")

func noSpaces(s string) error {
	if strings.Contains(s, " ") {
		return errSpaces
	}
	return nil
}

// tagsRig is a field for tags in a Root. sent holds the messages it sent.
type tagsRig struct {
	t     *testing.T
	ui    *bloom.Root
	focus *bloom.Focus
	m     *Tags
	w, h  int
	sent  []tea.Msg
}

func newTagsRig(t *testing.T, m *Tags, w, h int) *tagsRig {
	t.Helper()
	fc := &bloom.Focus{}
	r := &tagsRig{t: t, ui: bloom.New(bloom.WithFocus(fc)), focus: fc, m: m, w: w, h: h}
	st := m.styles.Get()
	st.ComboStyles = stillCombo(st.ComboStyles)
	m.FocusFrom(fc).Styles(st)
	m.combo.LoadDelay(0)
	m.Focus()
	r.draw()
	return r
}

func (r *tagsRig) frame() string {
	return r.ui.Render(r.w, r.h, bloom.Column(bloom.Auto(r.m), bloom.Fill(nil)))
}

func (r *tagsRig) draw() string { return screen(r.frame()) }

// keys presses each of ks, which is a key or text to type.
func (r *tagsRig) keys(ks ...string) *tagsRig {
	for _, k := range ks {
		presses := []tea.KeyPressMsg{press(k)}
		switch k {
		case "left":
			presses[0] = tea.KeyPressMsg{Code: tea.KeyLeft}
		case "right":
			presses[0] = tea.KeyPressMsg{Code: tea.KeyRight}
		case "delete":
			presses[0] = tea.KeyPressMsg{Code: tea.KeyDelete}
		case "enter", "esc", "down", "up", "backspace", "tab":
		default:
			presses = presses[:0]
			for _, c := range k {
				presses = append(presses, press(string(c)))
			}
		}
		for _, p := range presses {
			cmd, _ := r.ui.Key(p)
			r.run(cmd)
			r.update(nil)
			r.draw()
		}
	}
	return r
}

func (r *tagsRig) update(msg tea.Msg) {
	cmd, _ := r.m.Update(msg, r.ui.Frame())
	r.run(cmd)
}

func (r *tagsRig) paste(s string) *tagsRig {
	r.update(tea.PasteMsg{Content: s})
	r.draw()
	return r
}

func (r *tagsRig) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		for _, c := range msg {
			r.run(c)
		}
	case overlay.ClosedMsg, loadMsg, loadedMsg[string]:
		r.update(msg)
	case TagsChangeMsg, TagsSubmitMsg:
		r.sent = append(r.sent, msg)
	}
}

// want checks the tags, with "," between them, and what's typed.
func (r *tagsRig) want(tags, text string) *tagsRig {
	r.t.Helper()
	if got := strings.Join(r.m.Value(), ","); got != tags || r.m.Text() != text {
		r.t.Fatalf("tags %q with %q typed, want %q with %q", got, r.m.Text(), tags, text)
	}
	return r
}

// notice checks the line under the field.
func (r *tagsRig) notice(s string) *tagsRig {
	r.t.Helper()
	if r.m.notice != s {
		r.t.Fatalf("notice %q, want %q", r.m.notice, s)
	}
	return r
}

// changes checks how many times the tags changed since it was last called.
func (r *tagsRig) changes(n int) *tagsRig {
	r.t.Helper()
	if len(r.sent) != n {
		r.t.Fatalf("sent %v, want %d messages", r.sent, n)
	}
	if n > 0 {
		if msg, ok := r.sent[n-1].(TagsChangeMsg); ok && (msg.ID != r.m.ID() || !slices.Equal(msg.Value, r.m.Value())) {
			r.t.Fatalf("sent %v, want the tags %v", msg, r.m.Value())
		}
	}
	r.sent = nil
	return r
}

func TestTagsAdd(t *testing.T) {
	t.Parallel()

	r := newTagsRig(t, NewTags(topics()...), 40, 12)
	r.keys("tui", "enter").want("tui", "").changes(1)
	r.keys("cli,").want("tui,cli", "").changes(1)
	// Space around a tag isn't part of it, and a separator alone does nothing.
	r.keys(" bubble tea ,").want("tui,cli,bubble tea", "").changes(1)
	r.keys(",").want("tui,cli,bubble tea", "").changes(0)
	// The label of an option adds the option, in any case.
	r.keys("GO", "enter").want("tui,cli,bubble tea,golang", "").changes(1)
	// A separator before other text leaves that text in the input.
	r.keys("ab", "left", ",").want("tui,cli,bubble tea,golang,a", "b").changes(1)
	if at := r.m.combo.in.Editor().Cursor(); at.Col != 0 {
		t.Errorf("caret at %v, want it before the text", at)
	}
}

func TestTagsSeparators(t *testing.T) {
	t.Parallel()

	r := newTagsRig(t, NewTags().Separators("; "), 40, 6)
	r.keys("a b;c,d ").want("a,b,c,d", "")
	r = newTagsRig(t, NewTags().Separators(""), 40, 6)
	r.keys("a,b").want("", "a,b").paste("c,d\ne").want("a,bc,d,e", "")
}

func TestTagsPick(t *testing.T) {
	t.Parallel()

	r := newTagsRig(t, NewTags(topics()...), 40, 12)
	// Enter takes the text until the cursor moves onto a suggestion.
	r.keys("lip", "enter").want("lip", "").changes(1)
	r.keys("lip", "down", "enter").want("lip,lipgloss-v2", "").changes(1)
	if r.m.IsOpen() {
		t.Error("the menu is open after a pick")
	}
	// Tab takes the ghost text.
	r.keys("lipg", "tab").want("lip,lipgloss-v2,lipgloss", "").changes(1)
	// The menu leaves out what was added.
	got := r.keys("down").draw()
	if strings.Contains(got, "310") || strings.Contains(got, "4,102") || !strings.Contains(got, "58") {
		t.Errorf("want only the options left:\n%s", got)
	}
	// Free text that matches nothing needs no menu to say so.
	r.keys("zzz")
	if r.m.IsOpen() {
		t.Error("the menu is open with nothing in it")
	}
}

func TestTagsRecent(t *testing.T) {
	t.Parallel()

	m := NewTags(topics()...)
	m.Combo().Recent(2).SetRecent(topics()[0])
	r := newTagsRig(t, m, 40, 12)
	if got := r.keys("down").draw(); !strings.Contains(got, "Recent") {
		t.Errorf("no recent options:\n%s", got)
	}
	if got := r.keys("enter").want("lipgloss", "").keys("down").draw(); strings.Contains(got, "Recent") {
		t.Errorf("a heading with nothing under it:\n%s", got)
	}
}

func TestTagsStrict(t *testing.T) {
	t.Parallel()

	r := newTagsRig(t, NewTags(topics()...).Strict(true), 40, 12)
	r.keys("lip", "enter").want("lipgloss", "").changes(1)
	if got := r.keys("zzz").draw(); !strings.Contains(got, "No matches") {
		t.Errorf("the menu doesn't say that nothing matches:\n%s", got)
	}
	r.keys("enter").want("lipgloss", "zzz").notice(`"zzz" isn't one of the options`).changes(0)
	r.keys(",").want("lipgloss", "zzz").notice(`"zzz" isn't one of the options`)
	r.focus.Set("other")
	r.update(nil)
	r.want("lipgloss", "").notice("").changes(0)
}

func TestTagsDuplicate(t *testing.T) {
	t.Parallel()

	r := newTagsRig(t, NewTags(), 40, 6)
	r.keys("ana,Ana,").want("ana", "").notice(`"Ana" is already added`).changes(1)
	r.keys("b").notice("")
	r.m.SetValue([]string{"a", " A ", "", "b\nc"})
	r.want("a,b c", "").changes(0)
}

func TestTagsMax(t *testing.T) {
	t.Parallel()

	r := newTagsRig(t, NewTags(topics()...).Max(2).Counter(true), 40, 12)
	r.keys("a,b,").want("a,b", "").changes(2)
	r.keys("c").want("a,b", "").notice("no more than 2")
	r.keys("down")
	if r.m.IsOpen() {
		t.Error("the menu is open with no room for a tag")
	}
	r.paste("c").want("a,b", "").notice("no more than 2")
	// A tag can still be edited.
	r.keys("backspace").want("a", "b").keys("c", "enter").want("a,bc", "").changes(2)
	r.keys("left", "delete").want("a", "").changes(1)
	r.paste("x,y,z").want("a,x", "").notice("no more than 2").changes(1)

	// What's left in the input after the last tag opens no menu.
	r.m.SetValue([]string{"a"})
	r.keys("b", "g", "left", ",").want("a,b", "g").keys("o")
	if r.m.IsOpen() {
		t.Error("the menu is open for text with no room for a tag")
	}
}

func TestTagsPaste(t *testing.T) {
	t.Parallel()

	r := newTagsRig(t, NewTags(), 40, 6)
	r.paste("one").want("", "one").changes(0)
	r.paste(",two, one two,,\nthree\r\n").want("one,two,one two,three", "").changes(1)
	r.paste("\nfour\n").want("one,two,one two,three", "four").changes(0)
	// A clipboard that the input didn't ask for isn't its own.
	if _, used := r.m.Update(tea.ClipboardMsg{Content: "a,b"}, r.ui.Frame()); used {
		t.Error("used a clipboard it didn't ask for")
	}
}

func TestTagsEditLast(t *testing.T) {
	t.Parallel()

	r := newTagsRig(t, NewTags().SetValue([]string{"a", "b", "cd"}), 40, 6)
	r.keys("backspace").want("a,b", "cd").changes(1)
	r.keys("x", "esc").want("a,b,cd", "").changes(1)
	// Once its text is gone, the next one takes the tag before.
	r.keys("backspace", "backspace", "backspace").want("a,b", "").changes(1)
	r.keys("backspace").want("a", "b").keys("esc").want("a,b", "").changes(2)
	// An edit that leaves no text removes the tag.
	r.keys("backspace", "backspace", "enter").want("a", "").changes(1)
	r.keys("backspace", "backspace", "backspace").want("", "")
}

func TestTagsSelect(t *testing.T) {
	t.Parallel()

	r := newTagsRig(t, NewTags().SetValue([]string{"a", "b", "c", "d"}), 40, 6)
	r.keys("left", "left", "left", "delete").want("a,c,d", "").changes(1)
	// The tag after the one removed is selected.
	r.keys("backspace").want("a,d", "").keys("right", "delete").want("a,d", "")
	r.changes(1)
	// Edited in its place, among the others.
	r.keys("left", "left", "enter").want("d", "a").changes(1)
	r.keys("b,").want("ab,d", "").changes(1)
	r.keys("left", "left", "enter", "x", "esc").want("ab,d", "").changes(2)
	// Typing goes to the input, whatever is selected.
	r.keys("left", "z").want("ab,d", "z").keys("enter").want("ab,d,z", "")
	r.keys("left", "esc", "delete").want("ab,d,z", "")
}

func TestTagsSelectAroundEdit(t *testing.T) {
	t.Parallel()

	// With the text of an edit gone, left and right go through the tags on
	// both sides of the input.
	r := newTagsRig(t, NewTags().SetValue([]string{"a", "b", "c"}), 40, 6)
	r.keys("left", "left", "enter", "backspace").want("a,c", "")
	r.keys("right")
	if r.m.sel != 1 {
		t.Fatalf("tag %d selected, want the one after the input", r.m.sel)
	}
	r.keys("left")
	if r.m.sel != -1 {
		t.Fatalf("tag %d selected, want the input", r.m.sel)
	}
	r.keys("left", "enter").want("c", "a")
	r.keys("enter").want("a,c", "")
}

func TestTagsLeave(t *testing.T) {
	t.Parallel()

	r := newTagsRig(t, NewTags(topics()...), 40, 12)
	r.keys("lip")
	r.focus.Set("other")
	r.update(nil)
	r.want("lip", "").changes(1)
	if r.m.IsOpen() {
		t.Error("the menu is open without the focus")
	}
	// A duplicate is dropped, and nothing says so once the focus left.
	r.m.Focus()
	r.update(nil)
	r.keys("LIP")
	r.run(r.m.Blur())
	r.want("lip", "").notice("").changes(0)
}

func TestTagsStrictLeavesEdit(t *testing.T) {
	t.Parallel()

	r := newTagsRig(t, NewTags(topics()...).Strict(true).SetValue([]string{"lipgloss"}), 40, 12)
	r.keys("backspace", "backspace").want("", "lipglos")
	r.run(r.m.Blur())
	r.want("lipgloss", "")
}

// An edit that can't be a tag keeps the one that's edited.
func TestTagsRejectedEdit(t *testing.T) {
	t.Parallel()

	ab := func() *tagsRig { return newTagsRig(t, NewTags().SetValue([]string{"a", "b"}), 40, 6) }
	blur := func(r *tagsRig) *tagsRig { r.run(r.m.Blur()); return r }

	// A duplicate stays in the input, and leaving puts back what was there.
	dup := ab().keys("backspace", "backspace", "a", "enter").want("a", "a").notice(`"a" is already added`)
	dup.keys("esc").want("a,b", "")
	ab().keys("backspace", "backspace", "a", ",").want("a", "a")
	blur(ab().keys("backspace", "backspace", "a")).want("a,b", "")

	strict := NewTags(topics()...).Strict(true).SetValue([]string{"lipgloss"})
	newTagsRig(t, strict, 40, 12).keys("backspace").paste("x,y").want("lipgloss", "")

	// Text that didn't change is fine, though no option has it as its label.
	value := NewTags(Option[string]{Label: "Go", Value: "golang"}).Strict(true).SetValue([]string{"golang"})
	newTagsRig(t, value, 40, 12).keys("backspace", "enter").want("golang", "")

	// So is an edit where there are more tags than there can be.
	over := func() *tagsRig { return newTagsRig(t, NewTags().Max(2).SetValue([]string{"a", "b", "c"}), 40, 6) }
	over().keys("backspace", "enter").want("a,b,c", "")
	over().keys("backspace", "backspace", "d", "enter").want("a,b,d", "").keys("e").want("a,b,d", "")
	blur(over().keys("backspace")).want("a,b,c", "")
}

func TestTagsValidate(t *testing.T) {
	t.Parallel()

	r := newTagsRig(t, NewTags().Validate(noSpaces), 44, 6)
	r.keys("a", "enter")
	if r.m.Err() != nil || r.m.ShowsErr() {
		t.Fatalf("error %v", r.m.Err())
	}
	r.keys("bubble tea,").changes(2)
	if err := r.m.Err(); !errors.Is(err, errSpaces) || err.Error() != `"bubble tea": no spaces allowed` || !r.m.ShowsErr() {
		t.Fatalf("error %v, shown %v", err, r.m.ShowsErr())
	}
	// Enter with nothing typed submits, but not while a tag is invalid.
	r.keys("enter").changes(0).keys("backspace", "backspace", "backspace", "backspace", "backspace", "enter").changes(2)
	if r.m.ShowsErr() {
		t.Fatalf("still shows %v", r.m.Err())
	}
	r.keys("enter").want("a,bubble", "")
	if len(r.sent) != 1 {
		t.Fatalf("sent %v, want a submit", r.sent)
	}
	if msg, ok := r.sent[0].(TagsSubmitMsg); !ok || !slices.Equal(msg.Value, r.m.Value()) {
		t.Errorf("sent %v, want a submit of the tags", r.sent)
	}
	// Tags that the program sets don't show their error until a check.
	m := NewTags().Validate(noSpaces).SetValue([]string{"a b"})
	if m.Err() == nil || m.ShowsErr() || m.Check() == nil || !m.ShowsErr() {
		t.Errorf("error %v, shown %v", m.Err(), m.ShowsErr())
	}
}

func TestTagsRequired(t *testing.T) {
	t.Parallel()

	r := newTagsRig(t, NewTags().Required(true), 40, 6)
	r.keys("enter")
	if !errors.Is(r.m.Err(), ErrRequired) || !r.m.ShowsErr() || len(r.sent) != 0 {
		t.Fatalf("error %v, shown %v, sent %v", r.m.Err(), r.m.ShowsErr(), r.sent)
	}
	r.keys("a", "enter")
	r.m.SetErr(errSpaces)
	if !r.m.ShowsErr() || !errors.Is(r.m.Err(), errSpaces) {
		t.Fatalf("error %v", r.m.Err())
	}
	r.keys("b", "enter")
	if r.m.Err() != nil {
		t.Errorf("error %v after the tags changed", r.m.Err())
	}
}

func TestTagsDisabled(t *testing.T) {
	t.Parallel()

	r := newTagsRig(t, NewTags().SetValue([]string{"a"}).Disabled(true), 40, 6)
	if got := r.keys("backspace", "b").want("a", "").draw(); strings.Contains(got, "×") {
		t.Errorf("a tag of a disabled field can be removed:\n%s", got)
	}
}

func TestTagsRebind(t *testing.T) {
	t.Parallel()

	km := DefaultTagsKeyMap()
	km.Add = key.New("tags.add", "add", "tab")
	r := newTagsRig(t, NewTags().KeyMap(km), 40, 6)
	r.keys("a", "tab").want("a", "")
}

func TestTagsHandlers(t *testing.T) {
	t.Parallel()

	var changed, submitted []string
	m := NewTags().
		OnChange(func(msg TagsChangeMsg) tea.Cmd { changed = msg.Value; return nil }).
		OnSubmit(func(msg TagsSubmitMsg) tea.Cmd { submitted = msg.Value; return nil })
	r := newTagsRig(t, m, 40, 6)
	r.keys("a", "enter", "enter").changes(0)
	if !slices.Equal(changed, []string{"a"}) || !slices.Equal(submitted, []string{"a"}) {
		t.Errorf("changed to %v, submitted %v", changed, submitted)
	}
	// Without a Root, keys reach the field through HandleKey.
	own := NewTags()
	own.Focus()
	for _, k := range []string{"x", "enter"} {
		if _, used := own.HandleKey(press(k), nil); !used {
			t.Errorf("didn't use %s", k)
		}
	}
	if !slices.Equal(own.Value(), []string{"x"}) {
		t.Errorf("tags %v", own.Value())
	}
}

// Every line is as wide as the field, and no tag is lost, whatever its width.
func TestTagsWraps(t *testing.T) {
	t.Parallel()

	m := NewTags().Look(Boxed).SetValue([]string{"one", "a-tag-that-is-wider-than-the-field", "日本語", "two"})
	r := newTagsRig(t, m, 24, 12)
	got := r.draw()
	for _, s := range []string{"one", "a-tag-that", "…", "日本語", "two"} {
		if !strings.Contains(got, s) {
			t.Errorf("no %q in\n%s", s, got)
		}
	}
	for w := 1; w < 60; w++ {
		r.w = w
		r.draw()
	}
	_ = bloom.Render(0, 0, m)
}

// A menu that closes gives the focus back to the field, which Blur takes it from.
func TestTagsBlurOpen(t *testing.T) {
	t.Parallel()

	for name, leave := range map[string]func(*tagsRig){
		"blur":     func(r *tagsRig) { r.run(r.m.Blur()) },
		"disabled": func(r *tagsRig) { r.m.Disabled(true) },
	} {
		r := newTagsRig(t, NewTags(topics()...), 40, 16)
		r.keys("g")
		r.draw()
		if !r.m.IsOpen() {
			t.Fatal("the menu didn't open")
		}
		leave(r)
		if r.m.IsOpen() || !r.focus.Current().IsZero() {
			t.Errorf("%s: open %v, with the focus on %q", name, r.m.IsOpen(), r.focus.Current())
		}
	}
}

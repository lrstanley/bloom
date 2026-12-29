// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package dropdown

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/feedback"
	tea "charm.land/bubbletea/v2"
)

// parts returns the options for the tests of a multi-select.
func parts() []Option[string] {
	return []Option[string]{
		{Value: "api"},
		{Value: "web"},
		{Value: "worker"},
		{Value: "cron"},
		{Value: "db"},
		{Value: "cache"},
		{Value: "billing"},
	}
}

// multiRig is a multi-select in a Root. sent holds the values it sent.
type multiRig struct {
	t    *testing.T
	ui   *bloom.Root
	m    *MultiSelect[string]
	w, h int
	sent [][]string
}

func newMultiRig(t *testing.T, m *MultiSelect[string], w, h int) *multiRig {
	t.Helper()
	fc := &bloom.Focus{}
	r := &multiRig{t: t, ui: bloom.New(bloom.WithFocus(fc)), m: m, w: w, h: h}
	st := m.styles.Get()
	st.Float.Open, st.Float.Close = style.Transition{}, style.Transition{}
	m.FocusFrom(fc).Styles(st)
	m.after = func(time.Duration) tea.Cmd { return nil }
	m.Focus()
	r.draw()
	return r
}

func (r *multiRig) frame() string {
	return r.ui.Render(r.w, r.h, bloom.Column(bloom.Auto(r.m), bloom.Fill(nil)))
}

func (r *multiRig) draw() string { return screen(r.frame()) }

// keys presses each of ks, which is a key or text to type.
func (r *multiRig) keys(ks ...string) *multiRig {
	named := map[string]tea.KeyPressMsg{
		"left": {Code: tea.KeyLeft}, "right": {Code: tea.KeyRight},
		"home": {Code: tea.KeyHome}, "end": {Code: tea.KeyEnd}, "delete": {Code: tea.KeyDelete},
		"ctrl+a": {Code: 'a', Mod: tea.ModCtrl}, "ctrl+x": {Code: 'x', Mod: tea.ModCtrl},
		"shift+down": {Code: tea.KeyDown, Mod: tea.ModShift}, "shift+up": {Code: tea.KeyUp, Mod: tea.ModShift},
	}
	for _, k := range ks {
		var presses []tea.KeyPressMsg
		if p, ok := named[k]; ok {
			presses = append(presses, p)
		} else if slices.Contains([]string{"enter", "esc", "down", "up", "backspace", "tab", "space"}, k) {
			presses = append(presses, press(k))
		} else {
			for _, c := range k {
				if c == ' ' {
					presses = append(presses, press("space"))
					continue
				}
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

func (r *multiRig) update(msg tea.Msg) {
	cmd, _ := r.m.Update(msg, r.ui.Frame())
	r.run(cmd)
}

func (r *multiRig) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case nil:
	case tea.BatchMsg:
		for _, c := range msg {
			r.run(c)
		}
	case MultiChangeMsg[string]:
		if msg.ID != r.m.ID() {
			r.t.Errorf("message from %q, want %q", msg.ID, r.m.ID())
		}
		r.sent = append(r.sent, msg.Value)
	default:
		r.update(msg)
	}
}

// want checks what's picked, and how many changes were sent since the last call.
func (r *multiRig) want(sent int, value string) *multiRig {
	r.t.Helper()
	if got := strings.Join(r.m.Value(), " "); got != value {
		r.t.Fatalf("picked %q, want %q\n%s", got, value, r.draw())
	}
	if len(r.sent) != sent {
		r.t.Fatalf("sent %q, want %d changes", r.sent, sent)
	}
	if sent > 0 && !slices.Equal(r.sent[sent-1], r.m.Value()) {
		r.t.Fatalf("sent %q last, want %q", r.sent[sent-1], value)
	}
	r.sent = nil
	return r
}

func (r *multiRig) has(texts ...string) *multiRig {
	r.t.Helper()
	out := r.draw()
	for _, s := range texts {
		if !strings.Contains(out, s) {
			r.t.Fatalf("no %q in:\n%s", s, out)
		}
	}
	return r
}

func (r *multiRig) hasNot(texts ...string) *multiRig {
	r.t.Helper()
	out := r.draw()
	for _, s := range texts {
		if strings.Contains(out, s) {
			r.t.Fatalf("%q in:\n%s", s, out)
		}
	}
	return r
}

func TestMultiPick(t *testing.T) {
	t.Parallel()

	// The menu stays open while the user picks, with space or enter. What's
	// picked is in the order of the options.
	r := newMultiRig(t, NewMultiSelect(parts()...), 40, 16)
	r.has("Choose…").keys("enter").has("[ ] api", "0 picked").want(0, "")
	r.keys("down", "down", "space").want(1, "worker").has("[x] worker")
	r.keys("up", "up", "enter").want(1, "api worker").has("2 picked")
	r.keys("enter").want(1, "worker")
	if !r.m.IsOpen() {
		t.Fatal("picking closed the menu")
	}
	// Esc closes it, and keeps what's picked. The cursor then starts at the
	// first option picked.
	r.keys("esc").want(0, "worker").hasNot("[x]")
	r.keys("down", "space").want(1, "")
}

func TestMultiSearch(t *testing.T) {
	t.Parallel()

	r := newMultiRig(t, NewMultiSelect(parts()...), 40, 16)
	// On a closed field, a letter that an option starts with opens the menu and is
	// typed there. Others are left to the program.
	r.keys("x")
	if r.m.IsOpen() {
		t.Fatal("x opened the menu, although no option starts with it")
	}
	r.keys("wo").has("⌕ wo", "worker").hasNot("[ ] api", "[ ] web")
	// A pick leaves the rows as they are, and the next letter starts over.
	r.keys("space").want(1, "worker").has("[x] worker").hasNot("[ ] api")
	r.keys("cr").has("⌕ cr", "cron").keys("enter").want(1, "worker cron")
	r.keys("zz").has("No matches").keys("enter", "space").want(0, "worker cron")
	// Opening the menu again starts with an empty search.
	r.keys("esc", "enter").has("filter…", "[ ] api")
}

func TestMultiSearchSpace(t *testing.T) {
	t.Parallel()

	// A space is typed while it still matches an option, and picks otherwise.
	r := newMultiRig(t, NewMultiSelect(
		Option[string]{Value: "New York"}, Option[string]{Value: "New Jersey"}, Option[string]{Value: "Newark"},
	), 40, 12)
	r.keys("new").has("enter toggle").keys(" j").has("⌕ new j", "New Jersey", "space toggle").hasNot("Newark").want(0, "")
	r.keys("space").want(1, "New Jersey")
	r.keys("newa").keys("space").want(1, "New Jersey Newark")
}

func TestMultiSearchCaret(t *testing.T) {
	t.Parallel()

	// Home and end go to either end of the options, or of what's typed.
	r := newMultiRig(t, NewMultiSelect(parts()...), 40, 16)
	r.keys("enter", "end", "space").want(1, "billing")
	r.keys("home", "space").want(1, "api billing")
	r.keys("eb", "home", "w").has("⌕ web").keys("space").want(1, "api web billing")
}

func TestMultiPaste(t *testing.T) {
	t.Parallel()

	r := newMultiRig(t, NewMultiSelect(parts()...), 40, 16)
	r.update(tea.PasteMsg{Content: "cache"}) // the menu is closed
	r.keys("enter").has("filter…")
	r.update(tea.PasteMsg{Content: "cache"})
	r.has("⌕ cache").keys("enter").want(1, "cache")
}

func TestMultiAllNone(t *testing.T) {
	t.Parallel()

	opts := parts()
	opts[3].Disabled = true // cron
	r := newMultiRig(t, NewMultiSelect(opts...).SetValue([]string{"web"}), 40, 16)
	// Ctrl+a picks what's left, and then nothing.
	r.keys("enter").has("ctrl+a all").keys("ctrl+a").want(1, "api web worker db cache billing")
	r.has("ctrl+a none").keys("ctrl+a").want(1, "")
	// While a search shows only some options, it leaves the others alone.
	r.keys("home", "enter").want(1, "api")
	r.keys("w", "ctrl+a").want(1, "api web worker")
	r.keys("ctrl+a").want(1, "api")

	// The user can't change an option that's disabled, even if it's picked.
	r.m.SetValue([]string{"api", "cron"})
	r.keys("esc", "backspace").want(1, "cron").keys("backspace").want(0, "cron")
	r.keys("enter", "ctrl+a").want(1, "api web worker cron db cache billing")
	r.keys("ctrl+a").want(1, "cron").keys("space").want(0, "cron")
}

func TestMultiNoneKey(t *testing.T) {
	t.Parallel()

	// With a key of its own, none works at any time.
	km := DefaultMultiSelectKeyMap()
	km.None = km.None.WithKeys("ctrl+x")
	r := newMultiRig(t, NewMultiSelect(parts()...).KeyMap(km).SetValue([]string{"web", "db"}), 40, 16)
	r.keys("enter").has("ctrl+a all", "ctrl+x none").keys("ctrl+x").want(1, "")
	r.keys("ctrl+a", "ctrl+a").want(1, "api web worker cron db cache billing")
}

func TestMultiMax(t *testing.T) {
	t.Parallel()

	r := newMultiRig(t, NewMultiSelect(parts()...).Max(3).SetValue([]string{"api", "web"}), 40, 16)
	r.keys("enter").has("2/3").hasNot("⊘")
	r.keys("down", "down", "space").want(1, "api web worker").has("3/3", "[ ] cron     ⊘ max 3")
	r.keys("down", "space").want(0, "api web worker")
	r.keys("up", "space").want(1, "api web").has("2/3").hasNot("⊘")
	// Picking all, and marking a range, stop at the limit.
	r.keys("ctrl+a").want(1, "api web worker")
	r.keys("ctrl+a").want(1, "")
	r.keys("home", "shift+down", "shift+down", "shift+down", "shift+down").want(2, "api web worker")

	// The program can pick more than the user can.
	r.m.SetValue([]string{"api", "web", "db", "cache"})
	r.has("4/3").keys("home", "space").want(1, "web db cache").has("3/3", "⊘ max 3")
	r.m.Max(0)
	r.has("3 picked").hasNot("⊘")
}

func TestMultiRange(t *testing.T) {
	t.Parallel()

	r := newMultiRig(t, NewMultiSelect(parts()...), 40, 16)
	r.keys("enter", "down", "shift+down", "shift+down").want(2, "web worker cron")
	r.keys("shift+up").want(1, "web worker")
}

func TestMultiOrdered(t *testing.T) {
	t.Parallel()

	r := newMultiRig(t, NewMultiSelect(parts()...).Ordered(true), 40, 16)
	r.keys("enter", "down", "down", "space").want(1, "worker")
	r.keys("up", "up", "space", "down", "space").want(2, "worker api web")
	r.has("[1 worker ×] [2 api ×] [3 web ×]", "[x] 2 api", "[x] 3 web", "[ ]   cron")
	// Without the first, the others move up. Picked again, it's last.
	r.keys("down", "space").want(1, "api web").has("[x] 1 api").keys("space").want(1, "api web worker")
	r.m.SetValue([]string{"db", "api"})
	r.want(0, "db api")
	r.m.Ordered(false)
	r.want(0, "api db")
}

func TestMultiNotSearchable(t *testing.T) {
	t.Parallel()

	// Letters go to the option that starts with them, as in a select.
	r := newMultiRig(t, NewMultiSelect(parts()...).Searchable(false), 40, 16)
	r.keys("w").has("0 picked", "ctrl+a all").hasNot("⌕", "filter…").keys("space").want(1, "web")
	r.keys("w", "space").want(1, "web worker")
	r.m.Typeahead(false)
	r.keys("c", "space").want(1, "web").keys("esc", "c")
	if r.m.IsOpen() {
		t.Fatal("c opened the menu with typeahead off")
	}
}

func TestMultiClosedKeys(t *testing.T) {
	t.Parallel()

	r := newMultiRig(t, NewMultiSelect(parts()...).SetValue([]string{"api", "db", "web"}), 40, 16)
	r.keys("backspace").want(1, "api web").keys("delete").want(1, "api").keys("backspace", "backspace").want(1, "")
}

func TestMultiValue(t *testing.T) {
	t.Parallel()

	m := NewMultiSelect(parts()...)
	if v := m.Value(); v != nil {
		t.Fatalf("a new one has %q", v)
	}
	// It ignores a value that no option has, and one given twice.
	m.SetValue([]string{"web", "nowhere", "api", "web"})
	if got := fmt.Sprint(m.Value()); got != "[api web]" {
		t.Fatalf("value is %s", got)
	}
	// New options keep the values that they have.
	m.SetOptions(Option[string]{Value: "web"}, Option[string]{Value: "db"})
	if got := fmt.Sprint(m.Value()); got != "[web]" {
		t.Fatalf("value after SetOptions is %s", got)
	}
	if m.Clear().Value() != nil {
		t.Fatal("Clear left a value")
	}
	// The value is a copy.
	m.SetValue([]string{"web"}).Value()[0] = "x"
	if got := fmt.Sprint(m.Value()); got != "[web]" {
		t.Fatalf("value changed to %s", got)
	}
}

func TestMultiErr(t *testing.T) {
	t.Parallel()

	r := newMultiRig(t, NewMultiSelect(parts()...).Required(true), 40, 16)
	if r.m.ShowsErr() || !errors.Is(r.m.Err(), ErrRequired) {
		t.Fatalf("shows %v, has %v; want a hidden ErrRequired", r.m.ShowsErr(), r.m.Err())
	}
	r.m.Check()
	r.has("required", "✗").keys("enter", "space", "esc").hasNot("required", "✗").keys("backspace").has("required", "✗")
	// An error from the program lasts until the next change.
	r.m.SetErr(errors.New("api needs db"))
	r.has("api needs db").keys("enter", "space", "esc").hasNot("api needs db")
	r.m.SetErr(errors.New("no"))
	r.m.HideErr()
	if r.m.ShowsErr() {
		t.Fatal("HideErr left an error")
	}
}

func TestMultiBlocked(t *testing.T) {
	t.Parallel()

	r := newMultiRig(t, NewMultiSelect(parts()...).SetValue([]string{"api"}).
		Status(feedback.Denied, "ask an admin"), 40, 16)
	if r.m.pinned() {
		t.Fatal("why shows before a key was pressed")
	}
	r.keys("backspace", "enter").want(0, "api").has("⊘").hasNot("api ×", "[ ]", "▾")
	if !r.m.pinned() {
		t.Fatal("enter didn't show why")
	}

	r = newMultiRig(t, NewMultiSelect(parts()...).SetValue([]string{"api"}).Disabled(true), 40, 16)
	r.keys("backspace", "enter", "a").want(0, "api").hasNot("api ×", "[ ]")
	if r.m.Focused() {
		t.Fatal("a disabled field has the focus")
	}
}

func TestMultiFocusLeaves(t *testing.T) {
	t.Parallel()

	r := newMultiRig(t, NewMultiSelect(parts()...), 40, 16)
	r.keys("enter").has("[ ] api")
	r.m.focus.Set("elsewhere")
	r.update(nil)
	if r.m.IsOpen() {
		t.Fatal("the menu is open without the focus")
	}
}

// A program can route keys itself.
func TestMultiHandleKey(t *testing.T) {
	t.Parallel()

	m := NewMultiSelect(parts()...)
	for _, k := range []string{"w", "o", "enter", "c", "r", "space", "esc"} {
		if _, used := m.HandleKey(press(k), nil); !used {
			t.Fatalf("%s wasn't used", k)
		}
	}
	if got := fmt.Sprint(m.Value()); got != "[worker cron]" || m.IsOpen() {
		t.Fatalf("picked %s, open %v", got, m.IsOpen())
	}
	m.Blur()
	if _, used := m.HandleKey(press("enter"), nil); used {
		t.Fatal("enter was used without the focus")
	}
}

func TestMultiRebind(t *testing.T) {
	t.Parallel()

	keys, err := key.NewMap(map[string][]string{"multiselect.toggle": {"tab"}})
	if err != nil {
		t.Fatal(err)
	}
	r := newMultiRig(t, NewMultiSelect(parts()...).Rebind(keys), 40, 16)
	r.keys("enter").has("tab toggle").keys("enter").want(0, "").keys("tab").want(1, "api")
}

// The options that don't fit in the field fold into a badge with their number.
func TestMultiFold(t *testing.T) {
	t.Parallel()

	all := []string{"api", "web", "worker", "cron", "db", "cache", "billing"}
	for _, tt := range []struct {
		w             int
		chips, commas string
	}{
		{80, "[api ×] [web ×] [worker ×] [cron ×] [db ×] [cache ×] [billing ×]", "api, web, worker, cron, db, cache, billing"},
		{40, "[api ×] [web ×] [worker ×] [+4]", "api, web, worker, cron, db, cache [+1]"},
		{32, "[api ×] [web ×] [+5]", "api, web, worker, cron [+3]"},
		{21, "[api ×] [+6]", "api, web [+5]"},
		{13, "[7 picked]", "api [+6]"},
		{8, "[7]", "[7]"},
	} {
		for d, want := range map[Display]string{Chips: tt.chips, List: tt.commas} {
			m := NewMultiSelect(parts()...).Look(Inline).Display(d).SetValue(all)
			got := screen(bloom.Render(tt.w, 1, m))
			if got = strings.TrimSpace(strings.TrimSuffix(got, "▾")); got != want {
				t.Errorf("%v in %d cells: %q, want %q", d, tt.w, got, want)
			}
		}
	}

	// One that doesn't fit by itself is cut.
	m := NewMultiSelect(Option[string]{Value: "a-very-long-service-name"}, Option[string]{Value: "b"}).
		Look(Inline).SetValue([]string{"a-very-long-service-name"})
	if got := screen(bloom.Render(20, 1, m)); got != "[a-very-long-s… ×] ▾" {
		t.Errorf("a long one alone: %q", got)
	}
	m.SetValue([]string{"a-very-long-service-name", "b"})
	if got := screen(bloom.Render(20, 1, m)); got != "[a-very-l… ×] [+1] ▾" {
		t.Errorf("a long one and another: %q", got)
	}
}

func TestMultiRangePastMax(t *testing.T) {
	t.Parallel()

	// A range that ran into the limit still follows the cursor back.
	r := newMultiRig(t, NewMultiSelect(parts()...).Max(3), 40, 16).keys("enter", "shift+down", "shift+down", "shift+down", "shift+down")
	r.want(2, "api web worker")
	r.keys("shift+up", "shift+up", "shift+up").want(1, "api web")
	r.keys("shift+up").want(1, "api")
}

func TestMultiSetValueWhileFull(t *testing.T) {
	t.Parallel()

	// The options in a searched menu follow a change by the program at the limit.
	r := newMultiRig(t, NewMultiSelect(parts()...).Max(2).SetValue([]string{"api", "web"}), 40, 16).keys("enter", "c")
	r.has("⊘ max 2").m.SetValue([]string{"cron", "cache"})
	r.hasNot("⊘").keys("enter")
	if n := len(r.m.Value()); n != 1 {
		t.Fatalf("enter on an option that's picked left %d, want 1\n%s", n, r.draw())
	}
}

func TestMultiTypeaheadFromClosed(t *testing.T) {
	t.Parallel()

	// The first option can be found, though the menu opens with the cursor on it.
	opts := []Option[string]{{Value: "Ana"}, {Value: "Li"}, {Value: "Amy"}}
	newMultiRig(t, NewMultiSelect(opts...).Searchable(false), 40, 16).keys("a", "enter").want(1, "Ana")
	r := newMultiRig(t, NewMultiSelect(opts...).Searchable(false).HidePicked(true), 40, 16)
	r.keys("a", "enter").want(1, "Ana").keys("esc", "a", "enter").want(1, "Ana Amy")
	r.keys("esc", "a") // none are left
	if r.m.IsOpen() {
		t.Error("a letter opened the menu, though no option in it starts with that")
	}
}

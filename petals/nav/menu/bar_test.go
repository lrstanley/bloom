// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package menu

import (
	"slices"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/feedback"
	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/overlay"
	tea "charm.land/bubbletea/v2"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel"
	"getsteep.dev/steep/snapshot"
)

// barItems returns the menu bar that the tests use.
func barItems() []Item {
	return []Item{
		{Label: "File", Items: []Item{
			{ID: "new", Label: "New", Binding: key.New("file.new", "new", "ctrl+n")},
			{ID: "save", Label: "Save", Binding: key.New("file.save", "save", "ctrl+s")},
			{ID: "save-as", Label: "Save as…"},
			Separator(),
			{ID: "quit", Label: "Quit", Danger: true},
		}},
		{Label: "Edit", Items: []Item{
			{ID: "undo", Label: "Undo", Status: feedback.Unavailable, Why: "nothing to undo"},
			{ID: "copy", Label: "Copy"},
		}},
		{Label: "View", Items: []Item{
			{ID: "sidebar", Label: "Sidebar", Kind: Check, On: true},
			{ID: "status", Label: "Status bar", Kind: Check},
			{Label: "Layout", Items: []Item{
				{ID: "right", Label: "Split right"},
				{ID: "down", Label: "Split down"},
			}},
			Separator(),
			{ID: "compact", Label: "Compact", Kind: Radio},
			{ID: "comfortable", Label: "Comfortable", Kind: Radio, On: true},
		}},
		{Label: "Tools", Status: feedback.Denied, Why: "not in this mode", Items: []Item{{ID: "lint", Label: "Lint"}}},
		{ID: "help", Label: "Help"},
	}
}

// barRig is a menu bar over a page, in a Root with a w×h screen.
type barRig struct {
	*rig

	bar *MenuBar
}

func newBarRig(b *MenuBar, w, h int) *barRig {
	b.menu.Styles(still(b.menu.styles.Get()))
	r := &barRig{&rig{ui: bloom.New(), m: b.menu, w: w, h: h, clock: time.Unix(1000, 0)}, b}
	b.menu.now = func() time.Time { return r.clock }
	r.draw()
	return r
}

func (r *barRig) render() string {
	return r.ui.Render(r.w, r.h, bloom.Column(bloom.Auto(r.bar), bloom.Fill(nil)))
}

func (r *barRig) draw() string { return screen(r.render()) }

// keys presses each of ks, where "alt+f" is alt with f, and draws the screen
// after each.
func (r *barRig) keys(ks ...string) *barRig {
	for _, k := range ks {
		msg := press(strings.TrimPrefix(k, "alt+"))
		switch {
		case k == "f10":
			msg = tea.KeyPressMsg{Code: tea.KeyF10}
		case strings.HasPrefix(k, "alt+"):
			msg.Text, msg.Mod = "", tea.ModAlt
		}
		cmd, _ := r.ui.Key(msg)
		r.run(cmd)
		r.draw()
	}
	return r
}

// state returns the title that the keys are on, with "+" if its menu is open,
// and the item highlighted in that. It returns "" if the bar isn't active.
func (r *barRig) state() string {
	b := r.bar
	if !b.Active() {
		return ""
	}
	at := "»"
	if i := b.place(b.at, b.shown()); i != more {
		at = b.items[i].Label
	}
	if b.menu.IsOpen() {
		at += "+" + r.lit()
	}
	return at
}

func TestMenuBarKeys(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name string
		keys []string
		want string
	}{
		{"f10 activates", []string{"f10"}, "File"},
		{"f10 again leaves", []string{"f10", "f10"}, ""},
		{"f10 leaves an open menu", []string{"alt+f", "f10"}, ""},
		{"esc leaves", []string{"f10", "esc"}, ""},
		{"right moves", []string{"f10", "right"}, "Edit"},
		{"right passes one that can't be used", []string{"f10", "right", "right", "right"}, "Help"},
		{"right goes around", []string{"f10", "left", "right"}, "File"},
		{"down opens", []string{"f10", "right", "down"}, "Edit+Undo"},
		{"a letter opens", []string{"f10", "v"}, "View+Sidebar"},
		{"a letter without a title does nothing", []string{"f10", "z"}, "File"},
		{"any other key leaves", []string{"f10", "ctrl+x"}, ""},
		{"alt and a letter opens", []string{"alt+e"}, "Edit+Undo"},
		{"and switches", []string{"alt+e", "alt+f"}, "File+New"},
		{"but not one that can't be used", []string{"alt+t"}, ""},
		{"right switches menus", []string{"alt+f", "right"}, "Edit+Undo"},
		// Help has no menu.
		{"and goes around", []string{"alt+f", "left"}, "View+Sidebar"},
		{"right enters a submenu", []string{"alt+v", "down", "down", "right"}, "View+Split right"},
		{"left leaves it", []string{"alt+v", "down", "down", "right", "left"}, "View+Layout"},
		{"right in it switches", []string{"alt+v", "l", "right"}, "File+New"},
		{"esc goes back to the bar", []string{"f10", "right", "down", "esc"}, "Edit"},
		{"or to the program", []string{"alt+e", "esc"}, ""},
		{"an unavailable item is only highlighted", []string{"alt+e", "down", "u"}, "Edit+Undo"},
		{"a pick leaves", []string{"f10", "down", "enter"}, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := newBarRig(NewMenuBar(barItems()...), 60, 12).keys(tt.keys...)
			if got := r.state(); got != tt.want {
				t.Errorf("on %q, want %q\n%s", got, tt.want, r.draw())
			}
		})
	}
}

func TestMenuBarPicks(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name string
		keys []string
		want string
	}{
		{"by letter", []string{"alt+f", "s"}, "save"},
		{"by the letter left", []string{"alt+f", "a"}, "save-as"},
		{"in a submenu", []string{"alt+v", "l", "d"}, "down"},
		{"by shortcut", []string{"alt+f", "ctrl+s"}, "save"},
		{"a title without a menu", []string{"f10", "h"}, "help"},
		{"the same with alt", []string{"alt+h"}, "help"},
		{"a shortcut isn't bound while closed", []string{"ctrl+s"}, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := newBarRig(NewMenuBar(barItems()...), 60, 12).keys(tt.keys...)
			if got := strings.Join(r.picked, " "); got != tt.want {
				t.Errorf("picked %q, want %q", got, tt.want)
			}
			if r.bar.Active() {
				t.Error("the bar is still active")
			}
		})
	}
}

func TestMenuBarState(t *testing.T) {
	t.Parallel()

	// The bar has the state of its items, whichever menu is open.
	r := newBarRig(NewMenuBar(barItems()...), 60, 12).keys("alt+v", "s", "alt+v", "c", "alt+f", "right", "right")
	view := r.bar.Items()[2].Items
	if view[0].On || !view[4].On || view[5].On {
		t.Errorf("sidebar %v, compact %v, comfortable %v", view[0].On, view[4].On, view[5].On)
	}
	if got := r.draw(); !strings.Contains(got, "● Compact") {
		t.Errorf("the menu doesn't show it:\n%s", got)
	}

	// StayOpen keeps the menu there, and items set while it's open show.
	r.bar.Menu().StayOpen(true)
	r.keys("s")
	if got := r.state(); got != "View+Sidebar" {
		t.Errorf("on %q after a pick", got)
	}
	items := barItems()
	items[2].Items[0].Label = "Side panel"
	r.bar.SetItems(items...)
	if got := r.draw(); !strings.Contains(got, "Side panel") {
		t.Errorf("the open menu has the items before:\n%s", got)
	}
	r.bar.SetItems()
	r.draw()
	if r.bar.Active() {
		t.Error("the bar is active without items")
	}
	r.keys("f10", "alt+f")
	if r.bar.Active() {
		t.Error("a bar without items was activated")
	}
	r.bar.SetItems(items...)
	r.keys("f10")
	r.bar.SetItems()
	if r.bar.Active() {
		t.Error("an activated bar takes keys once it has no items")
	}
}

func TestMenuBarItemsFunc(t *testing.T) {
	t.Parallel()

	on := false
	b := NewMenuBar().ItemsFunc(func() []Item {
		return []Item{{Label: "View", Items: []Item{{
			Label: "Wrap", Kind: Check, On: on, Binding: key.New("view.wrap", "wrap", "ctrl+w"),
			Run: func() tea.Cmd { on = !on; return nil },
		}}}}
	}).Shortcuts(true)
	r := newBarRig(b, 30, 6)
	// The program changes the state itself, and the menu shows it when opened.
	on = true
	r.keys("alt+v")
	if got := r.draw(); !strings.Contains(got, "✓ Wrap") {
		t.Errorf("the menu shows the state before:\n%s", got)
	}
	r.keys("w", "ctrl+w", "ctrl+w")
	if on {
		t.Error("a letter and two shortcuts didn't switch it three times")
	}
}

func TestMenuBarShortcuts(t *testing.T) {
	t.Parallel()

	items := barItems()
	items[1].Items[0].Binding = key.New("edit.undo", "undo", "ctrl+z")
	items[2].Items[2].Items[1].Binding = key.New("view.down", "split down", "ctrl+d")
	r := newBarRig(NewMenuBar(items...).Shortcuts(true), 60, 12).keys("ctrl+s", "ctrl+z", "ctrl+d")
	if want := []string{"save", "down"}; !slices.Equal(r.picked, want) {
		t.Errorf("picked %v, want %v", r.picked, want)
	}
}

func TestMenuBarShortcutStatus(t *testing.T) {
	t.Parallel()

	// A shortcut works as soon as the program's state allows its item, before
	// any menu has been opened.
	dirty, saves := false, 0
	r := newBarRig(NewMenuBar().Shortcuts(true).ItemsFunc(func() []Item {
		save := Item{Label: "Save", Binding: key.New("file.save", "save", "ctrl+s"), Run: func() tea.Cmd {
			saves++
			return nil
		}}
		if !dirty {
			save.Status = feedback.Unavailable
		}
		return []Item{{Label: "File", Items: []Item{save}}}
	}), 60, 12)
	ctrlS := tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl}
	if _, used := r.ui.Key(ctrlS); used || saves != 0 {
		t.Errorf("used %v, with %d saves, of nothing to save", used, saves)
	}
	dirty = true
	r.draw()
	r.ui.Key(ctrlS)
	if saves != 1 {
		t.Errorf("%d saves, want 1", saves)
	}
}

func TestMenuBarFolds(t *testing.T) {
	t.Parallel()

	b := NewMenuBar(barItems()...).End("notes.md")
	r := newBarRig(b, 18, 12)
	if got := r.draw(); got != " File  Edit  »" {
		t.Fatalf("drew %q", got)
	}
	for _, tt := range []struct{ keys, want string }{
		{"f10 left", "»"},
		{"f10 left down", "»+View"},
		{"alt+f left", "»+View"},
		{"alt+v", "»+Sidebar"},
	} {
		if got := r.keys(strings.Fields(tt.keys)...).state(); got != tt.want {
			t.Errorf("%s: on %q, want %q\n%s", tt.keys, got, tt.want, r.draw())
		}
		r.bar.Leave()
		r.draw()
	}
	r.keys("alt+h", "alt+v", "s")
	if r.bar.Items()[2].Items[0].On || !slices.Equal(r.picked, []string{"help", "sidebar"}) {
		t.Errorf("picked %v from the »", r.picked)
	}
	for w, want := range map[int]string{
		60: " File  Edit  View  ⊘ Tools  Help                   notes.md",
		33: " File  Edit  View  ⊘ Tools  Help",
		32: " File  Edit  View  ⊘ Tools  »",
		2:  " »",
	} {
		r.w = w
		if got := r.draw(); got != want {
			t.Errorf("%d wide, drew %q, want %q", w, got, want)
		}
	}
}

func TestMenuBarTap(t *testing.T) {
	t.Parallel()

	alt := tea.Key{Code: tea.KeyLeftAlt, Mod: tea.ModAlt}
	down, up := tea.KeyPressMsg(alt), tea.KeyReleaseMsg(alt)
	altF := tea.KeyPressMsg{Code: 'f', Mod: tea.ModAlt}
	for _, tt := range []struct {
		name string
		msgs []tea.Msg
		want string
	}{
		{"activates", []tea.Msg{down, up}, "File"},
		{"held", []tea.Msg{down, down, up}, "File"},
		{"leaves", []tea.Msg{down, up, down, up}, ""},
		{"down only", []tea.Msg{down}, ""},
		{"with a letter", []tea.Msg{down, altF, up}, "File+New"},
		{"with another key", []tea.Msg{down, tea.KeyPressMsg{Code: tea.KeyUp, Mod: tea.ModAlt}, up}, ""},
		{"with a click", []tea.Msg{down, tea.MouseClickMsg{Y: 5, Button: tea.MouseLeft}, up}, ""},
		{"away to another window", []tea.Msg{down, tea.BlurMsg{}, up}, ""},
		{"shift leaves the bar alone", []tea.Msg{down, up, tea.KeyPressMsg{Code: tea.KeyLeftShift, Mod: tea.ModShift}}, "File"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := newBarRig(NewMenuBar(barItems()...), 60, 12)
			for _, msg := range tt.msgs {
				r.run(r.ui.Update(msg))
				cmd, _ := r.bar.Update(msg, r.ui.Frame())
				r.run(cmd)
				r.draw()
			}
			if got := r.state(); got != tt.want {
				t.Errorf("on %q, want %q", got, tt.want)
			}
		})
	}
}

func TestMenuBarFocus(t *testing.T) {
	t.Parallel()

	// The bar takes keys before the text input with the focus, but only while
	// it's active. It gives them back once the focus moves.
	var focus bloom.Focus
	in := input.NewText().FocusFrom(&focus)
	bar := NewMenuBar(barItems()...).FocusFrom(&focus)
	ui := bloom.New(bloom.WithFocus(&focus))
	send := func(msgs ...tea.Msg) {
		for _, msg := range msgs {
			ui.Render(60, 12, bloom.Column(bloom.Auto(bar), bloom.Auto(in), bloom.Fill(nil)))
			ui.Update(msg)
			bar.Update(msg, ui.Frame())
		}
	}
	in.Focus()
	f10 := tea.KeyPressMsg{Code: tea.KeyF10}
	send(press("a"), f10, press("z"), press("esc"), press("b"))
	if got := in.Value(); got != "ab" {
		t.Errorf("typed %q, want ab", got)
	}
	send(f10)
	focus.Set("elsewhere")
	send(tea.FocusMsg{})
	if bar.Active() {
		t.Error("the bar is active after the focus moved")
	}
}

func TestMenuBarOverInput(t *testing.T) {
	t.Parallel()

	// Alt+f moves by a word in a text input, but opens File where there's a
	// bar. A dialog over the bar keeps its keys to itself.
	var focus bloom.Focus
	in := input.NewText().FocusFrom(&focus).SetValue("one two")
	bar := NewMenuBar(barItems()...).FocusFrom(&focus)
	ui := bloom.New(bloom.WithFocus(&focus))
	in.Focus()
	altF := tea.KeyPressMsg{Code: 'f', Mod: tea.ModAlt}

	ui.Render(60, 12, bloom.Column(bloom.Auto(bar), bloom.Auto(in)))
	ui.Key(altF)
	if !bar.Menu().IsOpen() {
		t.Error("alt+f didn't open File from the input")
	}
	bar.Leave()

	ui.Render(60, 12, bloom.Overlay(
		bloom.Column(bloom.Auto(bar), bloom.Fill(nil)),
		bloom.Layer(in).Modal(),
	))
	for _, k := range []tea.KeyPressMsg{altF, {Code: tea.KeyF10}} {
		ui.Key(k)
		if bar.Active() {
			t.Errorf("%s reached the bar past a dialog", k)
		}
	}
}

func TestMenuBarHandleKey(t *testing.T) {
	t.Parallel()

	// A program can route the keys itself.
	b := NewMenuBar(barItems()...)
	r := newBarRig(b, 60, 12)
	for _, k := range []tea.KeyPressMsg{{Code: tea.KeyF10}, press("e"), press("c")} {
		cmd, used := b.HandleKey(k, r.ui.Frame())
		if !used {
			t.Errorf("%s wasn't used", k)
		}
		r.run(cmd)
		r.draw()
	}
	if !slices.Equal(r.picked, []string{"copy"}) {
		t.Errorf("picked %v", r.picked)
	}
	if _, used := b.HandleKey(press("x"), r.ui.Frame()); used {
		t.Error("used a key while it isn't active")
	}
}

func TestMnemonics(t *testing.T) {
	t.Parallel()

	labels := func(items []Item) string {
		var out []string
		for i, k := range marksOf(items) {
			l := items[i].Label
			if k.r != 0 {
				l = l[:k.at] + "&" + l[k.at:]
			}
			out = append(out, l)
		}
		return strings.Join(out, ", ")
	}
	for _, tt := range []struct {
		name  string
		items []Item
		want  string
	}{
		{"first letters", []Item{{Label: "New"}, {Label: "Open"}}, "&New, &Open"},
		{"another word's", []Item{{Label: "Sidebar"}, {Label: "Status bar"}}, "&Sidebar, Status &bar"},
		{"any letter", []Item{{Label: "Compact"}, {Label: "Comfortable"}}, "&Compact, C&omfortable"},
		{"a first letter goes before", []Item{{Label: "Save"}, {Label: "Save all"}, {Label: "Add"}}, "&Save, Sa&ve all, &Add"},
		{"asked for", []Item{{Label: "Exit", Mnemonic: "x"}, {Label: "Edit"}}, "E&xit, &Edit"},
		{"asked for, but not in the label", []Item{{Label: "Exit", Mnemonic: "q"}}, "&Exit"},
		{"none left", []Item{{Label: "A"}, {Label: "a"}, {Label: "…"}}, "&A, a, …"},
		{"not a heading", []Item{Heading("One"), {Label: "Open"}}, "One, &Open"},
		{"other scripts", []Item{{Label: "Файл"}, {Label: "Формат"}}, "&Файл, Ф&ормат"},
	} {
		if got := labels(tt.items); got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}

	// A context menu can have them too.
	r := newRig(New(fileItems()...).Mnemonics(true), 60, 14).openAt(0, 0).keys("c")
	if !slices.Equal(r.picked, []string{"copy"}) {
		t.Errorf("picked %v", r.picked)
	}
}

func TestMenuBarLooks(t *testing.T) {
	t.Parallel()

	for name, sc := range depths() {
		for _, look := range []MenuBarLook{MenuBarFlat, MenuBarInverted} {
			t.Run(name+"-"+look.String(), func(t *testing.T) {
				t.Parallel()
				b := NewMenuBar(barItems()...).End("notes.md").Styles(MenuBarStylesFor(sc, look))
				b.Menu().Styles(DefaultStyles(sc))
				r := newBarRig(b, 60, 10).keys("alt+v", "l")
				snapshot.RequireEqual(t, r.render(), snapshot.WithSpinners(true))
			})
		}
	}
}

// barTerm is a program that steep drives through a terminal. It has a menu bar
// over a page, and its last line says what the user did last.
type barTerm struct {
	ui     *bloom.Root
	bar    *MenuBar
	last   string
	closed int // how many times a menu closed
}

func (a *barTerm) Init() tea.Cmd { return a.ui.Init() }

func (a *barTerm) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := a.ui.Update(msg)
	switch msg := msg.(type) {
	case PickMsg:
		a.last = "picked " + msg.Item.ID
	case overlay.ClosedMsg:
		a.closed++
	}
	bcmd, _ := a.bar.Update(msg, a.ui.Frame())
	return a, tea.Batch(cmd, bcmd)
}

func (a *barTerm) View() tea.View {
	state := "idle"
	if a.bar.Active() {
		state = "active"
	}
	return a.ui.View(bloom.Column(
		bloom.Auto(a.bar), bloom.Fill(nil),
		bloom.Fixed(1, bloom.Text("last: "+a.last+", closed "+strings.Repeat("x", a.closed)+" "+state)),
	))
}

func TestMenuBarMouse(t *testing.T) {
	t.Parallel()

	a := &barTerm{ui: bloom.New(), bar: NewMenuBar(barItems()...), last: "ready"}
	h := steep.NewHarness(t, a, steep.WithWindowSize(60, 14), steep.WithTimeout(5*time.Second))
	t.Cleanup(func() { h.QuitProgram() })
	h.Wait("last: ready, closed  idle")

	// Moving over the titles opens nothing until one is clicked. Then the menu
	// switches with the pointer, without closing between.
	h.Locate(reel.Contains("Edit")).Hover()
	h.Locate(reel.Contains("File")).LeftClick()
	h.Wait("Save as…").Wait("active")
	h.Locate(reel.Contains("Edit")).Hover()
	h.Wait("Copy").WaitNot("Save as…")
	h.Wait("closed  active")

	// A click on another title switches to its menu, and one more closes it.
	h.Locate(reel.Contains("File")).LeftClick()
	h.Wait("Save as…").WaitNot("Copy").Wait("closed  active")
	h.Locate(reel.Contains("File")).LeftClick()
	h.Wait("closed x idle").WaitNot("Save as…")
	h.Locate(reel.Contains("View")).LeftClick()
	h.Wait("Layout")
	h.Locate(reel.Contains("Status bar")).LeftClick()
	h.Wait("last: picked status, closed xx idle")

	// A click elsewhere in the bar or on the page closes the menu, and one on
	// a title that can't be used does too.
	for i, x := range []int{50, 20} {
		h.Locate(reel.Contains("File")).LeftClick()
		h.Wait("Save as…")
		h.LeftClick(x, 0)
		h.Wait("closed xx" + strings.Repeat("x", i+1) + " idle").WaitNot("Save as…")
	}
	h.Locate(reel.Contains("Help")).LeftClick()
	h.Wait("last: picked help")

	// So does a click on the page leave an active bar without a menu.
	h.Key("f10").Wait("active")
	h.LeftClick(5, 8)
	h.Wait("idle")

	// The » has the titles that no longer fit.
	h.Resize(18, 14).Wait("»")
	h.Locate(reel.Contains("»")).LeftClick()
	h.Wait("Tools")
	h.Resize(24, 14).WaitNot("▸\n").Wait("Help")
}

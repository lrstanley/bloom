// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package props

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/control/datetime"
	"bloomfx.dev/petals/input"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// A reset takes a setting out of the file, whatever its value, and gives it its default.
func TestReset(t *testing.T) {
	var c config
	bubble(t, 80, 30, func() *Model { return editor(&c) }, func(hs *harness) {
		hs.wantModified("tab", "wrap")
		hs.wantCursor("tab")
		if got := hs.line("Tab size"); !strings.Contains(got, "● Tab size") || !strings.Contains(got, "↺ 4") {
			t.Errorf("the changed one is %q", got)
		}
		if got := hs.line("Word wrap"); !strings.HasPrefix(got, "○ Word wrap") {
			t.Errorf("the one set to its default is %q", got)
		}
		hs.press("r")
		hs.wantChanges("-tab")
		hs.wantModified("wrap")
		if c.Tab != 4 {
			t.Errorf("the variable is %d", c.Tab)
		}
		hs.has("reset Tab size")
		hs.press("r") // it isn't set, so there's nothing to do
		hs.wantChanges()

		// This one has the same value before and after.
		hs.press("down", "down", "r")
		hs.wantChanges("-wrap")
		hs.wantModified()

		// Setting one to its default isn't a reset.
		hs.press("right", "left")
		hs.wantChanges("wrap=window", "wrap=off")
		hs.wantModified("wrap")
	})
}

// A category resets all that's in it at once, and that's undone at once too.
func TestResetCategory(t *testing.T) {
	var c config
	bubble(t, 80, 30, func() *Model { return editor(&c) }, func(hs *harness) {
		hs.has("Editor  2 modified", "● 2 modified")
		hs.press("up", "r")
		hs.wantChanges("-tab", "-wrap")
		hs.hasNot("modified")
		hs.press("u")
		hs.wantChanges("tab=2", "wrap=off")
		hs.wantModified("tab", "wrap")
		hs.press("U")
		hs.wantChanges("-tab", "-wrap")
		hs.press("U")
		hs.wantChanges()
	})
}

func TestResetAll(t *testing.T) {
	var c config
	bubble(t, 80, 30, func() *Model {
		m := editor(&c)
		m.byKey["wrap"].Locked("managed")
		return m
	}, func(hs *harness) {
		hs.run(hs.m.ResetAll())
		hs.wantChanges("-tab")
		hs.wantModified("wrap")
	})
}

// A pointer is nil while its setting isn't set, and a reset makes it nil.
func TestPointer(t *testing.T) {
	t.Parallel()
	twenty := 20
	for _, start := range []*int{nil, &twenty} {
		t.Run(map[bool]string{false: "nil", true: "set"}[start != nil], func(t *testing.T) {
			size := start
			bubble(t, 60, 10, func() *Model {
				return New(Setting("size", "Size", input.NewNumber().Min(6)).Bind(&size).Default(12))
			}, func(hs *harness) {
				if start == nil {
					hs.wantModified()
					hs.wantValue("size", 12)
				} else {
					hs.wantModified("size")
					hs.wantValue("size", 20)
				}
				hs.press("right")
				if size == nil {
					t.Fatal("it's nil while it's set")
				}
				if want := hs.m.Value("size"); *size != want {
					t.Errorf("it's %d, want %v", *size, want)
				}
				hs.press("r")
				if size != nil {
					t.Errorf("it's %d after a reset", *size)
				}
				hs.wantValue("size", 12)
				if twenty != 20 {
					t.Error("the program's own number changed")
				}
			})
		})
	}
}

// Without IsSet, what isn't the default is set.
func TestSetByValue(t *testing.T) {
	tab, wrap := 2, true
	bubble(t, 60, 10, func() *Model {
		return New(
			Setting("tab", "Tab", input.NewNumber()).Bind(&tab).Default(4),
			Setting("wrap", "Wrap", control.NewSwitch("")).Bind(&wrap).Default(true),
		)
	}, func(hs *harness) { hs.wantModified("tab") })
}

func TestDropDefaults(t *testing.T) {
	var c config
	bubble(t, 80, 30, func() *Model { return editor(&c).DropDefaults(true) }, func(hs *harness) {
		hs.press("right", "right")
		hs.wantChanges("tab=3", "-tab")
		hs.wantModified("wrap")
	})
}

// Each kind of control changes the way people expect it to, with the arrows and with enter.
func TestChange(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		key     string
		keys    string
		changes []string
	}{
		{"tab", "right right left", []string{"tab=3", "tab=4", "tab=3"}},
		{"tab", "enter backspace 6 enter", []string{"tab=6"}},
		{"tab", "enter backspace 6 esc", nil},
		{"tab", "enter backspace 6 down enter", []string{"tab=5"}}, // a number has steps of its own
		{"spaces", "left left", []string{"spaces=false"}},
		{"spaces", "right", nil},
		{"spaces", "enter space", []string{"spaces=false", "spaces=true"}},
		{"wrap", "right right right", []string{"wrap=window", "wrap=column", "wrap=off"}},
		{"wrap", "enter", []string{"wrap=window"}},
		{"lang", "right x", nil},
		{"lang", "enter g o enter", []string{"lang=go"}},
		{"lang", "enter g o esc", nil},
		{"lang", "enter g o down", []string{"lang=go"}},
		{"save", "right", []string{"save=delay"}},
		{"save", "left", nil},
		{"save", "enter down enter", []string{"save=delay"}},
		{"save", "enter down esc", nil},
		{"contrast", "right", []string{"contrast=51"}},
		{"contrast", "enter right right esc", nil},
		{"contrast", "enter right right enter", []string{"contrast=52"}},
		{"size", "left", []string{"size=11"}},
	} {
		t.Run(tt.key+" "+tt.keys, func(t *testing.T) {
			var c config
			bubble(t, 80, 30, func() *Model { return editor(&c) }, func(hs *harness) {
				if !hs.m.SetCursor(tt.key) {
					t.Fatal("no such setting")
				}
				hs.draw()
				hs.press(strings.Fields(tt.keys)...)
				hs.wantChanges(tt.changes...)
				if hs.m.Editing() {
					t.Errorf("it's still edited\n%s", hs.out)
				}
				if !strings.Contains(tt.keys, "down") {
					hs.wantCursor(tt.key)
				}
			})
		})
	}
}

// While a setting is edited, the keys of the inspector type.
func TestTyping(t *testing.T) {
	var c config
	bubble(t, 80, 30, func() *Model { return editor(&c) }, func(hs *harness) {
		hs.m.SetCursor("lang")
		hs.press("enter")
		hs.typed("rum/[h]")
		hs.press("enter")
		hs.wantChanges("lang=rum/[h]")
		if c.Language != "rum/[h]" {
			t.Errorf("the variable is %q", c.Language)
		}
	})
}

// A value that the control refuses doesn't end the edit, and moving on puts the old one back.
func TestInvalid(t *testing.T) {
	name := "a"
	bubble(t, 60, 14, func() *Model {
		return New(
			Setting("name", "Name", input.NewText().Required(true)).Bind(&name),
			Setting("b", "B", control.NewSwitch("")),
		)
	}, func(hs *harness) {
		hs.press("enter", "backspace", "enter")
		if !hs.m.Editing() {
			t.Fatalf("the edit ended\n%s", hs.out)
		}
		hs.wantChanges()
		hs.press("down")
		hs.wantValue("name", "a")
		hs.wantChanges()
		hs.wantCursor("b")
	})
}

func TestUndo(t *testing.T) {
	var c config
	bubble(t, 80, 30, func() *Model { return editor(&c) }, func(hs *harness) {
		// Steps in quick succession are one change.
		hs.press("right", "right", "right")
		hs.pass(2 * time.Second)
		hs.press("right")
		hs.press("down", "left")
		hs.changes = nil
		hs.press("down", "down", "u")
		hs.wantChanges("-spaces") // it wasn't set before
		hs.wantCursor("spaces")
		hs.wantModified("tab", "wrap")
		hs.has("undid Insert spaces")
		hs.press("u", "u", "u")
		hs.wantChanges("tab=5", "tab=2")
		hs.press("U", "U", "U", "U")
		hs.wantChanges("tab=5", "tab=6", "spaces=false")
		// A new change ends what can be done again.
		hs.press("u", "up", "left", "U")
		hs.wantChanges("-spaces", "tab=5")
	})
}

// An undo of what wasn't set takes it out of the file again.
func TestUndoUnsets(t *testing.T) {
	var c config
	bubble(t, 80, 30, func() *Model { return editor(&c) }, func(hs *harness) {
		hs.m.SetCursor("size")
		hs.press("right", "u")
		hs.wantChanges("size=13", "-size")
		if c.Size != nil {
			t.Errorf("it's %d", *c.Size)
		}
	})
}

func TestSave(t *testing.T) {
	var c config
	var saves [][]Change
	var fail error
	took := time.Duration(0)
	bubble(t, 80, 30, func() *Model {
		return editor(&c).SaveWith(func(cs []Change) error {
			time.Sleep(took)
			saves = append(saves, cs)
			return fail
		})
	}, func(hs *harness) {
		keys := func() []string {
			var out []string
			for _, cs := range saves {
				all := make([]string, len(cs))
				for i, c := range cs {
					all[i] = fmt.Sprintf("%s=%v,%v,%v", c.Key, c.Value, c.Was, c.Unset)
				}
				out = append(out, strings.Join(all, " "))
			}
			saves = nil
			return out
		}
		want := func(want ...string) {
			t.Helper()
			if got := keys(); !slices.Equal(got, want) {
				t.Fatalf("saved %q, want %q", got, want)
			}
		}
		hs.press("right")
		want("tab=3,2,false")
		hs.has("✓ saved")
		hs.pass(3 * time.Second)
		hs.hasNot("saved")

		// What couldn't be saved goes with the next one.
		fail = errors.New("the disk is full")
		hs.press("right")
		want("tab=4,3,false")
		hs.has("✗ the disk is full · ctrl+s retry", "! Tab size")
		hs.press("down", "left")
		want("tab=4,3,false spaces=false,true,false")
		fail = nil
		hs.press("ctrl+s")
		want("tab=4,3,false spaces=false,true,false")
		hs.hasNot("full", "! ")
		hs.press("ctrl+s")
		want()

		// An error of one setting shows under it.
		fail = At("spaces", errors.New("only on weekdays"))
		hs.press("r")
		want("spaces=true,false,true")
		hs.has("✗ only on weekdays")
		fail = nil
		hs.click("Insert spaces", "!")
		want("spaces=true,false,true")
		hs.hasNot("weekdays")
	})
}

// Only one save runs at a time. What changes meanwhile goes with the next one.
func TestSaveSlowly(t *testing.T) {
	var c config
	var saves []string
	bubble(t, 80, 30, func() *Model {
		return editor(&c).SaveWith(func(cs []Change) error {
			time.Sleep(time.Second)
			for _, c := range cs {
				saves = append(saves, fmt.Sprintf("%s=%v", c.Key, c.Value))
			}
			return nil
		})
	}, func(hs *harness) {
		// The harness leaves a save that takes time to a goroutine, so run it by hand.
		hs.m.OnChange(func(ChangeMsg) tea.Cmd { return nil })
		first, _ := hs.m.Step(1)
		hs.m.Step(1)
		hs.m.Step(1)
		if !hs.m.IsSaving() {
			t.Fatal("it isn't saving")
		}
		hs.pass(time.Second)
		hs.has("saving…")
		msg := saveMsg(first)
		if msg == nil {
			t.Fatal("no save")
		}
		cmd, _ := hs.m.Update(msg, hs.r.Frame())
		msg = saveMsg(cmd)
		if msg == nil {
			t.Fatal("no second save")
		}
		hs.m.Update(msg, hs.r.Frame())
		if want := []string{"tab=3", "tab=5"}; !slices.Equal(saves, want) {
			t.Errorf("saved %q, want %q", saves, want)
		}
		if hs.m.IsSaving() {
			t.Error("it's still saving")
		}
	})
}

// A save goes on while the settings are loaded again, and the next one still waits for it.
func TestLoadWhileSaving(t *testing.T) {
	var c config
	var saves []string
	bubble(t, 80, 30, func() *Model {
		return editor(&c).SaveWith(func(cs []Change) error {
			for _, c := range cs {
				saves = append(saves, fmt.Sprintf("%s=%v", c.Key, c.Value))
			}
			return errors.New("full")
		})
	}, func(hs *harness) {
		hs.m.OnChange(func(ChangeMsg) tea.Cmd { return nil })
		first, _ := hs.m.Step(1)
		hs.m.Load()
		hs.m.SetCursor("spaces")
		if second, _ := hs.m.Step(-1); saveMsg(second) != nil {
			t.Fatal("two saves run at once")
		}
		cmd, _ := hs.m.Update(saveMsg(first), hs.r.Frame())
		if hs.m.why != nil || !hs.m.IsSaving() {
			t.Errorf("the first save ended the second: %v, saving %v", hs.m.why, hs.m.IsSaving())
		}
		hs.m.Update(saveMsg(cmd), hs.r.Frame())
		if want := []string{"tab=3", "spaces=false"}; !slices.Equal(saves, want) || hs.m.why == nil || hs.m.IsSaving() {
			t.Errorf("saved %q, want %q, error %v, saving %v", saves, want, hs.m.why, hs.m.IsSaving())
		}
	})
}

// saveMsg runs cmd until it has the message of a save.
func saveMsg(cmd tea.Cmd) tea.Msg {
	if cmd == nil {
		return nil
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		for _, c := range msg {
			if m := saveMsg(c); m != nil {
				return m
			}
		}
	case savedMsg:
		return msg
	}
	return nil
}

func TestSetErr(t *testing.T) {
	var c config
	bubble(t, 80, 30, func() *Model { return editor(&c) }, func(hs *harness) {
		hs.m.SetErr(errors.Join(At("tab", errors.New("too odd")), errors.New("no file"), At("nope", errors.New("gone"))))
		hs.draw()
		hs.has("✗ too odd", "✗ no file")
		hs.m.SetErr(nil)
		hs.draw()
		hs.hasNot("✗")
	})
	if At("a", nil) != nil {
		t.Error("an error of nil")
	}
}

func TestSearch(t *testing.T) {
	var c config
	bubble(t, 80, 30, func() *Model { return editor(&c).Fold("Files", true) }, func(hs *harness) {
		hs.hasNot("Exclude")
		hs.press("/")
		hs.typed("hide")
		hs.has("Exclude", "1 found")
		hs.hasNot("Tab size", "Looks")
		hs.wantCursor("exclude")
		// The arrows work while typing, and enter goes back to the settings.
		for range 4 {
			hs.press("backspace")
		}
		hs.typed("editor")
		hs.press("down")
		hs.wantCursor("spaces")
		hs.press("enter", "left")
		hs.wantChanges("spaces=false")
		hs.press("esc")
		hs.has("Tab size", "Looks")
		hs.hasNot("Exclude")
		hs.wantCursor("spaces")

		hs.press("/")
		hs.typed("zzz")
		hs.has("Nothing matches “zzz”", "esc shows every setting")
		hs.press("esc")
		hs.wantCursor("spaces")
	})
}

func TestOnlyModified(t *testing.T) {
	var c config
	bubble(t, 80, 30, func() *Model { return editor(&c) }, func(hs *harness) {
		hs.press("m")
		hs.has("Tab size", "Word wrap", "● 2 modified ×")
		hs.hasNot("Insert spaces", "Files")
		hs.press("m")
		hs.has("Insert spaces", "Files")
		hs.click("modified", "● 2 modified")
		hs.hasNot("Insert spaces")
		hs.click("modified", "● 2 modified")
		hs.has("Insert spaces")
	})
}

// A setting that depends on another comes and goes with it.
func TestWhen(t *testing.T) {
	on := false
	bubble(t, 60, 14, func() *Model {
		return New(
			Setting("proxy", "Use a proxy", control.NewSwitch("")).Bind(&on),
			Setting("host", "Host", input.NewText()).When(func() bool { return on }),
			Category("More", Setting("x", "X", input.NewText())).When(func() bool { return on }),
		)
	}, func(hs *harness) {
		hs.hasNot("Host", "More")
		if hs.m.SetCursor("host") {
			t.Error("the cursor went to what isn't shown")
		}
		hs.press("enter")
		hs.has("Host", "More", "X")
		hs.press("enter")
		hs.hasNot("Host", "More")
	})
}

func TestLocked(t *testing.T) {
	bell := true
	bubble(t, 70, 14, func() *Model {
		return New(Setting("bell", "Bell", control.NewSwitch("")).Bind(&bell).Default(false).Locked("managed by ACME"))
	}, func(hs *harness) {
		for _, k := range []string{"enter", "left", "r"} {
			hs.press(k)
			hs.wantChanges()
			hs.has("Bell is managed by ACME", "⊘ managed by ACME")
			hs.pass(3 * time.Second)
		}
		hs.m.byKey["bell"].Locked("")
		hs.press("enter")
		hs.wantChanges("bell=false")
	})
}

// A button has no value, so its row only runs it.
func TestButton(t *testing.T) {
	pressed := 0
	bubble(t, 60, 14, func() *Model {
		return New(Setting("cache", "Cache", control.NewButton("Clear").
			OnPress(func() tea.Cmd { pressed++; return nil })))
	}, func(hs *harness) {
		hs.press("enter", "right", "r")
		if pressed != 1 {
			t.Errorf("pressed %d times", pressed)
		}
		hs.wantChanges()
		hs.hasNot("default")
	})
}

func TestFold(t *testing.T) {
	var c config
	bubble(t, 80, 30, func() *Model { return editor(&c) }, func(hs *harness) {
		hs.press("down", "down", "down", "left") // text has no steps, so left goes to the category
		hs.has("▾ Editor", "4 settings", "How text is typed.")
		hs.press("left")
		hs.has("▸ Editor")
		hs.hasNot("Tab size")
		hs.press("left", "right", "enter", "enter")
		hs.has("▾ Editor", "Tab size")
		hs.click("Files", "Files")
		hs.hasNot("Exclude")
		if !hs.m.SetCursor("exclude") {
			t.Fatal("no cursor")
		}
		hs.draw()
		hs.has("Exclude")
	})
}

func TestCategoryKeys(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		arrange Arrangement
		want    []string
	}{
		{Sections, []string{"", "", "", ""}},
		{Flat, []string{"save", "contrast", "contrast", "save"}},
		{Split, []string{"save", "contrast", "contrast", "save"}},
		{Tabbed, []string{"save", "contrast", "contrast", "save"}},
	} {
		t.Run(tt.arrange.String(), func(t *testing.T) {
			var c config
			bubble(t, 90, 30, func() *Model { return editor(&c).Arrange(tt.arrange) }, func(hs *harness) {
				for i, k := range []string{"]", "]", "]", "["} {
					hs.press(k)
					hs.wantCursor(tt.want[i])
				}
				hs.run(hs.m.Show("Editor"))
				if tt.arrange != Sections {
					hs.wantCursor("tab")
				}
			})
		})
	}
}

// In the split, tab goes between the categories and the settings, and leaves at the ends.
func TestSplit(t *testing.T) {
	var c config
	bubble(t, 90, 24, func() *Model { return editor(&c).Arrange(Split) }, func(hs *harness) {
		hs.has("Editor", "Files", "Tab size")
		hs.hasNot("Exclude")
		hs.press("shift+tab", "down")
		hs.has("Exclude")
		hs.hasNot("Tab size")
		hs.press("tab", "right")
		hs.wantChanges("save=delay")
		hs.press("down", "left", "down", "enter")
		hs.has("Contrast")
		hs.press("right")
		hs.wantChanges("contrast=51")
		hs.click("Editor", "Editor")
		hs.has("Tab size")

		// A search looks in all of them.
		hs.press("/")
		hs.typed("tree")
		hs.has("Exclude", "Files ──")
		hs.press("esc")

		// In a narrow pane the categories are tabs, and the keys go to the settings.
		hs.press("shift+tab")
		hs.w = 50
		hs.draw()
		hs.send(tea.WindowSizeMsg{Width: 50, Height: 24})
		hs.click("Looks", "Looks")
		hs.press("right")
		hs.wantChanges("contrast=52")
	})
}

func TestMouse(t *testing.T) {
	var c config
	bubble(t, 80, 30, func() *Model { return editor(&c) }, func(hs *harness) {
		// The mark and the button reset.
		hs.click("Word wrap", "○")
		hs.wantChanges("-wrap")
		hs.wantCursor("wrap")
		hs.click("Tab size", "↺")
		hs.wantChanges("-tab")
		hs.wantCursor("tab")

		// A click on a control changes it, and moves the cursor there.
		at := hs.at("Insert spaces", "━")
		hs.send(tea.MouseClickMsg(at), tea.MouseReleaseMsg(at))
		hs.wantChanges("spaces=false")
		hs.wantCursor("spaces")
		hs.press("right")
		hs.wantChanges("spaces=true")
		hs.click("Word wrap", "›")
		hs.wantChanges("wrap=window")

		// One on a field starts an edit there, and one elsewhere ends it.
		at = hs.at("Server", "Server")
		at.X = hs.at("Word wrap", "‹").X + 3
		hs.send(tea.MouseClickMsg(at), tea.MouseReleaseMsg(at))
		hs.wantCursor("lang")
		if !hs.m.Editing() {
			t.Fatalf("no edit\n%s", hs.out)
		}
		hs.typed("go")
		hs.click("Insert spaces", "Insert")
		hs.wantChanges("lang=go")
		hs.wantCursor("spaces")

		// A select opens, and a click picks.
		hs.click("Auto save", "▾")
		hs.pass(time.Second)
		hs.click("after a delay", "after")
		hs.wantChanges("save=delay")
		hs.wantCursor("save")
		if hs.m.Editing() {
			t.Error("still editing")
		}

		// A double click on the label changes it.
		at = hs.at("Insert spaces", "Insert")
		for range 2 {
			hs.send(tea.MouseClickMsg(at), tea.MouseReleaseMsg(at))
		}
		hs.wantChanges("spaces=false")

		// The button of a category shows under the pointer.
		hs.hover("Looks")
		hs.hasNot("reset all")
		hs.hover("Editor")
		hs.click("Editor", "↺ reset all")
		hs.wantChanges("-spaces", "-wrap", "-lang")
		hs.has("▾ Editor")
	})
}

// Once the focus goes elsewhere, what's typed is kept.
func TestBlur(t *testing.T) {
	var c config
	bubble(t, 80, 30, func() *Model { return editor(&c) }, func(hs *harness) {
		hs.m.SetCursor("lang")
		hs.press("enter", "g", "o")
		hs.focus.Set("elsewhere")
		hs.send(tea.WindowSizeMsg{Width: 80, Height: 30})
		hs.wantChanges("lang=go")
		hs.press("down")
		hs.wantCursor("lang")
	})
}

func TestLoad(t *testing.T) {
	var c config
	bubble(t, 80, 30, func() *Model { return editor(&c) }, func(hs *harness) {
		hs.press("right")
		hs.wantChanges("tab=3")
		c.Tab, c.Contrast = 7, 20
		hs.m.Load()
		hs.draw()
		hs.wantValue("tab", 7)
		hs.wantValue("contrast", 20)
		hs.wantCursor("tab")
		hs.press("u")
		hs.wantChanges()
		hs.m.SetValue("tab", 5)
		hs.wantValue("tab", 5)
		if c.Tab != 5 {
			t.Errorf("the variable is %d", c.Tab)
		}
		hs.wantChanges()
	})
}

// A program that routes keys itself gives them to HandleKey, without a frame if it has none.
func TestHandleKey(t *testing.T) {
	t.Parallel()
	var c config
	m := editor(&c).Arrange(Split)
	for _, k := range []string{"right", "down", "left", "down", "down", "enter", "g", "o", "enter", "/", "x", "esc", "shift+tab", "down"} {
		if _, used := m.HandleKey(press(k), nil); !used {
			t.Errorf("%s wasn't used", k)
		}
	}
	if c.Tab != 3 || c.Spaces || c.Language != "go" {
		t.Errorf("%+v", c)
	}
	m.Update(tea.WindowSizeMsg{}, nil)
	m.Blur()
	if _, used := m.HandleKey(press("down"), nil); used {
		t.Error("it used a key without focus")
	}
}

func TestRebind(t *testing.T) {
	var c config
	bubble(t, 80, 30, func() *Model {
		km, err := key.NewMap(map[string][]string{"props.reset": {"x"}})
		if err != nil {
			t.Fatal(err)
		}
		return editor(&c).Rebind(km)
	}, func(hs *harness) {
		hs.press("r")
		hs.wantChanges()
		hs.press("x")
		hs.wantChanges("-tab")
	})
}

func TestPanics(t *testing.T) {
	t.Parallel()
	for name, fn := range map[string]func(){
		"same key": func() {
			New(Setting("a", "A", input.NewText()), Category("B", Setting("a", "A", input.NewText())))
		},
		"bind":    func() { Setting("a", "A", control.NewSwitch("")).Bind(new(string)) },
		"default": func() { Setting("a", "A", input.NewNumber()).Default("four") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			defer func() {
				if recover() == nil {
					t.Error("no panic")
				}
			}()
			fn()
		})
	}
}

// Every arrangement and look draws in any size.
func TestSizes(t *testing.T) {
	t.Parallel()
	for _, a := range Arrangements() {
		for _, l := range Looks() {
			t.Run(a.String()+"-"+l.String(), func(t *testing.T) {
				t.Parallel()
				var c config
				m := editor(&c).Title("Settings").Arrange(a).Look(l)
				r := bloom.New()
				for w := 0; w < 80; w += 1 + w/8 {
					for _, h := range []int{0, 1, 2, 3, 5, 12, 20} {
						r.Render(w, h, m.Boxed(h%2 == 0))
					}
				}
			})
		}
	}
}

// Where a label and its control don't fit beside each other, neither is cut.
func TestNarrow(t *testing.T) {
	t.Parallel()
	for _, a := range Arrangements() {
		for _, l := range Looks() {
			t.Run(a.String()+"-"+l.String(), func(t *testing.T) {
				t.Parallel()
				m := New(
					Setting("shape", "Cursor shape", control.NewChoice(options("bar", "block", "line")...).Look(control.Segments)),
					Setting("around", "Lines around the cursor", input.NewNumber()),
					Setting("contrast", "Contrast", control.NewSlider()),
					Setting("trim", "Trim trailing spaces", control.NewSwitch("")),
				).Arrange(a).Look(l)
				r := bloom.New()
				for w := 36; w <= 100; w++ {
					out := ansi.Strip(r.Render(w, 40, m))
					for _, want := range []string{"Cursor shape", "│ bar  block  line │", "Lines around the cursor", " + ", "Contrast", "Trim trailing spaces"} {
						if !strings.Contains(out, want) {
							t.Fatalf("%d cells wide, %q is cut:\n%s", w, want, out)
						}
					}
				}
			})
		}
	}
}

// The search has all the space that the title and the count don't need, and keeps it while
// the count makes way for a note.
func TestSearchWidth(t *testing.T) {
	var c config
	bubble(t, 42, 20, func() *Model { return editor(&c).SaveWith(func([]Change) error { return nil }) }, func(hs *harness) {
		width := func(want int) {
			t.Helper()
			if r, _ := hs.r.Frame().Rect(hs.m.search.ID()); r.Dx() != want {
				t.Errorf("the search is %d cells wide, want %d:\n%s", r.Dx(), want, hs.out)
			}
		}
		const around = 2 + 2 // what's at both sides, and before the count
		width(hs.w - around - len("o 2 modified"))
		hs.press("right")
		hs.has("✓ saved")
		width(hs.w - around - len("o 2 modified"))
		hs.w = 30
		hs.draw()
		width(hs.w - around - ansi.StringWidth("✓ saved"))
		time.Sleep(time.Minute)
		hs.draw()
		width(hs.w - around - len("o 2"))
		hs.w = 120
		hs.draw()
		width(hs.w - around - len("o 2 modified"))
	})
}

// The program can change the setting that's being edited. Esc puts that value back then.
func TestSetValueWhileEditing(t *testing.T) {
	var c config
	bubble(t, 80, 30, func() *Model { return editor(&c) }, func(hs *harness) {
		hs.m.SetCursor("exclude")
		hs.press("enter", "x")
		hs.m.SetValue("exclude", "vendor")
		hs.press("esc")
		if c.Exclude != "vendor" || len(hs.changes) > 0 {
			t.Errorf("it's %q, with the changes %q", c.Exclude, hs.changes)
		}
	})
}

// An edit ends, and is kept, once its setting is no longer in sight.
func TestHideWhileEditing(t *testing.T) {
	var c config
	bubble(t, 80, 30, func() *Model { return editor(&c) }, func(hs *harness) {
		hs.m.SetCursor("lang")
		hs.press("enter", "x")
		hs.m.OnlyModified(true)
		hs.send(struct{}{}) // whatever comes next
		hs.press("y")
		if hs.m.Editing() || c.Language != "x" {
			t.Errorf("editing %v, and the language is %q", hs.m.Editing(), c.Language)
		}
	})
}

// An edit also ends when [Row.When] hides its setting, and when the program moves the cursor or
// searches.
// What was typed is saved.
func TestLeaveWhileEditing(t *testing.T) {
	t.Parallel()
	for name, leave := range map[string]func(m *Model, shown *bool){
		"when":   func(_ *Model, shown *bool) { *shown = false },
		"cursor": func(m *Model, _ *bool) { m.SetCursor("tab") },
		"search": func(m *Model, _ *bool) { m.Search("tab") },
	} {
		t.Run(name, func(t *testing.T) {
			var c config
			shown, saved := true, 0
			bubble(t, 80, 30, func() *Model {
				m := editor(&c).SaveWith(func(cs []Change) error { saved += len(cs); return nil })
				m.byKey["lang"].When(func() bool { return shown })
				return m
			}, func(hs *harness) {
				hs.m.SetCursor("lang")
				hs.press("enter", "x")
				leave(hs.m, &shown)
				hs.send(struct{}{})
				if hs.m.Editing() || c.Language != "x" || saved != 1 || hs.m.IsSaving() {
					t.Errorf("editing %v, the language is %q, saved %d, saving %v", hs.m.Editing(), c.Language, saved, hs.m.IsSaving())
				}
			})
		})
	}
}

// While searching, the keys for the categories pass over those without a match.
func TestSearchCategories(t *testing.T) {
	t.Parallel()
	m := New(
		Category("One", Setting("a", "alpha", control.NewSwitch(""))),
		Category("Two", Setting("b", "beta", control.NewSwitch(""))),
		Category("Three", Setting("c", "alpine", control.NewSwitch(""))),
	).Search("al")
	for _, a := range Arrangements() {
		m.Arrange(a).SetCursor("a")
		m.stepPage(1)
		at := m.section()
		m.stepPage(-1)
		if back := m.section(); at == nil || at.title != "Three" || back.title != "One" {
			t.Errorf("%s: it goes to %v, and back to %v", a, at, back)
		}
	}
}

// The cursor stays on its setting when the settings are replaced, whatever page it's on.
func TestSetItemsCursor(t *testing.T) {
	t.Parallel()
	items := func() []Item {
		return []Item{
			Category("One", Setting("a", "A", control.NewSwitch(""))),
			Category("Two", Setting("b", "B", control.NewSwitch("")), Setting("c", "C", control.NewSwitch(""))),
		}
	}
	for _, a := range Arrangements() {
		m := New(items()...).Arrange(a)
		m.SetCursor("c")
		m.SetItems(items()...)
		if at, _ := m.Cursor(); at != "c" {
			t.Errorf("%s: the cursor is on %q", a, at)
		}
	}
}

// A date keeps the cursor of its calendar while the settings are drawn.
func TestDate(t *testing.T) {
	day := datetime.Date{Year: 2027, Month: 1, Day: 10}
	bubble(t, 80, 30, func() *Model {
		return New(Setting("day", "Day", datetime.NewPicker(datetime.NewCalendar())).Bind(&day))
	}, func(hs *harness) {
		hs.has("default none")
		hs.press("enter", "right", "right", "right", "enter")
		if want := (datetime.Date{Year: 2027, Month: 1, Day: 13}); day != want {
			t.Errorf("it's %v, want %v", day, want)
		}
	})
}

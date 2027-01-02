// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package rebind

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	tea "charm.land/bubbletea/v2"
)

// at returns an editor with the cursor on the binding with the given ID.
func at(id string, overrides map[string][]string) func() *Model {
	return func() *Model {
		m := editor(overrides)
		m.SetCursor(id)
		return m
	}
}

func TestList(t *testing.T) {
	bubble(t, 110, 30, func() *Model {
		return editor(map[string][]string{"files.down": {"n"}, "files.up": {"up", "k"}})
	}, func(hs *harness) {
		// The widgets with a title come first, and a disabled binding isn't there.
		if app, files := hs.at("Program", "Program"), hs.at("Files", "Files"); app.Y > files.Y {
			t.Errorf("Program is under Files:\n%s", hs.out)
		}
		hs.hasNot("app.off")
		hs.has("files.delete", "[g] then [g] [home]")
		if got := hs.line("files.down"); !strings.HasPrefix(got, "● down") || !strings.HasSuffix(got, "↺ down, j") {
			t.Errorf("a modified binding shows as %q", got)
		}
		if got := hs.line("files.up"); !strings.HasPrefix(got, "○ up") {
			t.Errorf("one that's set to its default shows as %q", got)
		}
		hs.wantModified("files.down", "files.up")
		// The widgets' bindings don't conflict by default, though two have enter.
		hs.hasNot("conflict")
	})
}

func TestRecord(t *testing.T) {
	t.Parallel()
	t.Run("press", func(t *testing.T) {
		bubble(t, 80, 24, at("files.delete", nil), func(hs *harness) {
			hs.press("enter")
			hs.has("press a key…", "esc cancel", "type it", "remove")
			if !hs.m.Recording() {
				t.Error("it isn't recording")
			}
			hs.press("ctrl+d")
			hs.has("[ctrl+d] …", "enter keep", "backspace back")
			hs.wantChanges()
			hs.pass(time.Second)
			hs.wantChanges("files.delete=ctrl+d")
			hs.wantKeys("files.delete", "ctrl+d")
			hs.has("bound delete to ctrl+d")
			hs.pass(noteFor)
			hs.hasNot("bound delete")
			if got := hs.m.Overrides(); len(got) != 1 || !slices.Equal(got["files.delete"], []string{"ctrl+d"}) {
				t.Errorf("the overrides are %v", got)
			}
		})
	})
	t.Run("sequence", func(t *testing.T) {
		bubble(t, 80, 24, at("files.delete", nil), func(hs *harness) {
			hs.press("enter", "g")
			hs.pass(900 * time.Millisecond)
			hs.press("x") // it waits for a second from here
			hs.pass(900 * time.Millisecond)
			hs.has("[g] then [x] …")
			hs.press("z", "backspace", "enter")
			hs.wantChanges("files.delete=g x")
			hs.pass(5 * time.Second) // the waits don't end anything else
			hs.press("enter", "y")
			hs.pass(500 * time.Millisecond)
			hs.has("[y] …")
			hs.press("esc")
			hs.wantChanges()
		})
	})
	t.Run("nothing else gets the keys", func(t *testing.T) {
		bubble(t, 80, 24, at("files.delete", nil), func(hs *harness) {
			quit := key.New("quit.now", "quit", "ctrl+c")
			hs.m.Keys(key.Do(quit, func() tea.Cmd { t.Error("ctrl+c quit the program"); return nil }))
			hs.draw()
			hs.press("enter", "ctrl+c", "down", "enter")
			hs.wantChanges("files.delete=ctrl+c down")
		})
	})
	t.Run("enter and backspace", func(t *testing.T) {
		bubble(t, 80, 24, at("app.quit", nil), func(hs *harness) {
			hs.press("enter", "enter")
			hs.pass(time.Second)
			hs.wantChanges("app.quit=enter,ctrl+c")
			hs.press("enter", "backspace", "enter")
			hs.wantChanges("app.quit=backspace,ctrl+c")
			hs.press("enter", "x", "backspace") // nothing is pressed again
			hs.pass(2 * time.Second)
			hs.has("press a key…")
		})
	})
	t.Run("modifiers and repeats", func(t *testing.T) {
		bubble(t, 80, 24, at("files.delete", nil), func(hs *harness) {
			hs.press("enter")
			hs.send(tea.KeyPressMsg{Code: tea.KeyLeftCtrl, Mod: tea.ModCtrl}, tea.KeyPressMsg{Code: 'w', Text: "w", IsRepeat: true})
			hs.has("press a key…")
			hs.press("w", "enter")
			hs.wantChanges("files.delete=w")
		})
	})
	t.Run("a wait of its own", func(t *testing.T) {
		bubble(t, 80, 24, func() *Model { return at("files.delete", nil)().Wait(0) }, func(hs *harness) {
			hs.press("enter", "w")
			hs.pass(0)
			hs.wantChanges("files.delete=w")
		})
	})
	t.Run("the focus leaves", func(t *testing.T) {
		bubble(t, 80, 24, at("files.delete", nil), func(hs *harness) {
			hs.press("enter", "w")
			hs.focus.Clear()
			hs.pass(2 * time.Second)
			hs.wantChanges()
			if hs.m.Recording() {
				t.Error("it still records")
			}
		})
	})
}

func TestPick(t *testing.T) {
	bubble(t, 80, 24, at("files.up", nil), func(hs *harness) {
		hs.press("right", "enter", "w", "enter")
		hs.wantChanges("files.up=up,w")
		hs.press("right", "right", "right", "enter", "z", "enter") // the "+"
		hs.wantChanges("files.up=up,w,z")
		hs.press("a", "ctrl+u", "enter")
		hs.wantChanges("files.up=up,w,z,ctrl+u")
		hs.press("left", "left", "left", "left", "x")
		hs.wantChanges("files.up=w,z,ctrl+u")
		// It has this one already, so the cursor goes there.
		hs.press("a", "z", "enter")
		hs.has("up has z already")
		hs.press("delete")
		hs.wantChanges("files.up=w,ctrl+u")
		hs.press("backspace", "x")
		hs.wantChanges("files.up=w", "files.up=")
		hs.has("turned up off")
		if got := hs.line("up  "); !strings.Contains(got, "off") {
			t.Errorf("a binding without keys shows as %q", got)
		}
		hs.press("x") // there's none left
		hs.wantChanges()
		hs.press("enter", "up", "enter")
		hs.press("a", "k", "enter") // the default keys are still set, until a reset
		hs.wantChanges("files.up=up", "-files.up")
		hs.wantModified()
	})
}

func TestType(t *testing.T) {
	bubble(t, 80, 24, at("files.delete", nil), func(hs *harness) {
		hs.press("e")
		hs.has("such as ctrl+s, esc or g g")
		hs.typed("ctl+x")
		hs.press("enter")
		hs.has(`✗ unknown key "ctl+x"`)
		for range 5 {
			hs.press("backspace")
		}
		hs.hasNot("✗")
		hs.typed("esc")
		hs.press("enter")
		hs.wantChanges("files.delete=esc")
		hs.press("e", "space", "enter") // nothing
		hs.press("e", "q", "esc")
		hs.wantChanges()
		hs.press("e")
		hs.typed("  space   d ")
		hs.press("enter")
		hs.wantChanges("files.delete=space d")
	})
}

func TestConflict(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name string
		keys []string
		want []string
	}{
		{"swap", []string{"s"}, []string{"files.delete=k", "files.up=up,d"}},
		{"first answer", []string{"enter"}, []string{"files.delete=k", "files.up=up,d"}},
		{"unbind", []string{"u"}, []string{"files.delete=k", "files.up=up"}},
		{"both", []string{"b"}, []string{"files.delete=k"}},
		{"both, picked", []string{"right", "right", "enter"}, []string{"files.delete=k"}},
		{"cancel", []string{"esc"}, nil},
		{"cancel, picked", []string{"left", "enter"}, nil},
		{"another key", []string{"k", "ctrl+c", "down", "esc"}, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			bubble(t, 80, 24, at("files.delete", nil), func(hs *harness) {
				hs.press("enter", "k")
				hs.has("! also up (files.up)") // before it's bound
				hs.press("enter")
				hs.has("! k is also up (files.up)", "Swap", "Unbind the other", "Keep both", "Cancel")
				hs.wantChanges()
				hs.press(tt.keys...)
				hs.wantChanges(tt.want...)
				hs.hasNot("Keep both")
				hs.wantCursor("files.delete")
				hs.press("ctrl+z") // as one step
				hs.wantModified()
			})
		})
	}
	t.Run("one more key can't be swapped", func(t *testing.T) {
		bubble(t, 80, 24, at("files.delete", nil), func(hs *harness) {
			hs.press("a", "k", "enter")
			hs.hasNot("Swap")
			hs.press("s", "enter")
			hs.wantChanges("files.delete=d,k", "files.up=up")
		})
	})
	t.Run("a swap that would conflict", func(t *testing.T) {
		// Up can't have d, since delete would keep it.
		bubble(t, 80, 24, at("files.delete", map[string][]string{"files.open": {"d"}}), func(hs *harness) {
			hs.press("enter", "k", "enter")
			hs.hasNot("Swap")
		})
	})
	t.Run("more than one", func(t *testing.T) {
		bubble(t, 80, 24, at("files.delete", nil), func(hs *harness) {
			hs.press("enter", "enter", "enter")
			hs.has("enter is also open (files.open) and keep the name (files.keep)")
			hs.has("Unbind the others", "Keep all")
			hs.press("u")
			hs.wantChanges("files.delete=enter", "files.open=", "files.keep=")
		})
	})
	t.Run("shared by default", func(t *testing.T) {
		bubble(t, 80, 24, at("files.open", nil), func(hs *harness) {
			hs.press("a", "f2", "enter", "down")
			hs.m.SetCursor("files.keep")
			hs.press("a", "f2", "enter")
			hs.wantChanges("files.open=enter,f2", "files.keep=enter,f2")
		})
	})
	t.Run("another widget", func(t *testing.T) {
		bubble(t, 80, 24, at("files.delete", nil), func(hs *harness) {
			hs.press("enter", "q", "enter")
			hs.wantChanges("files.delete=q")
		})
	})
	t.Run("from the file", func(t *testing.T) {
		bubble(t, 80, 24, at("app.quit", map[string][]string{"files.delete": {"k"}}), func(hs *harness) {
			hs.has("! 1 conflict", "! also up", "! also delete")
			hs.press("c")
			hs.wantCursor("files.delete")
			hs.press("c")
			hs.wantCursor("files.up")
			hs.press("c")
			hs.wantCursor("files.delete")
			hs.m.Search("quit")
			hs.press("c") // leaves the search, as it isn't there
			hs.wantCursor("files.delete")
			if got := hs.m.Query(); got != "" {
				t.Errorf("the search is still for %q", got)
			}
			hs.click("conflict", "conflict")
			hs.wantCursor("files.up")
			hs.click("● delete", "! also up")
			hs.wantCursor("files.up")
			hs.m.Search("delete")
			hs.draw()
			hs.click("● delete", "! also up") // the search leaves it out
			hs.wantCursor("files.up")
			hs.press("right", "x")
			hs.hasNot("conflict")
		})
	})
}

// A key that a sequence starts with works, but waits. That's said rather than asked.
func TestWaits(t *testing.T) {
	t.Parallel()
	t.Run("key", func(t *testing.T) {
		bubble(t, 80, 24, at("files.delete", nil), func(hs *harness) {
			hs.press("enter", "g")
			hs.has("~ g (delete) waits a moment, in case it's g g (first)")
			hs.press("x") // isn't the start of it anymore
			hs.hasNot("~")
			hs.press("backspace")
			hs.has("~ g (delete)")
			hs.press("enter")
			hs.wantChanges("files.delete=g")
			hs.hasNot("conflict")
			if got := hs.line("● delete"); !strings.Contains(got, "~ waits for g g") {
				t.Errorf("the binding shows as %q", got)
			}
			hs.click("● delete", "~ waits")
			hs.wantCursor("files.top")
			hs.press("x")
			hs.hasNot("~")
		})
	})
	t.Run("sequence", func(t *testing.T) {
		bubble(t, 80, 24, at("files.delete", nil), func(hs *harness) {
			hs.press("enter", "j", "j")
			hs.has("~ j (down) waits a moment, in case it's j j (delete)")
			hs.press("enter")
			hs.wantChanges("files.delete=j j")
			if got := hs.line("down  "); !strings.Contains(got, "~ waits for j j") {
				t.Errorf("the other binding shows as %q", got)
			}
		})
	})
	t.Run("another widget", func(t *testing.T) {
		bubble(t, 80, 24, at("files.delete", nil), func(hs *harness) {
			hs.press("enter", "space") // starts "space f" of app.find
			hs.hasNot("~")
		})
	})
	t.Run("by default", func(t *testing.T) {
		key.Register([]key.Binding{key.New("prefixed.a", "a", "g"), key.New("prefixed.b", "b", "g g")})
		if got := New(nil).SetID("x").byID["prefixed.a"].waits; got != nil {
			t.Errorf("a waits for %v", got)
		}
	})
}

func TestMouse(t *testing.T) {
	t.Parallel()
	t.Run("record", func(t *testing.T) {
		bubble(t, 80, 24, func() *Model { return editor(nil) }, func(hs *harness) {
			hs.click("up   ", "[k]")
			hs.wantCursor("files.up")
			hs.has("press a key…")
			hs.press("w")
			hs.click("enter keep", "enter keep")
			hs.wantChanges("files.up=up,w")
			hs.hover("delete")
			hs.click("delete", "+")
			hs.press("w", "x")
			hs.click("backspace back", "backspace back")
			hs.pass(time.Second)
			hs.click("Unbind", "Unbind the other")
			hs.wantChanges("files.delete=d,w", "files.up=up")
			hs.click("delete  ", "[d]")
			hs.click("type it", "type it")
			hs.typed("f3")
			hs.click("esc cancel", "enter keep")
			hs.wantChanges("files.delete=f3,w")
			hs.click("delete  ", "[w]")
			hs.click("type it", "remove")
			hs.wantChanges("files.delete=f3")
			hs.click("delete  ", "[f3]")
			hs.click("esc cancel", "esc cancel")
			hs.click("delete  ", "[f3]")
			hs.click("quit", "quit") // somewhere else
			if hs.m.Recording() {
				t.Error("it still records")
			}
			hs.wantCursor("app.quit")
			hs.wantChanges()
		})
	})
	t.Run("reset", func(t *testing.T) {
		over := map[string][]string{"files.delete": {"w"}, "files.up": {"z"}, "files.top": {"home"}, "app.quit": {"z"}}
		bubble(t, 80, 24, func() *Model { return editor(over) }, func(hs *harness) {
			hs.click("↺ d", "↺ d")
			hs.wantChanges("-files.delete")
			hs.click("● up", "●")
			hs.wantChanges("-files.up")
			hs.hover("Files")
			hs.click("Files", "↺ reset all")
			hs.wantChanges("-files.top")
			hs.pass(noteFor)
			hs.click("● 1 modified", "modified")
			hs.hasNot("Files")
			hs.click("×", "modified")
			hs.has("Files")
			hs.click("Files", "Files")
			hs.hasNot("delete")
			hs.click("Files", "Files") // at once, as a double click
			hs.has("delete")
		})
	})
}

func TestReset(t *testing.T) {
	over := map[string][]string{"files.delete": {"w"}, "files.up": {"z"}, "app.quit": {"z"}, "files.open": {"enter"}}
	bubble(t, 80, 24, at("files.delete", over), func(hs *harness) {
		hs.press("r")
		hs.wantChanges("-files.delete")
		hs.has("reset delete")
		hs.press("r")
		hs.wantChanges()
		hs.press("]", "[", "]") // on the widget
		hs.press("home")
		hs.m.list.SetCursor("group:files")
		hs.press("r")
		hs.wantChanges("-files.open", "-files.up")
		hs.has("reset Files")
		hs.press("u")
		hs.wantChanges("files.open=enter", "files.up=z")
		hs.has("undid 2 bindings")
		hs.press("u")
		hs.wantChanges("files.delete=w")
		hs.wantCursor("files.delete")
		hs.press("u") // nothing is left
		hs.wantChanges()
		hs.press("U", "ctrl+y")
		hs.wantChanges("-files.delete", "-files.open", "-files.up")

		hs.m.Undo()
		hs.m.ResetAll()
		hs.wantModified()
		hs.m.Undo()
		hs.wantModified("app.quit", "files.open", "files.up")
		hs.m.Reset("app.quit", "nope")
		hs.wantModified("files.open", "files.up")
	})
}

func TestFold(t *testing.T) {
	bubble(t, 80, 24, func() *Model { return editor(nil) }, func(hs *harness) {
		hs.wantCursor("app.find")
		hs.press("]", "left")
		hs.hasNot("delete")
		if _, ok := hs.m.Cursor(); ok {
			t.Error("the cursor is on a binding")
		}
		hs.press("right")
		hs.has("delete")
		hs.press("enter")
		hs.hasNot("delete")
		hs.m.Search("delete") // what's found shows anyway
		hs.draw()
		hs.has("delete")
		hs.press("esc") // the cursor stays there, so the widget unfolds
		hs.wantCursor("files.delete")
		hs.press("[")
		hs.m.Fold("files", true)
		if !hs.m.SetCursor("files.delete") {
			t.Error("the cursor didn't get to a folded binding")
		}
		hs.draw()
		hs.has("delete")
		if hs.m.SetCursor("nope") {
			t.Error("the cursor got to a binding that isn't there")
		}
		hs.m.Fold("app", true).Load() // stays as it was
		hs.draw()
		hs.hasNot("quit")
	})
}

func TestSearch(t *testing.T) {
	t.Parallel()
	t.Run("words", func(t *testing.T) {
		for query, want := range map[string][]string{
			"del":         {"files.delete"},
			"files.to":    {"files.top"},
			"ctrl+c":      {"app.quit"},
			"program f":   {"app.find"},
			"name":        {"files.keep"},
			`"k"`:         {"files.up"},
			`"k`:          {"files.up"},
			`"g"`:         {"files.top"},
			`"g g" first`: {"files.top"},
			`"g g" up`:    nil,
			`"enter"`:     {"files.keep", "files.open"},
			"zzz":         nil,
		} {
			m := editor(nil).Search(query)
			var got []string
			for _, e := range m.entries {
				if e.row != nil {
					got = append(got, e.row.b.ID)
				}
			}
			slices.Sort(got)
			if !slices.Equal(got, want) {
				t.Errorf("%s found %q, want %q", query, got, want)
			}
		}
	})
	t.Run("typed", func(t *testing.T) {
		bubble(t, 80, 24, at("files.up", nil), func(hs *harness) {
			hs.press("/")
			hs.typed("qu")
			hs.wantCursor("app.quit")
			hs.press("enter", "esc") // to the rows, and then out of the search
			hs.has("delete")
			hs.press("/")
			hs.typed("enter")
			hs.press("down", "enter", "e") // types a key for the second one
			hs.typed("w")
			hs.press("enter")
			hs.wantChanges("files.open=w")
			hs.wantCursor("files.open") // it stays until the next search
			hs.has("● open")
			hs.press("/")
			hs.typed("zzz")
			hs.has("Nothing matches", "esc shows every binding")
			hs.press("esc")
			hs.has("delete")
			hs.wantCursor("files.open")
		})
	})
	t.Run("press", func(t *testing.T) {
		bubble(t, 80, 24, func() *Model { return editor(nil) }, func(hs *harness) {
			hs.press("f")
			hs.has("press a key to find…")
			hs.press("g")
			hs.has("g …")
			hs.press("g", "enter")
			hs.has(`"g g"`)
			hs.wantCursor("files.top")
			hs.press("f", "esc")
			hs.has(`"g g"`)
			hs.press("f", "z")
			hs.pass(time.Second)
			hs.has(`Nothing matches "z"`)
			hs.wantChanges()
		})
	})
	t.Run("modified", func(t *testing.T) {
		bubble(t, 80, 24, at("files.up", map[string][]string{"files.delete": {"w"}}), func(hs *harness) {
			hs.press("m")
			hs.wantCursor("files.delete")
			hs.hasNot("first", "Program")
			hs.press("r")
			hs.has("Nothing is modified")
			hs.press("m")
			hs.has("Program")
		})
	})
}

func TestSave(t *testing.T) {
	var mu sync.Mutex // the saves run beside the test
	var got []map[string][]string
	fail := errors.New("the disk is full")
	var err error
	bubble(t, 100, 24, func() *Model {
		return at("files.delete", nil)().SaveWith(func(over map[string][]string) error {
			time.Sleep(time.Second)
			mu.Lock()
			defer mu.Unlock()
			got = append(got, over)
			return err
		})
	}, func(hs *harness) {
		saved := func(want ...string) {
			t.Helper()
			mu.Lock()
			defer mu.Unlock()
			var all []string
			for _, over := range got {
				var set []string
				for _, id := range slices.Sorted(maps.Keys(over)) {
					set = append(set, id+"="+strings.Join(over[id], ","))
				}
				all = append(all, strings.Join(set, " "))
			}
			if !slices.Equal(all, want) {
				t.Fatalf("saved %q, want %q", all, want)
			}
			got = nil
		}
		hs.press("enter", "w", "enter")
		if !hs.m.IsSaving() {
			t.Error("it isn't saving")
		}
		hs.pass(500 * time.Millisecond)
		hs.has("saving…")
		// These go with one more save, once this one is done.
		hs.press("x", "r")
		hs.pass(600 * time.Millisecond)
		saved("files.delete=w")
		hs.pass(time.Second)
		saved("")
		hs.has("✓ saved")

		become := func(e error) { mu.Lock(); defer mu.Unlock(); err, got = e, nil }
		become(fail)
		hs.press("x")
		hs.pass(time.Second)
		hs.has("✗ the disk is full · ctrl+s retry")
		become(nil)
		hs.press("ctrl+s")
		hs.pass(time.Second)
		saved("files.delete=")
		hs.has("✓ saved")
	})
}

func TestOnChange(t *testing.T) {
	t.Parallel()
	var got []ChangeMsg
	m := at("files.delete", nil)().SetID("keys").OnChange(func(msg ChangeMsg) tea.Cmd { got = append(got, msg); return nil })
	m.Remove()
	m.Reset("files.delete")
	want := "[{keys [{files.delete [] [d] false}]} {keys [{files.delete [d] [] true}]}]"
	if s := fmt.Sprint(got); s != want {
		t.Errorf("the changes are %s, want %s", s, want)
	}
}

// The program can change the keymap as well.
func TestKeymapChanged(t *testing.T) {
	bubble(t, 80, 24, at("files.delete", nil), func(hs *harness) {
		hs.press("x")
		if err := hs.m.Map().Set(map[string][]string{"files.top": {"t"}}); err != nil {
			t.Fatal(err)
		}
		hs.send(tea.FocusMsg{})
		hs.wantModified("files.top")
		hs.wantCursor("files.delete")
		hs.changes = nil
		hs.press("u") // what was done before isn't undone
		hs.wantChanges()
	})
}

// The editor's own keys are in the keymap too.
func TestOwnKeys(t *testing.T) {
	bubble(t, 80, 40, func() *Model {
		m := New(nil).Only(func(b key.Binding) bool {
			return strings.HasPrefix(b.ID, "rebind.") || strings.HasPrefix(b.ID, "collection.") || ours(b)
		})
		m.SetCursor("rebind.remove")
		return m
	}, func(hs *harness) {
		hs.hasNot("! ")
		hs.press("enter", "w", "enter")
		hs.m.SetCursor("collection.down")
		hs.press("enter", "n", "enter")
		hs.m.SetCursor("files.delete")
		hs.press("n")
		hs.wantCursor("files.down")
		hs.press("w")
		hs.wantKeys("files.down", "j")
		hs.press("x") // that's not it anymore
		hs.wantKeys("files.down", "j")
	})
}

// Without the model's focus, the editor has its own, and a program can route the keys.
func TestHandleKey(t *testing.T) {
	t.Parallel()
	m := at("files.up", nil)()
	r := bloom.New()
	do := func(keys ...string) (used bool) {
		for _, k := range keys {
			r.Render(80, 24, m)
			_, used = m.HandleKey(press(k), r.Frame())
		}
		return used
	}
	m.Blur()
	if do("x") {
		t.Error("it used a key without the focus")
	}
	m.Focus()
	if do("f12") {
		t.Error("it used a key that it has no use for")
	}
	if !do("enter", "f12", "enter") {
		t.Error("it didn't use enter")
	}
	do("/", "q", "u", "i", "t", "enter", "e", "w", "enter")
	want := map[string][]string{"files.up": {"f12", "k"}, "app.quit": {"w", "ctrl+c"}}
	if got := m.Overrides(); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("the overrides are %v, want %v", got, want)
	}
	m.Change()
	m.Blur()
	if m.Recording() || m.Focused() {
		t.Error("it records without the focus")
	}
}

func TestEmpty(t *testing.T) {
	t.Parallel()
	none := func(key.Binding) bool { return false }
	m := New(nil).Only(none)
	for _, k := range []string{"enter", "a", "e", "x", "left", "r", "c", "]", "m"} {
		m.HandleKey(press(k), nil)
	}
	if m.Recording() {
		t.Error("it records without a binding")
	}
	if got := show(m, 60, 12); !strings.Contains(got, "No key bindings") {
		t.Errorf("it shows\n%s", got)
	}
	m.EmptyView(func(q string) bloom.Child { return bloom.Text("none for " + q) }).Search("x")
	if got := show(m, 60, 12); !strings.Contains(got, "none for x") {
		t.Errorf("it shows\n%s", got)
	}
}

// A small pane has what fits, down to a cell.
func TestSizes(t *testing.T) {
	t.Parallel()
	for w := 1; w < 50; w++ {
		for _, h := range []int{1, 2, 3, 8, 12} {
			m := at("files.delete", map[string][]string{"files.top": {"d"}})()
			for _, k := range []string{"", "enter", "k", "enter"} {
				if k != "" {
					m.HandleKey(press(k), nil)
				}
				bloom.Render(w, h, m)
			}
		}
	}
}

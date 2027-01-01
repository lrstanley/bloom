// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"image"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom/_examples/desktop/internal/apps"
	"bloomfx.dev/bloom/_examples/internal/demo"
	"bloomfx.dev/petals/media/terminal"
	tea "charm.land/bubbletea/v2"
	"getsteep.dev/steep"
	"getsteep.dev/steep/reel"
	"getsteep.dev/steep/reel/effects"
	"getsteep.dev/steep/reel/vt"
)

// at holds when the window with title has its top left corner at x, y.
func at(title string, x, y int) reel.Condition {
	return reel.ScreenFunc(func(text string) bool {
		lines := strings.Split(text, "\n")
		if y >= len(lines) {
			return false
		}
		row := []rune(lines[y])
		return x < len(row) && strings.HasPrefix(string(row[x:]), "╭─ "+title+" ")
	})
}

// act clicks a button of a toast, once the toast has slid in.
func act(h *steep.Harness, label string) {
	h.Wait(label).Sleep(500 * time.Millisecond)
	h.Locate(reel.Contains(label)).Offset(1, 0).LeftClick()
}

func TestDesktop(t *testing.T) {
	t.Parallel()

	m := newModel()
	// Stop the clock at Go's reference time, so that the snapshot matches.
	m.bar.Now = func() time.Time { return time.Date(2006, 1, 2, 15, 4, 5, 0, time.UTC) }
	h := steep.NewHarness(t, m, demo.Options("desktop", 100, 30, effects.Mouse())...)
	h.Wait("takes the keys from a window").Sleep(demo.Hold(900 * time.Millisecond))

	drag := reel.Delay(25 * time.Millisecond)
	// pick clicks an item of the menu that is open.
	pick := func(label string) {
		item := h.Locate(reel.Contains(label)).Offset(1, 0)
		h.Sleep(demo.Hold(400 * time.Millisecond))
		item.Hover()
		h.Sleep(demo.Hold(250 * time.Millisecond))
		item.LeftClick()
	}

	// Files is behind the document. Grabbing its title brings it to the front,
	// and it stays where it is dropped.
	h.LeftDrag(24, 2, 28, 12, drag).WaitFor(at("▤ Files", 18, 12)).Sleep(demo.Hold(500 * time.Millisecond))

	// While held against the left edge, the document shows an outline of where
	// it will snap to. When let go, it snaps to that half.
	h.Mouse(vt.MousePress, vt.MouseLeft, 60, 7)
	for x := 55; x >= 0; x -= 5 {
		h.Mouse(vt.MouseMotion, vt.MouseLeft, x, 7+(60-x)/12).Sleep(25 * time.Millisecond)
	}
	h.Wait("╔═").Sleep(demo.Hold(700 * time.Millisecond))
	h.Mouse(vt.MouseRelease, vt.MouseLeft, 0, 12)
	h.WaitFor(at("¶ README.md", 0, 0)).Sleep(demo.Hold(600 * time.Millisecond))

	// The calculator's keys take clicks: 7 × 6 =.
	for _, at := range [][2]int{{70, 6}, {91, 6}, {84, 8}, {91, 12}} {
		h.LeftClick(at[0], at[1]).Sleep(demo.Hold(250 * time.Millisecond))
	}
	h.Wait("42 ").Sleep(demo.Hold(400 * time.Millisecond))

	// Dragging the calculator's corner resizes it, and its keys grow with it.
	// Its size shows until the corner is let go.
	h.Mouse(vt.MousePress, vt.MouseLeft, 96, 13)
	for y := 14; y <= 22; y++ {
		h.Mouse(vt.MouseMotion, vt.MouseLeft, min(96+y-13, 98), y).Sleep(25 * time.Millisecond)
	}
	h.Wait(" 33 × 22 ").Sleep(demo.Hold(500 * time.Millisecond))
	h.Mouse(vt.MouseRelease, vt.MouseLeft, 98, 22).WaitNot("33 × 22")

	// A double click on a title maximizes the window, and another puts it back.
	h.LeftClick(80, 1, reel.Repeat(2)).WaitFor(at("▦ Calculator", 0, 0)).Sleep(demo.Hold(600 * time.Millisecond))
	h.LeftClick(30, 0, reel.Repeat(2)).WaitFor(at("▦ Calculator", 66, 1)).Sleep(demo.Hold(600 * time.Millisecond))

	// Its button on the taskbar has a menu, which minimizes it. A click on the
	// button brings it back.
	h.RightClick(40, 29)
	pick("Minimize")
	h.WaitNot("▦ Calculator ─").Sleep(demo.Hold(500 * time.Millisecond))
	h.LeftClick(40, 29).WaitFor(at("▦ Calculator", 66, 1)).Sleep(demo.Hold(400 * time.Millisecond))

	// A file has a menu too. What's typed in the editor is in the file at once,
	// so a reader of it shows the same.
	h.LeftClick(12, 29).WaitFor(at("▤ Files", 18, 12)).Sleep(demo.Hold(300 * time.Millisecond))
	h.Locate(reel.Contains("todo.md")).Offset(2, 0).RightClick()
	pick("Edit")
	h.Wait("✎ todo.md ─").Sleep(demo.Hold(500 * time.Millisecond))
	h.Key("ctrl+end").Key("enter").Type("- [ ] try a **menu**", reel.Delay(demo.Hold(45*time.Millisecond))).Wait("try a **menu**")
	h.Sleep(demo.Hold(400 * time.Millisecond)).Key("shift+f10")
	pick("Read")
	h.Wait("¶ todo.md ─").Wait("try a menu").Sleep(demo.Hold(700 * time.Millisecond))

	// The taskbar's own menu lays all windows out side by side.
	h.RightClick(90, 29)
	pick("Tile windows")
	h.WaitFor(at("▤ Files", 0, 0)).WaitFor(at("¶ todo.md", 50, 14)).Sleep(demo.Hold(1200 * time.Millisecond))

	// A file that was deleted can be brought back.
	h.Locate(reel.Contains("notes.txt")).Offset(2, 0).RightClick()
	pick("Delete")
	h.Wait("Deleted notes.txt").Sleep(demo.Hold(600 * time.Millisecond)).WaitNot("○ notes.txt")
	act(h, "Undo")
	h.Wait("○ notes.txt").WaitNot("Deleted").Sleep(demo.Hold(400 * time.Millisecond))

	h.Locate(reel.Contains("poems/")).LeftClick() // the time of another file isn't always the same

	// Without the keys, the editor leaves them to the desktop: w closes it.
	h.Locate(reel.Contains("✎ todo.md ─")).Offset(2, 0).LeftClick()
	h.Key("ctrl+\\").Key("w").WaitNot("✎ todo.md").Sleep(demo.Hold(300 * time.Millisecond))

	// The start menu opens the settings, which change the theme.
	h.LeftClick(3, 29).Wait("Log out").Sleep(300 * time.Millisecond).Sleep(demo.Hold(300 * time.Millisecond))
	h.LeftClick(5, 23).WaitFor(at("⚙ Settings", 24, 2)).Sleep(demo.Hold(500 * time.Millisecond))
	h.Key("down").Sleep(demo.Hold(800 * time.Millisecond))
	h.Key("down").Sleep(demo.Hold(800 * time.Millisecond))
	h.Locate(reel.Contains("Outrun Electric")).Offset(2, 0).LeftClick()
	h.Sleep(demo.Hold(1200 * time.Millisecond))
	h.WaitSettle().AssertSnapshot()

	// Logging out shuts the desktop down, and the program quits.
	h.LeftClick(3, 29).Wait("Log out").Sleep(300 * time.Millisecond).Sleep(demo.Hold(200 * time.Millisecond))
	h.LeftClick(5, 27).Wait("shutting down")
	h.WaitFinished()
}

// TestPrograms runs a shell in a window, and the desktop in a window of itself.
func TestPrograms(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("it runs sh")
	}

	m := newModel()
	m.splash.Skip()
	t.Cleanup(m.Close)
	m.shell = terminal.Exec("sh").Env("PS1=ready> ", "ENV=")
	h := steep.NewHarness(t, m, steep.WithWindowSize(120, 36), steep.WithTimeout(20*time.Second), steep.WithColor(steep.ColorTrueColor))
	h.Wait("takes the keys from a window").Key("5").Wait("ready>")

	// The shell takes all keys, and the window shows what it says about itself.
	h.Type(`printf '\033]2;building\007\033]9;4;1;40\007'`).Key("enter").Wait("❯ building 40%")
	h.Type(`printf '\033]777;notify;Built;in 3s\007'`).Key("enter").Wait("in 3s").WaitNot("Show")

	// An open menu gets the keys before the shell does.
	h.Locate(reel.Contains("❯ building 40%")).Offset(2, 0).RightClick()
	h.Wait("Restart").Key("down").Key("enter").WaitNot("❯ building ━").Wait("❯ building 40%")

	// From behind another window, a notification leads back to the shell's.
	h.Locate(reel.Contains("❯ building 40%")).Offset(2, 0).LeftClick()
	h.Wait("❯ building ━")
	h.Type(`sleep 1; printf '\033]777;notify;Done;at last\007'`).Key("enter").Key("ctrl+\\").Key("m").WaitNot("❯ building ━")
	act(h, "Show")
	h.Wait("❯ building ━")

	// With the keys back, the desktop's work. The examples are a list, which
	// starts with the desktop.
	h.Key("ctrl+\\").Key("m").WaitNot("❯ building ━")
	h.Key("6").Wait("in this process").Key("enter").Wait("✿ desktop ─").WaitFor(reel.Nth(2, reel.Contains("❀ bloom")))
	h.Key("4").Wait("Miami Heat")
	h.Key("q").Wait("shutting down").WaitNot("✿ desktop")

	// A program that ends with an error leaves its window open.
	h.Key("5").Wait("❯ Terminal ─").Wait("ready>").Type("exit 3").Key("enter").Wait("exit code 3")
	h.Key("enter").WaitNot("exit code 3").Wait("ready>").Type("exit").Key("enter").WaitNot("❯ Terminal ─")
	h.Key("ctrl+c").WaitFinished()
}

// TestProgramsTour records examples running in windows, next to the desktop
// running in one of itself. It builds them, so it only runs for the recording.
func TestProgramsTour(t *testing.T) {
	t.Parallel()
	if !demo.Recording() {
		t.Skip("only for the recording; TestPrograms has the assertions")
	}

	m := newModel()
	m.hint = false
	t.Cleanup(m.Close)
	m.shell = terminal.Exec("sh").Env("PS1=$ ", "ENV=")
	m.bar.Now = func() time.Time { return time.Date(2006, 1, 2, 15, 4, 5, 0, time.UTC) }
	for _, w := range slices.Clone(m.wm.Windows()) {
		m.wm.Close(w) // start with an empty desktop
	}
	opts := append(demo.Options("desktop-programs", 140, 42, effects.Mouse()),
		steep.WithRecording(reel.Profile{FPS: 30}), steep.WithTimeout(12*time.Second))
	h := steep.NewHarness(t, m, opts...)
	h.Wait("3:04PM").WaitNot("README.md").Sleep(500 * time.Millisecond)

	drag, typing := reel.Delay(12*time.Millisecond), reel.Delay(70*time.Millisecond)
	// run picks an example in the list, which runs it in a window of its own.
	run := func(name, shows string) {
		h.Key("6").Wait("✿ Examples").Sleep(300 * time.Millisecond)
		h.Key("/").Type(name, typing).Wait("1 of").Key("enter").Sleep(300 * time.Millisecond)
		h.Key("enter").Wait("✿ " + name).Wait(shows)
	}

	// One with live charts goes to the right half.
	run("monitor", "net eth0")
	h.Sleep(700*time.Millisecond).LeftDrag(40, 2, 139, 9, drag).WaitFor(at("✿", 70, 0)).Sleep(800 * time.Millisecond)

	// One that takes the mouse goes to the left half, and gets some sand.
	h.Key("ctrl+\\").Key("6").Key("esc")
	run("sandbox", "bloom · sandbox")
	h.Sleep(500*time.Millisecond).LeftDrag(40, 3, 0, 9, drag).WaitFor(at("✿", 0, 0)).Sleep(600 * time.Millisecond)
	pour := reel.Delay(20 * time.Millisecond)
	h.LeftDrag(6, 4, 38, 5, pour).LeftDrag(38, 5, 12, 4, pour).Sleep(600 * time.Millisecond)

	// The desktop runs in a window of itself, which is made larger by its
	// corner.
	h.Key("ctrl+\\").Key("6").Key("esc")
	run("desktop", "¶ README.md ─")
	h.Sleep(700 * time.Millisecond)
	title := h.Locate(reel.Contains("✿ desktop ─"))
	size := apps.Example.Place().Size()
	corner := title.Offset(size.X-4, size.Y-1) // the title starts 3 cells into the window
	corner.LeftDrag(corner.Offset(24, 7), drag).Sleep(700 * time.Millisecond)

	// It has windows of its own, such as a shell, which prints in any color.
	h.Key("5").Wait("$ ").Sleep(500 * time.Millisecond)
	for _, line := range []string{
		`for i in $(seq 0 4 255); do printf "\033[48;2;$i;90;$((255-i))m "; done; printf "\033[0m\n"`,
		`printf "\033[1;32ma shell\033[0m in \033[1;33ma desktop\033[0m in \033[1;35ma desktop\033[0m\n"`,
	} {
		h.Type(line, reel.Delay(25*time.Millisecond)).Sleep(200 * time.Millisecond)
		h.Key("enter").Sleep(700 * time.Millisecond)
	}

	// Both are moved by their title bars, while all of it goes on.
	shell := h.Locate(reel.Contains("❯ Terminal ─")).Offset(12, 0)
	shell.LeftDrag(shell.Offset(-8, 5), drag).Sleep(500 * time.Millisecond)
	from, right, left := title.Offset(14, 0), title.Offset(24, 6), title.Offset(-4, -2)
	from.LeftDrag(right, drag)
	right.LeftDrag(left, drag).Sleep(600 * time.Millisecond)

	// The theme changes around the programs, which go on.
	h.LeftClick(3, 41).Wait("Log out").Sleep(500 * time.Millisecond)
	h.LeftClick(5, 35).Wait("Miami Heat").Sleep(600 * time.Millisecond)
	h.Locate(reel.Contains("Amber CRT")).LeftClick()
	h.Sleep(1200 * time.Millisecond)
	h.Locate(reel.Contains("Outrun Electric")).LeftClick()
	h.Sleep(1800 * time.Millisecond)
}

// TestClickBehind checks that one click closes a window that is behind the
// others. The press brings the window to the front, which moves it in the
// tree. The test draws a frame between the press and the release, as happens
// for a person, and the release must still close the window.
func TestClickBehind(t *testing.T) {
	t.Parallel()

	m := newModel()
	m.splash.Skip() // past the splash
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m.View()

	calc := m.wm.Windows()[1] // behind the document
	r, ok := m.ui.Frame().Rect(calc.ID())
	if !ok {
		t.Fatal("the calculator's window was not drawn")
	}
	// The close button, " × ", is the last thing on the title bar before the
	// corner of the border.
	at := image.Pt(r.Max.X-3, r.Min.Y)
	m.Update(tea.MouseClickMsg{X: at.X, Y: at.Y, Button: tea.MouseLeft})
	m.View()
	if m.wm.Top() != calc {
		t.Fatal("the press did not bring the calculator to the front")
	}
	m.Update(tea.MouseReleaseMsg{X: at.X, Y: at.Y, Button: tea.MouseLeft})
	if !calc.Closing() {
		t.Fatal("the click did not close the calculator")
	}
}

// TestCancelDrag checks that esc puts a window back while it's moved or
// resized.
func TestCancelDrag(t *testing.T) {
	t.Parallel()

	m := newModel()
	m.splash.Skip()
	h := steep.NewHarness(t, m, steep.WithWindowSize(100, 30), steep.WithColor(steep.ColorTrueColor))
	h.Wait("takes the keys from a window")
	const title = "¶ README.md"
	h.WaitFor(at(title, 40, 7)).Sleep(500 * time.Millisecond) // it slides in
	h.LeftDrag(45, 7, 40, 2)                                  // its corner was under a toast
	in := at(title, 35, 2)
	h.WaitFor(in)

	hold := func(x, y int) {
		h.Mouse(vt.MousePress, vt.MouseLeft, x, y).Mouse(vt.MouseMotion, vt.MouseLeft, x-5, y-1)
	}
	hold(40, 2)
	h.WaitFor(at(title, 30, 1)).Key("esc").WaitFor(in)
	h.Mouse(vt.MouseRelease, vt.MouseLeft, 35, 1)

	h.Sleep(500 * time.Millisecond) // it glides back
	hold(92, 21)
	h.Wait(" 53 × 19 ").Key("esc").WaitNot(" 53 × 19 ").WaitFor(in)
	h.Mouse(vt.MouseRelease, vt.MouseLeft, 87, 20)

	// Once it's back at its size, the corner is where it was.
	h.Sleep(500 * time.Millisecond)
	hold(92, 21)
	h.Wait(" 53 × 19 ").Mouse(vt.MouseRelease, vt.MouseLeft, 87, 20).WaitNot(" 53 × 19 ").WaitFor(in)
}

// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package tour

import (
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/internal/redraw"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// plain returns a rig without color, where text is easy to compare.
func plain(t *testing.T, tour *Tour) *rig {
	t.Helper()
	return newRig(t, terminals()["nocolor"], 84, 20, tour)
}

// shows fails the test unless each of want is on screen.
func (r *rig) shows(want ...string) {
	r.t.Helper()
	got := r.draw()
	for _, w := range want {
		if !strings.Contains(got, w) {
			r.t.Fatalf("%q isn't on screen:\n%s", w, got)
		}
	}
}

// hides fails the test if any of not is on screen.
func (r *rig) hides(not ...string) {
	r.t.Helper()
	got := r.draw()
	for _, w := range not {
		if strings.Contains(got, w) {
			r.t.Fatalf("%q is on screen:\n%s", w, got)
		}
	}
}

// ended fails the test unless the tour sent only an EndMsg, for step.
func (r *rig) ended(step int, finished bool) {
	r.t.Helper()
	if want := (EndMsg{ID: r.tour.ID(), Step: step, Finished: finished}); len(r.sent) != 1 || r.sent[0] != want {
		r.t.Fatalf("sent %v, want %v", r.sent, want)
	}
	if r.tour.IsOn() || r.tour.Index() != -1 {
		r.t.Errorf("the tour ended, but it's on at %d", r.tour.Index())
	}
}

func TestWalk(t *testing.T) {
	inTime(t, func(t *testing.T) {
		r := plain(t, New(steps()...))
		r.hides("Welcome")
		r.run(r.tour.Start())
		r.shows("Welcome to Mail", "1 / 4", "Skip", "Next")
		r.hides("Back", "Done")

		r.press("enter")
		r.shows("Folders live here", "2 / 4", "Back", "┏━ Folders ━━━━━━┓", "◀")
		r.press("right")
		r.shows("Read here", "3 / 4", "▶┃")
		r.press("left")
		r.shows("Folders live here")

		r.press("x")
		if r.keys != 0 {
			t.Error("the page got a key while the tour was open")
		}

		r.press("enter", "enter")
		r.shows("Write a message", "┃Compose┃", "Done")
		r.hides("Skip", "Next")
		r.press("enter")
		r.ended(3, true)
		r.hides("Write a message", "┃")
		if !r.focus.Is("list") || r.focus.Scope() != "" {
			t.Errorf("the focus is on %q in %q", r.focus.Current(), r.focus.Scope())
		}
		r.press("x")
		if r.keys != 1 {
			t.Error("the page got no key after the tour")
		}

		r.run(r.tour.Start()) // again
		r.shows("Welcome to Mail")
	})
}

func TestSkip(t *testing.T) {
	inTime(t, func(t *testing.T) {
		r := plain(t, New(steps()...))
		r.run(r.tour.Go(1))
		r.press("esc")
		r.ended(1, false)

		var got EndMsg
		r.sent = nil
		r.tour.OnEnd(func(msg EndMsg) tea.Cmd { got = msg; return nil })
		r.run(r.tour.Go(2))
		r.press("esc")
		if want := (EndMsg{ID: r.tour.ID(), Step: 2}); got != want || len(r.sent) != 0 {
			t.Errorf("OnEnd got %v and %v was sent, want only %v", got, r.sent, want)
		}
	})
}

// TestFocus checks that the focus stays on a button that shows.
func TestFocus(t *testing.T) {
	inTime(t, func(t *testing.T) {
		r := plain(t, New(steps()...))
		id := r.tour.ID()
		on := func(part string) {
			t.Helper()
			if !r.focus.Is(id.Sub(part)) {
				t.Fatalf("the focus is on %q, want %s", r.focus.Current(), part)
			}
		}
		r.run(r.tour.Go(2))
		on("next")
		for !r.tour.back.Focused() {
			r.press("tab")
		}
		r.press("enter") // back
		on("back")
		if r.tour.Index() != 1 {
			t.Fatalf("at %d after back", r.tour.Index())
		}
		r.press("enter") // the first step has no button to go back
		on("next")
		for range 5 {
			r.press("tab")
			if !strings.HasPrefix(string(r.focus.Current()), string(id)) {
				t.Fatalf("tab left the callout, for %q", r.focus.Current())
			}
		}
	})
}

func TestWhen(t *testing.T) {
	inTime(t, func(t *testing.T) {
		all, admin := steps(), false
		all[1].When = func() bool { return admin }
		r := plain(t, New(all...))
		r.run(r.tour.Start())
		r.shows("1 / 3")
		r.tour.Go(1)
		if r.tour.Index() != 0 {
			t.Error("went to a step that's left out")
		}
		r.press("enter")
		r.shows("Read here", "2 / 3")
		admin = true
		r.shows("3 / 4")
		r.press("left")
		r.shows("Folders live here")

		none := New(Step{Title: "no", When: func() bool { return false }})
		none.Start()
		if none.IsOn() {
			t.Error("a tour with nothing to show started")
		}
		if none = New(); none.Start() != nil || none.IsOn() {
			t.Error("a tour without steps started")
		}
	})
}

// TestBefore checks that a step can bring its target on screen, and that the
// callout goes in the middle if the target doesn't come.
func TestBefore(t *testing.T) {
	inTime(t, func(t *testing.T) {
		tab := "mail"
		r := plain(t, New(
			Step{Target: "folders", Title: "one"},
			Step{Target: "rules", Title: "two", Before: func() tea.Cmd { tab = "rules"; return nil }},
			Step{Target: "nowhere", Title: "three"},
		))
		r.page = func() bloom.Child {
			if tab == "mail" {
				return r.mail()
			}
			return bloom.Column(bloom.Fixed(2, nil), bloom.Auto(bloom.Row(bloom.Fixed(2, nil), bloom.Text("the rules").ID("rules"))))
		}
		r.run(r.tour.Start())
		r.press("enter")
		r.shows("┏━━━━━━━━━┓", "┃the rules┃", "▲")

		// The callout stays put while the target can still come.
		last := r.rect()
		cmd := r.tour.Next()
		r.shows("three")
		if got := r.rect(); got.Min != last.Min {
			t.Errorf("the callout went from %v to %v without its target", last, got)
		}
		r.press("x")
		if r.keys != 0 {
			t.Error("the page got a key while the callout waited for its target")
		}
		r.run(cmd)
		r.shows("three")
		r.hides("┃", "▲")
		at := r.rect()
		if mid := at.Min.Add(at.Max).Div(2); mid.X < 40 || mid.X > 44 || mid.Y < 8 || mid.Y > 12 {
			t.Errorf("the callout is at %v, want the middle", at)
		}
	})
}

// TestScrolledAway checks a target that's in the frame, but out of sight.
func TestScrolledAway(t *testing.T) {
	inTime(t, func(t *testing.T) {
		off := 0
		r := plain(t, New(Step{Target: "row", Title: "the first row"}))
		r.page = func() bloom.Child {
			rows := []bloom.Child{bloom.Auto(bloom.Text("first").ID("row").Focusable())}
			for range 40 {
				rows = append(rows, bloom.Auto(bloom.Text("another")))
			}
			return bloom.Column(bloom.Fixed(3, nil), bloom.Fill(bloom.Scroll(bloom.Column(rows...), off).ID("scroll")))
		}
		r.run(r.tour.Start())
		r.shows("━▲━")
		off = 1
		r.send(tea.WindowSizeMsg{Width: 84, Height: 20})
		r.shows("the first row")
		r.hides("━", "▲")
	})
}

// TestPartlyScrolledAway checks that only the part of a target that's in sight is
// lit, and that the callout is beside that part.
func TestPartlyScrolledAway(t *testing.T) {
	inTime(t, func(t *testing.T) {
		r := plain(t, New(Step{Target: "rows", Title: "the first rows"}))
		r.page = func() bloom.Child {
			rows := bloom.Column(bloom.Text("one\ntwo\nthree\nfour").ID("rows"), bloom.Text(strings.Repeat("more\n", 40)))
			return bloom.Column(bloom.Fixed(3, nil), bloom.Fill(bloom.Scroll(rows, 2).ID("scroll")))
		}
		r.run(r.tour.Start())
		if got, want := r.tour.lit, image.Rect(0, 3, r.w, 5); got != want {
			t.Errorf("the light is on %v, want %v", got, want)
		}
		if at := r.rect(); at.Min.Y != 6 {
			t.Errorf("the callout is at %v, want it right below the arrow on row 5", at)
		}
		r.shows("▲", "three", "four")
	})
}

// TestFollows checks that the light is on its target after the screen has a new
// size, with nothing else to cause a frame.
func TestFollows(t *testing.T) {
	inTime(t, func(t *testing.T) {
		r := plain(t, New(steps()...))
		r.run(r.tour.Go(3))
		r.w = 60
		msg := tea.WindowSizeMsg{Width: 60, Height: 20}
		r.ui.Update(msg)
		cmd, _ := r.tour.Update(msg, r.ui.Frame())
		r.draw()
		if cmd == nil {
			t.Fatal("asked for no frame to follow the target in")
		}
		if again, _ := r.tour.Update(cmd(), r.ui.Frame()); again != nil {
			t.Error("asked for frames without end")
		}
		r.shows("┃Compose┃")
	})
}

// TestSkipLeavesFocus checks that the focus leaves the skip button with it, at the
// last step.
func TestSkipLeavesFocus(t *testing.T) {
	inTime(t, func(t *testing.T) {
		r := plain(t, New(steps()...))
		r.run(r.tour.Go(2))
		r.focus.Set(r.tour.ID().Sub("skip"))
		r.press("right")
		if want := r.tour.ID().Sub("next"); !r.focus.Is(want) {
			t.Fatalf("the focus is on %q at the last step, want %q", r.focus.Current(), want)
		}
		cmd, _ := r.tour.HandleKey(tea.KeyPressMsg{Code: tea.KeyEnter}, r.ui.Frame())
		r.run(cmd)
		if want := (EndMsg{ID: r.tour.ID(), Step: 3, Finished: true}); len(r.sent) != 1 || r.sent[0] != want {
			t.Errorf("sent %v, want %v", r.sent, want)
		}
	})
}

// TestBeaconsFollow checks that a dot on something large is on it after the screen
// has a new size, with nothing else to cause a frame.
func TestBeaconsFollow(t *testing.T) {
	inTime(t, func(t *testing.T) {
		r := plain(t, NewBeacons(steps()[1:]...))
		r.run(r.tour.Start())
		r.w = 66
		msg := tea.WindowSizeMsg{Width: 66, Height: 20}
		r.ui.Update(msg)
		cmd, _ := r.tour.Update(msg, r.ui.Frame())
		r.draw()
		if cmd == nil {
			t.Fatal("asked for no frame to follow the target in")
		}
		if again, _ := r.tour.Update(cmd(), r.ui.Frame()); again != nil {
			t.Error("asked for frames without end")
		}
		r.draw()
		at, ok := r.ui.Frame().Rect(r.tour.beaconID(1))
		on, _ := r.ui.Frame().Rect("message")
		if !ok || at.Min.Y != on.Min.Y || at.Max.X != on.Max.X-1 {
			t.Errorf("the dot is at %v, %v, want it at the top right of %v", at, ok, on)
		}
	})
}

// TestBodyFocus checks that a node of the body scrolls into sight when it gets the
// focus.
func TestBodyFocus(t *testing.T) {
	inTime(t, func(t *testing.T) {
		link := bloom.Text("the link").ID("link").Focusable()
		r := newRig(t, terminals()["nocolor"], 40, 12, New(Step{Title: "Long", Text: strings.Repeat("words ", 80), Body: link}))
		r.run(r.tour.Start())
		r.hides("the link")
		for range 4 {
			if r.focus.Is("link") {
				break
			}
			r.press("tab")
		}
		r.shows("the link")
	})
}

// TestBodyFocusedFirst checks the same for one that has the focus as the step comes.
func TestBodyFocusedFirst(t *testing.T) {
	inTime(t, func(t *testing.T) {
		link := bloom.Text("the link").ID("link").Focusable()
		var r *rig
		r = newRig(t, terminals()["nocolor"], 40, 12, New(
			Step{Title: "Short"},
			Step{Title: "Long", Text: strings.Repeat("words ", 80), Body: link, Before: func() tea.Cmd {
				r.focus.Set("link")
				return nil
			}},
		))
		r.run(r.tour.Start())
		r.press("right")
		r.send(redraw.Msg{})
		r.shows("the link")
	})
}

// TestFirstFrame checks that the callout is in its place from the first frame,
// and doesn't glide there.
func TestFirstFrame(t *testing.T) {
	inTime(t, func(t *testing.T) {
		r := plain(t, New(steps()...))
		r.tour.Go(1)
		r.draw()
		first := r.rect()
		r.draw()
		if got := r.rect(); got != first || first.Min.X != 19 {
			t.Errorf("the callout is at %v, and then at %v", first, got)
		}
	})
}

func TestPlace(t *testing.T) {
	t.Parallel()
	screen, size := bloom.Size{W: 100, H: 30}, bloom.Size{W: 40, H: 8}
	for name, tt := range map[string]struct {
		target image.Rectangle
		prefer bloom.Direction
		want   bloom.Direction // or 0 for none
	}{
		"below":              {image.Rect(10, 2, 30, 6), 0, bloom.Bottom},
		"above":              {image.Rect(10, 25, 30, 29), 0, bloom.Top},
		"right of a tall":    {image.Rect(0, 0, 20, 30), 0, bloom.Right},
		"left of a tall":     {image.Rect(80, 0, 100, 30), 0, bloom.Left},
		"nowhere":            {image.Rect(0, 0, 100, 30), 0, 0},
		"as asked":           {image.Rect(10, 2, 30, 6), bloom.Right, bloom.Right},
		"the opposite":       {image.Rect(70, 2, 90, 6), bloom.Right, bloom.Left},
		"neither":            {image.Rect(20, 2, 80, 6), bloom.Left, bloom.Bottom},
		"room for the arrow": {image.Rect(10, 8, 100, 22), 0, 0},
		"a corner":           {image.Rect(10, 2, 30, 6), bloom.TopLeft, bloom.Bottom},
	} {
		if got, ok := place(tt.target, screen, size, tt.prefer); got != tt.want || ok != (tt.want != 0) {
			t.Errorf("%s: %v, %v, want %v", name, got, ok, tt.want)
		}
	}
}

func TestBeacons(t *testing.T) {
	inTime(t, func(t *testing.T) {
		r := plain(t, NewBeacons(steps()[1:]...))
		dots := func(want int) {
			t.Helper()
			if got := strings.Count(r.draw(), "◉"); got != want {
				t.Fatalf("%d dots, want %d:\n%s", got, want, r.draw())
			}
		}
		dots(0)
		r.run(r.tour.Start())
		dots(3)
		if r.tour.Index() != -1 || !r.tour.IsOn() {
			t.Error("a callout is open")
		}
		r.press("x")
		if r.keys != 1 {
			t.Error("the dots kept a key from the page")
		}

		r.focus.Set(r.tour.beaconID(0))
		r.draw()
		r.press("enter")
		r.shows("Folders live here", "Got it", "Later")
		r.hides("1 / 3", "Next", "Back")
		r.press("esc") // later
		dots(3)
		if !r.focus.Is(r.tour.beaconID(0)) {
			t.Errorf("the focus is on %q", r.focus.Current())
		}
		r.press("enter", "enter")
		dots(2)
		if !r.focus.Is(r.tour.beaconID(1)) {
			t.Errorf("the focus is on %q, want the next dot", r.focus.Current())
		}
		if got := r.tour.Seen(); !slices.Equal(got, []int{0}) {
			t.Errorf("seen %v", got)
		}
		r.press("space", "enter", "space", "enter")
		dots(0)
		id := r.tour.ID()
		want := []tea.Msg{SeenMsg{id, 0}, SeenMsg{id, 1}, SeenMsg{id, 2}, EndMsg{ID: id, Step: 2, Finished: true}}
		if !slices.Equal(r.sent, want) {
			t.Errorf("sent %v, want %v", r.sent, want)
		}
		if r.focus.Current() != "" {
			t.Errorf("the focus is on %q, which is gone", r.focus.Current())
		}
		r.tour.Start()
		if r.tour.IsOn() {
			t.Error("started with everything seen")
		}
		r.tour.SetSeen(1)
		r.run(r.tour.Start())
		dots(2)
	})
}

func TestScroll(t *testing.T) {
	inTime(t, func(t *testing.T) {
		long := strings.Repeat("All work and no play makes for a long step. ", 12)
		r := newRig(t, terminals()["nocolor"], 40, 12, New(Step{Title: "Long", Text: long + "The end."}, Step{Title: "Short"}))
		r.run(r.tour.Start())
		r.shows("Long", "Next")
		r.hides("The end.")
		r.press("down")
		r.hides("Long")
		for range 6 {
			r.press("pgdown")
		}
		r.shows("The end.", "Next")
		r.press("up")
		r.hides("The end.")
		r.press("enter")
		r.shows("Short")
		r.press("left")
		r.shows("Long") // from the top again
	})
}

// TestBody checks that what the program puts in a step can take the focus and
// keys.
func TestBody(t *testing.T) {
	inTime(t, func(t *testing.T) {
		pressed := 0
		b := control.NewButton("Turn on").SetID("on").OnPress(func() tea.Cmd { pressed++; return nil })
		tour := New(Step{Title: "Sync", Items: []string{"one", "two"}, Body: b})
		r := plain(t, tour)
		b.FocusFrom(&r.focus)
		r.run(r.tour.Start())
		r.shows("• one", "• two", "Turn on", "Done")
		r.hides("1 / 1", "Skip", "Back")
		for !b.Focused() {
			r.press("tab")
		}
		r.press("enter")
		if pressed != 1 || !r.tour.IsOn() {
			t.Errorf("enter pressed the button %d times, and the tour's on: %v", pressed, r.tour.IsOn())
		}
	})
}

func TestHandleKey(t *testing.T) {
	t.Parallel()
	tour := New(steps()...)
	press := func(code rune) bool {
		_, used := tour.HandleKey(tea.KeyPressMsg{Code: code}, nil)
		return used
	}
	if press(tea.KeyEnter) {
		t.Error("used a key before it started")
	}
	tour.Start()
	if press(tea.KeyLeft) {
		t.Error("went back from the first step")
	}
	if !press(tea.KeyEnter) || !press(tea.KeyRight) || !press(tea.KeyLeft) || tour.Index() != 1 {
		t.Errorf("at %d, want 1", tour.Index())
	}
	if press('x') {
		t.Error("used a key it has no binding for")
	}
	if !press(tea.KeyEscape) || tour.IsOn() {
		t.Error("esc didn't end the tour")
	}
}

func TestRebind(t *testing.T) {
	inTime(t, func(t *testing.T) {
		r := plain(t, New(steps()...))
		km := DefaultKeyMap()
		km.Next = key.New("tour.next", "next", "n")
		km.Skip = key.Binding{}
		r.tour.KeyMap(km)
		r.run(r.tour.Start())
		r.shows("Next n")
		r.press("n", "esc")
		if r.tour.Index() != 1 {
			t.Errorf("at %d, want 1, as esc does nothing", r.tour.Index())
		}
	})
}

func TestSetSteps(t *testing.T) {
	inTime(t, func(t *testing.T) {
		r := plain(t, New(steps()...))
		r.run(r.tour.Go(2))
		r.tour.SetSteps(steps()[:3]...)
		r.shows("3 / 3")
		r.tour.SetSteps(steps()[:1]...)
		r.hides("1 / 1")
		if r.tour.IsOn() || len(r.sent) != 0 || !r.focus.Is("list") {
			t.Errorf("on: %v, sent: %v, focus: %q", r.tour.IsOn(), r.sent, r.focus.Current())
		}
		r.tour.End() // again
		if r.tour.Next() != nil || r.tour.Back() != nil || r.tour.Skip() != nil {
			t.Error("a tour that's over still moves")
		}
	})
}

// TestGlide checks that the light moves from one target to the next, and starts
// from where it is if another step comes first.
func TestGlide(t *testing.T) {
	inTime(t, func(t *testing.T) {
		r := plain(t, New(steps()...))
		r.ui.SetTheme(style.New(terminals()["truecolor"].palette, style.WithMotion(anim.Full)))
		if !anim.Animates() {
			t.Skip("motion is off")
		}
		r.tour.Go(1)
		r.draw()
		time.Sleep(time.Second)
		r.draw()
		folders, _ := r.ui.Frame().Rect("folders")
		message, _ := r.ui.Frame().Rect("message")
		if r.tour.lit != folders {
			t.Fatalf("lit %v, want %v", r.tour.lit, folders)
		}
		r.tour.Next()
		time.Sleep(60 * time.Millisecond)
		r.draw()
		mid := r.tour.lit
		if mid.Min.X <= folders.Min.X || mid.Min.X >= message.Min.X {
			t.Errorf("lit %v on the way from %v to %v", mid, folders, message)
		}
		r.tour.Back()
		if r.tour.from != mid {
			t.Errorf("moves on from %v, want %v", r.tour.from, mid)
		}
		time.Sleep(time.Second)
		r.draw()
		if r.tour.lit != folders {
			t.Errorf("lit %v in the end, want %v", r.tour.lit, folders)
		}
	})
}

func TestLightComparable(t *testing.T) {
	t.Parallel()
	l := func() fx.Effect {
		return light{ring: lipgloss.ThickBorder(), line: lipgloss.Color("#ff0000"), dim: 0.5}
	}
	if l() != l() {
		t.Error("the same light isn't equal")
	}
}

func BenchmarkFrame(b *testing.B) {
	tour := New(steps()...)
	tour.Go(1)
	ui := bloom.New()
	page := bloom.Column(bloom.Fixed(20, bloom.Text("folders").ID("folders")), bloom.Fill(bloom.Text("page")))
	b.ReportAllocs()
	for b.Loop() {
		ui.Render(120, 40, tour.Attach(page))
	}
}

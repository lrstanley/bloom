// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package board

import (
	"image"
	"math/rand/v2"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func columns() []Column {
	return []Column{
		{Key: "todo", Title: "Backlog"},
		{Key: "doing", Title: "In progress", Limit: 3},
		{Key: "review", Title: "Review", Limit: 3},
		{Key: "done", Title: "Done"},
	}
}

func lanes() []Lane {
	return []Lane{{Key: "platform", Title: "Platform"}, {Key: "docs", Title: "Docs"}}
}

var (
	api  = Label{"api", style.Info}
	bug  = Label{"bug", style.Danger}
	docs = Label{"docs", style.Success}
)

func items() []Item {
	return []Item{
		{Key: "rate", Column: "todo", Lane: "platform", Title: "Rate limit the public API", Labels: []Label{api}, Assignee: "Mia Kern"},
		{Key: "login", Column: "todo", Lane: "platform", Title: "Fix the login", Labels: []Label{bug, api, docs}, Assignee: "Jo Park"},
		{Key: "guide", Column: "todo", Lane: "docs", Title: "Write a guide", Labels: []Label{docs}},
		{Key: "cache", Column: "doing", Lane: "platform", Title: "Cache the sessions", Labels: []Label{api}, Assignee: "Mia Kern"},
		{Key: "retry", Column: "doing", Lane: "platform", Title: "Retry failed jobs", Assignee: "Ana Silva"},
		{Key: "leak", Column: "doing", Lane: "platform", Title: "Find the memory leak", Labels: []Label{bug}},
		{Key: "intro", Column: "doing", Lane: "docs", Title: "A shorter intro", Labels: []Label{docs}, Assignee: "Jo Park"},
		{Key: "deploy", Column: "review", Lane: "platform", Title: "Deploy from main", Disabled: true, Reason: "frozen"},
		{Key: "tls", Column: "done", Lane: "platform", Title: "Renew certificates", Labels: []Label{api}},
		{Key: "typo", Column: "done", Lane: "docs", Title: "Typos", Labels: []Label{docs}},
	}
}

func sample() *Model { return New(columns()...).SetItems(items()...) }

// rig is a board in a Root, which the tests send keys and the mouse to.
type rig struct {
	t     *testing.T
	m     *Model
	ui    *bloom.Root
	focus bloom.Focus
	w, h  int
	msgs  []tea.Msg // what the board sent
}

func rigged(t *testing.T, m *Model, w, h int) *rig {
	t.Helper()
	r := &rig{t: t, m: m, w: w, h: h}
	r.ui = bloom.New(bloom.WithFocus(&r.focus))
	m.SetID("board").FocusFrom(&r.focus).Focus()
	r.draw()
	return r
}

func (r *rig) draw() string {
	r.ui.Render(r.w, r.h, r.m)
	return ansi.Strip(r.ui.Render(r.w, r.h, r.m))
}

// send sends msgs, and draws after each of them, as a program does.
func (r *rig) send(msgs ...tea.Msg) {
	r.t.Helper()
	for _, msg := range msgs {
		r.run(r.ui.Update(msg))
		r.draw()
	}
}

func (r *rig) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case nil:
	case tea.BatchMsg:
		for _, c := range msg {
			r.run(c)
		}
	case MoveMsg, ActivateMsg, DropMsg, FoldMsg:
		r.msgs = append(r.msgs, msg)
	}
}

// keys presses keys by their names.
func (r *rig) keys(names ...string) {
	r.t.Helper()
	for _, n := range names {
		r.send(press(n))
	}
}

func press(name string) tea.KeyPressMsg {
	codes := map[string]rune{
		"up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight,
		"enter": tea.KeyEnter, "esc": tea.KeyEscape, "home": tea.KeyHome, "end": tea.KeyEnd,
		"pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown,
	}
	var k tea.KeyPressMsg
	if rest, ok := strings.CutPrefix(name, "shift+"); ok {
		k.Mod, name = tea.ModShift, rest
	}
	if k.Code = codes[name]; k.Code == 0 {
		k.Code, k.Text = rune(name[0]), name
	}
	return k
}

// on returns a point on the card with key k.
func (r *rig) on(k string) image.Point {
	r.t.Helper()
	at, ok := r.ui.Frame().Visible(r.m.cardID(k))
	if !ok {
		r.t.Fatalf("%s isn't in sight:\n%s", k, r.draw())
	}
	return at.Min.Add(image.Pt(2, 0))
}

func down(p image.Point) tea.Msg {
	return tea.MouseClickMsg{X: p.X, Y: p.Y, Button: tea.MouseLeft}
}

func move(p image.Point) tea.Msg {
	return tea.MouseMotionMsg{X: p.X, Y: p.Y, Button: tea.MouseLeft}
}

func up(p image.Point) tea.Msg {
	return tea.MouseReleaseMsg{X: p.X, Y: p.Y, Button: tea.MouseLeft}
}

func (r *rig) click(p image.Point) { r.t.Helper(); r.send(down(p), up(p)) }

// cards returns the keys of the cards of each column, a lane to a line.
func (r *rig) cards() string { return dealt(r.m) }

func dealt(m *Model) string {
	var b strings.Builder
	for lane := range m.laneCount() {
		if lane > 0 {
			b.WriteString("\n")
		}
		for col := range m.columns {
			if col > 0 {
				b.WriteString(" | ")
			}
			for at, i := range m.cell(lane, col) {
				if at > 0 {
					b.WriteString(" ")
				}
				b.WriteString(m.items[i].key())
			}
		}
	}
	return b.String()
}

func (r *rig) at(want string) {
	r.t.Helper()
	if got := r.m.Cursor().Key; got != want {
		r.t.Fatalf("the cursor is on %q, want %q:\n%s", got, want, r.draw())
	}
}

func (r *rig) has(want string) {
	r.t.Helper()
	if got := r.cards(); got != want {
		r.t.Fatalf("the cards are\n%s\nwant\n%s", got, want)
	}
}

// last returns the last message of type M that the board sent.
func last[M any](r *rig) M {
	r.t.Helper()
	for _, msg := range slices.Backward(r.msgs) {
		if m, ok := msg.(M); ok {
			return m
		}
	}
	r.t.Fatalf("no %T was sent", *new(M))
	panic("unreachable")
}

const plain = "rate login guide | cache retry leak intro | deploy | tls typo"

func TestCursor(t *testing.T) {
	t.Parallel()
	r := rigged(t, sample(), 110, 30)
	r.has(plain)
	r.at("rate")
	r.keys("up")
	r.at("rate")
	r.keys("down", "down")
	r.at("guide")
	// It keeps to its height in sight across a shorter column.
	r.keys("right")
	r.at("leak")
	r.keys("right")
	r.at("deploy")
	r.keys("left")
	r.at("leak")
	r.keys("end")
	r.at("intro")
	r.keys("home", "right", "right", "right")
	r.at("tls")
	if got := last[MoveMsg](r); got.Key != "tls" || got.Column != "done" || got.ID != "board" || got.Item.Title != "Renew certificates" {
		t.Fatalf("the last MoveMsg is %+v", got)
	}
}

func TestCursorLanes(t *testing.T) {
	t.Parallel()
	r := rigged(t, sample().SetLanes(lanes()...), 110, 40)
	r.has("rate login | cache retry leak | deploy | tls\nguide | intro |  | typo")
	r.keys("down", "down")
	r.at("guide")
	r.keys("right", "right")
	r.at("")
	if e := r.m.Cursor(); e.Column != "review" || e.Lane != "docs" {
		t.Fatalf("the cursor is on %+v, want the empty column", e)
	}
	r.keys("right")
	r.at("typo")
	r.keys("up")
	r.at("tls")
	// A folded lane takes the cursor once, and enter unfolds it.
	r.keys("f")
	r.at("")
	if got := last[FoldMsg](r); got.Lane != "platform" || !got.Folded {
		t.Fatalf("the FoldMsg is %+v", got)
	}
	r.keys("down")
	r.at("typo")
	r.keys("up", "enter")
	r.at("tls")
	if r.m.Folded("platform") {
		t.Fatal("enter didn't unfold the lane")
	}
}

func TestCollapse(t *testing.T) {
	t.Parallel()
	r := rigged(t, sample(), 110, 30)
	r.keys("right", "c")
	r.at("")
	if got := last[FoldMsg](r); got.Column != "doing" || !got.Folded || got.Lane != "" {
		t.Fatalf("the FoldMsg is %+v", got)
	}
	// The header still warns.
	if got := r.draw(); !strings.Contains(got, "▸ 4 ▲") {
		t.Fatalf("the header of a collapsed column doesn't warn:\n%s", got)
	}
	r.keys("down", "right")
	r.at("deploy")
	r.keys("left", "enter")
	r.at("cache")
	// A card that's moved to a collapsed column goes to its end.
	r.keys("left")
	r.m.SetCollapsed("doing", true)
	r.keys("shift+right")
	r.has("login guide | cache retry leak intro rate | deploy | tls typo")
	// A click on its spine expands it.
	head, _ := r.ui.Frame().Rect(r.m.columnID(1))
	r.click(head.Min.Add(image.Pt(1, 2)))
	if r.m.Collapsed("doing") {
		t.Fatal("a click on the spine didn't expand the column")
	}
	r.at("rate")
}

func TestCarry(t *testing.T) {
	t.Parallel()
	r := rigged(t, sample(), 110, 40)
	r.keys("down", "shift+right")
	r.has("rate guide | cache login retry leak intro | deploy | tls typo")
	r.at("login")
	got := last[DropMsg](r)
	if got.Key != "login" || got.FromColumn != "todo" || got.Column != "doing" || got.Item.Column != "doing" ||
		got.Before != "retry" || got.Index != 1 || got.Lane != "" {
		t.Fatalf("the DropMsg is %+v", got)
	}
	r.keys("shift+up", "shift+up")
	r.has("rate guide | login cache retry leak intro | deploy | tls typo")
	r.keys("shift+down", "shift+down")
	r.has("rate guide | cache retry login leak intro | deploy | tls typo")
	// It keeps to its height past a shorter column, and stays on the board.
	r.keys("shift+right", "shift+right", "shift+right")
	r.has("rate guide | cache retry leak intro | deploy | tls typo login")
	// The items are in the order that the board shows, so they can be given back.
	again := New(columns()...).SetItems(r.m.Items()...)
	if got, want := dealt(again), r.cards(); got != want {
		t.Fatalf("a board of Items() has\n%s\nwant\n%s", got, want)
	}
}

func TestCarryLanes(t *testing.T) {
	t.Parallel()
	r := rigged(t, sample().SetLanes(lanes()...), 110, 40)
	r.keys("down", "shift+down")
	r.has("rate | cache retry leak | deploy | tls\nlogin guide | intro |  | typo")
	if got := last[DropMsg](r); got.Lane != "docs" || got.FromLane != "platform" || got.Item.Lane != "docs" || got.Before != "guide" {
		t.Fatalf("the DropMsg is %+v", got)
	}
	r.keys("shift+right", "shift+right")
	r.has("rate | cache retry leak | deploy | tls\nguide | intro | login | typo")
	r.keys("shift+up")
	r.has("rate | cache retry leak | deploy login | tls\nguide | intro |  | typo")
}

func TestNotMovable(t *testing.T) {
	t.Parallel()
	r := rigged(t, sample(), 110, 30)
	r.m.SetCursor("deploy")
	r.keys("shift+left", "enter")
	r.send(down(r.on("deploy")), move(r.on("cache")), up(r.on("cache")))
	r.has(plain)
	if len(r.msgs) > 0 {
		t.Fatalf("a disabled card sent %+v", r.msgs)
	}
	r.m.Movable(false)
	r.m.SetCursor("cache")
	r.keys("shift+left")
	r.send(down(r.on("cache")), move(r.on("tls")), up(r.on("tls")))
	r.has(plain)
}

func TestDrag(t *testing.T) {
	t.Parallel()
	r := rigged(t, sample(), 110, 30)
	to := r.on("retry")
	r.send(down(r.on("rate")), move(r.on("rate").Add(image.Pt(0, 1))))
	if r.m.Dragging() {
		t.Fatal("a move on the card itself dragged it")
	}
	r.send(move(to))
	if !r.m.Dragging() {
		t.Fatal("the card isn't dragged")
	}
	// The cards make room for it, but it's still where it was for the program.
	r.has("login guide | cache rate retry leak intro | deploy | tls typo")
	if got := r.m.Items()[0].Column; got != "todo" || len(r.msgs) > 0 {
		t.Fatalf("the item is in %q before the drop, and the board sent %+v", got, r.msgs)
	}
	r.keys("right") // the keys don't take the cursor off it
	r.at("rate")
	r.send(up(to))
	r.has("login guide | cache rate retry leak intro | deploy | tls typo")
	if got := last[DropMsg](r); got.Key != "rate" || got.FromColumn != "todo" || got.Column != "doing" || got.Before != "retry" {
		t.Fatalf("the DropMsg is %+v", got)
	}
	r.at("rate")
}

// In the frame, a card that a key moved is where it goes from the start. With lanes, the
// others are drawn all the time.
func TestGlide(t *testing.T) {
	t.Parallel()
	for name, m := range map[string]*Model{"columns": sample(), "lanes": sample().SetLanes(lanes()...)} {
		now := time.Unix(0, 0)
		clock := func() time.Time { return now }
		m.now = clock
		r := bloom.New(bloom.WithClock(clock))
		draw := func() string { return ansi.Strip(r.Render(110, 30, m)) }
		draw()
		draw()
		to, _ := r.Frame().Rect(m.cardID("retry"))
		m.down(1)
		m.carryBeside(1)
		start := draw()
		if at, _ := r.Frame().Rect(m.cardID("login")); at != to {
			t.Errorf("%s: the card is at %v, want %v", name, at, to)
		}
		if m.laned() && !strings.Contains(start, "Retry failed jobs") {
			t.Errorf("%s: a card that makes room isn't drawn:\n%s", name, start)
		}
		now = now.Add(time.Second)
		draw()
		end := draw()
		if start == end || !strings.Contains(end, "Fix the login") {
			t.Errorf("%s: the card didn't slide in, from\n%s\nto\n%s", name, start, end)
		}
	}
}

// A drag right after a key moved a card doesn't aim at cards that still glide.
func TestDragAfterCarry(t *testing.T) {
	t.Parallel()
	r := rigged(t, sample(), 110, 30)
	r.keys("shift+right")
	r.has("login guide | rate cache retry leak intro | deploy | tls typo")
	p := image.Pt(r.on("deploy").X, 6)
	r.send(down(r.on("login")), move(p.Sub(image.Pt(27, 0))))
	for range 4 {
		r.send(move(p.Sub(image.Pt(27, 0))))
		r.has("guide | rate login cache retry leak intro | deploy | tls typo")
	}
}

func TestDragUndone(t *testing.T) {
	t.Parallel()
	r := rigged(t, sample(), 110, 30)
	from, to := r.on("login"), r.on("tls")
	r.send(down(from), move(to))
	r.has("rate guide | cache retry leak intro | deploy | login tls typo")
	// Back over where it was, it goes back there, and a drop says nothing.
	r.send(move(from), up(from))
	r.has(plain)
	r.send(down(from), move(to))
	r.keys("esc")
	r.has(plain)
	r.send(move(to), up(to))
	r.has(plain)
	if r.m.Dragging() || slices.ContainsFunc(r.msgs, func(m tea.Msg) bool { _, ok := m.(DropMsg); return ok }) {
		t.Fatalf("a cancelled drag sent %+v", r.msgs)
	}
	// New items end a drag as well.
	r.send(down(from), move(to))
	r.m.SetItems(items()...)
	r.send(up(to))
	r.has(plain)
}

// However a drag is cut off, the card goes back to its column.
func TestDragCanceled(t *testing.T) {
	t.Parallel()
	for name, cut := range map[string]func(r *rig, at image.Point){
		"blur":         func(r *rig, _ image.Point) { r.send(tea.BlurMsg{}) },
		"lost release": func(r *rig, at image.Point) { r.send(tea.MouseMotionMsg{X: at.X, Y: at.Y}) },
		"other press":  func(r *rig, _ image.Point) { r.send(down(r.on("cache"))) },
	} {
		r := rigged(t, sample(), 110, 30)
		from, to := r.on("login"), r.on("tls")
		r.send(down(from), move(to))
		cut(r, to)
		r.has(plain)
		r.send(up(to))
		if r.m.Dragging() || slices.ContainsFunc(r.msgs, func(m tea.Msg) bool { _, ok := m.(DropMsg); return ok }) {
			t.Errorf("%s: sent %+v", name, r.msgs)
		}
	}
}

// Off the board, a card goes back.
func TestDragOutside(t *testing.T) {
	t.Parallel()
	m := sample().SetID("board")
	r := bloom.New()
	draw := func() {
		r.Render(114, 30, bloom.Row(bloom.Fixed(110, m), bloom.Fixed(4, nil)))
	}
	draw()
	at, _ := r.Frame().Visible(m.cardID("rate"))
	tls, _ := r.Frame().Visible(m.cardID("tls"))
	for _, msg := range []tea.Msg{down(at.Min.Add(image.Pt(1, 1))), move(tls.Min)} {
		r.Update(msg)
		draw()
	}
	if got, want := dealt(m), "login guide | cache retry leak intro | deploy | rate tls typo"; got != want {
		t.Fatalf("the cards are\n%s\nwant\n%s", got, want)
	}
	r.Update(move(image.Pt(112, 4)))
	draw()
	if got := dealt(m); got != plain {
		t.Fatalf("off the board, the cards are\n%s\nwant\n%s", got, plain)
	}
	r.Update(up(image.Pt(112, 4)))
	if m.Dragging() {
		t.Fatal("the drag didn't end")
	}
}

func TestDragLanes(t *testing.T) {
	t.Parallel()
	r := rigged(t, sample().SetLanes(lanes()...), 110, 30)
	gap, _ := r.ui.Frame().Visible(r.m.emptyID(1, 2))
	r.send(down(r.on("rate")), move(gap.Min.Add(image.Pt(3, 1))))
	r.has("login | cache retry leak | deploy | tls\nguide | intro | rate | typo")
	r.send(up(r.on("rate")))
	if got := last[DropMsg](r); got.Column != "review" || got.Lane != "docs" || got.FromLane != "platform" {
		t.Fatalf("the DropMsg is %+v", got)
	}
	// On the heading of a folded lane, it goes to the end there.
	r.m.SetFolded("docs", true)
	r.draw()
	head, _ := r.ui.Frame().Visible(r.m.laneID(1))
	p := image.Pt(r.on("cache").X, head.Min.Y)
	r.send(down(r.on("cache")), move(p), up(p))
	r.has("login | retry leak | deploy | tls\nguide | intro cache | rate | typo")
	// In a collapsed column too, wherever it's dropped.
	r.m.SetCollapsed("done", true)
	r.draw()
	head, _ = r.ui.Frame().Visible(r.m.columnID(3))
	p = head.Min.Add(image.Pt(1, 0))
	r.send(down(r.on("login")), move(p), up(p))
	r.has(" | retry leak | deploy | tls login\nguide | intro cache | rate | typo")
}

// A card of one line takes the place of the one it's dragged onto, whichever way it comes.
func TestDragCompact(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ card, to, want string }{
		{"retry", "cache", "rate login guide | retry cache leak intro | deploy | tls typo"},
		{"leak", "cache", "rate login guide | leak cache retry intro | deploy | tls typo"},
		{"cache", "leak", "rate login guide | retry leak cache intro | deploy | tls typo"},
		{"rate", "cache", "login guide | rate cache retry leak intro | deploy | tls typo"},
	} {
		r := rigged(t, sample().Look(Compact), 110, 20)
		to := r.on(tt.to)
		r.send(down(r.on(tt.card)), move(to), up(to))
		r.has(tt.want)
		// Events that come before the board is drawn again don't go back and forth.
		r = rigged(t, sample().Look(Compact), 110, 20)
		r.send(down(r.on(tt.card)))
		for range 3 {
			r.run(r.ui.Update(move(to)))
		}
		r.has(tt.want)
	}
}

// While the heading of a lane covers the first line in sight, a card still drops in the lane
// under the pointer.
func TestDragUnderHeading(t *testing.T) {
	t.Parallel()
	for _, look := range []Look{Outlined, Compact} {
		its := append(big("a", 12), Item{Title: "x", Column: "a"}, Item{Title: "y", Column: "a"})
		for i := range its {
			its[i].Lane = "one"
			if i >= 12 {
				its[i].Lane = "two"
			}
		}
		m := New(Column{Title: "a"}, Column{Title: "b"}).SetLanes(Lane{Title: "one"}, Lane{Title: "two"}).SetItems(its...).Look(look)
		r := rigged(t, m, 60, 15)
		m.SetCursor("y")
		r.draw()
		p := r.on("y").Add(image.Pt(30, 0))
		r.send(down(r.on("y")), move(p), up(p))
		if got := last[DropMsg](r); got.Lane != "two" || got.Column != "b" {
			t.Errorf("%s: the card was dropped in lane %q, column %q", look, got.Lane, got.Column)
		}
	}
}

// Each line of a lane is as tall as a card, also if the cards on it are in columns that are
// out of sight.
func TestLanesOutOfSight(t *testing.T) {
	t.Parallel()
	m := New(Column{Title: "a"}, Column{Title: "b"}, Column{Title: "c"}).SetLanes(Lane{}).SetItems(big("c", 1000)...)
	r := rigged(t, m, 40, 20)
	if v, ok := r.ui.Frame().List(m.listID(0)); !ok || v.Visible > 8 {
		t.Fatalf("the list shows %+v, want the few lines that fit", v)
	}
}

// Nothing but the drag moves the cursor, which is on the card that's dragged.
func TestDragUndisturbed(t *testing.T) {
	t.Parallel()
	r := rigged(t, sample(), 110, 30)
	to := r.on("tls")
	r.send(down(r.on("rate")), move(to))
	p := r.on("leak")
	r.send(tea.MouseClickMsg{X: p.X, Y: p.Y, Button: tea.MouseRight})
	r.at("rate")
	r.send(move(to), up(to))
	r.has("login guide | cache retry leak intro | deploy | rate tls typo")
}

// A drag whose end the board never saw doesn't go on with the next press.
func TestDragCutOff(t *testing.T) {
	t.Parallel()
	for _, lifted := range []bool{false, true} {
		r := rigged(t, sample(), 110, 30)
		r.send(down(r.on("rate")))
		if lifted {
			r.send(move(r.on("tls")))
		}
		r.m.Movable(false)
		r.draw()
		r.send(up(r.on("tls")))
		r.m.Movable(true)
		r.draw()
		r.click(r.on("tls"))
		r.has(plain)
		to := r.on("cache")
		r.send(down(r.on("rate")), move(to), up(to))
		r.has("login guide | rate cache retry leak intro | deploy | tls typo")
	}
}

// The callbacks can use the board.
func TestCallbacks(t *testing.T) {
	t.Parallel()
	m := sample()
	m.OnDrop(func(DropMsg) tea.Cmd {
		if m.Dragging() || !m.SetCursor("typo") {
			t.Error("the drag still goes on in OnDrop")
		}
		return nil
	})
	r := rigged(t, m, 110, 30)
	to := r.on("cache")
	r.send(down(r.on("rate")), move(to), up(to))
	r.at("typo")

	m = sample()
	m.OnMove(func(MoveMsg) tea.Cmd { m.SetItems(m.Items()...); return nil })
	r = rigged(t, m, 110, 30)
	to = r.on("tls")
	r.send(down(r.on("login")), move(to), up(to))
	r.has(plain) // the new items ended the drag
}

// A click can come before the board is drawn with fewer columns and lanes.
func TestClickOnWhatsGone(t *testing.T) {
	t.Parallel()
	r := rigged(t, sample().SetLanes(lanes()...).SetCollapsed("done", true), 110, 30)
	var at []image.Point
	for _, id := range []bloom.ID{r.m.laneID(1), r.m.columnID(3), r.m.emptyID(1, 2)} {
		p, _ := r.ui.Frame().Visible(id)
		at = append(at, p.Min.Add(image.Pt(3, 0)))
	}
	r.m.SetLanes().SetColumns(columns()[:2]...)
	for _, p := range at {
		r.ui.Update(down(p))
		r.ui.Update(up(p))
		r.ui.Update(tea.MouseClickMsg{X: p.X, Y: p.Y, Button: tea.MouseRight})
	}
}

// A cursor that's set to a card in sight doesn't scroll there.
func TestSetCursorKeepsScroll(t *testing.T) {
	t.Parallel()
	r := rigged(t, New(Column{Title: "a"}).SetItems(big("a", 30)...), 40, 20)
	for range 12 {
		r.keys("down")
	}
	v, _ := r.ui.Frame().List(r.m.listID(0))
	r.m.SetCursor("a" + strconv.Itoa(v.First))
	r.draw()
	if got, _ := r.ui.Frame().List(r.m.listID(0)); got.First != v.First {
		t.Fatalf("the first card in sight went from %d to %d", v.First, got.First)
	}
}

// A drag at the edge of a column scrolls it.
func TestDragScrolls(t *testing.T) {
	t.Parallel()
	r := rigged(t, New(Column{Title: "a"}, Column{Title: "b"}).SetItems(append(big("b", 20), Item{Title: "x", Column: "a"})...), 60, 12)
	p := image.Pt(40, 11)
	r.send(down(r.on("x")))
	for range 40 {
		r.send(move(p))
	}
	r.send(up(p))
	if got := r.m.Cursor(); got.Column != "b" || got.Key != "x" {
		t.Fatalf("the cursor is on %+v", got)
	}
	if got := last[DropMsg](r).Index; got < 18 {
		t.Fatalf("the card was dropped at %d, want the end of the column", got)
	}
	r.on("x") // it's in sight
}

// big returns n items in a column.
func big(column string, n int) []Item {
	out := make([]Item, n)
	for i := range out {
		out[i] = Item{Title: column + strconv.Itoa(i), Column: column}
	}
	return out
}

func TestClick(t *testing.T) {
	t.Parallel()
	r := rigged(t, sample(), 110, 30)
	r.click(r.on("retry"))
	r.at("retry")
	if got := last[ActivateMsg](r); got.Key != "retry" {
		t.Fatalf("the ActivateMsg is %+v", got)
	}
	// A hand that isn't steady still clicks.
	p := r.on("tls")
	r.send(down(p), move(p.Add(image.Pt(1, 1))), up(p.Add(image.Pt(1, 1))))
	r.at("tls")
	if got := last[ActivateMsg](r); got.Key != "tls" {
		t.Fatalf("the ActivateMsg is %+v", got)
	}
	r.m.ActivateOnDoubleClick(true)
	r.draw()
	r.msgs = nil
	p = r.on("cache")
	r.click(p)
	r.at("cache")
	if slices.ContainsFunc(r.msgs, func(m tea.Msg) bool { _, ok := m.(ActivateMsg); return ok }) {
		t.Fatal("one click activated the card")
	}
	r.click(p)
	if got := last[ActivateMsg](r); got.Key != "cache" {
		t.Fatalf("the ActivateMsg is %+v", got)
	}
}

// The right button moves the cursor, and the click passes to what's around the board.
func TestRightClick(t *testing.T) {
	t.Parallel()
	r := rigged(t, sample(), 110, 30)
	p := r.on("leak")
	r.send(tea.MouseClickMsg{X: p.X, Y: p.Y, Button: tea.MouseRight})
	r.at("leak")
}

func TestWheel(t *testing.T) {
	t.Parallel()
	r := rigged(t, New(Column{Title: "a"}, Column{Title: "b"}).SetItems(append(big("a", 20), big("b", 20)...)...), 60, 12)
	p := r.on("b0")
	r.send(tea.MouseWheelMsg{X: p.X, Y: p.Y, Button: tea.MouseWheelDown})
	if got := r.draw(); strings.Contains(got, "b0") || !strings.Contains(got, "a0") {
		t.Fatalf("the wheel didn't scroll only column b:\n%s", got)
	}
	r.at("a0")
	// The column under the cursor scrolls away from it, and a key brings it back.
	p = r.on("a0")
	for range 5 {
		r.send(tea.MouseWheelMsg{X: p.X, Y: p.Y, Button: tea.MouseWheelDown})
	}
	if got := r.draw(); strings.Contains(got, "a0") {
		t.Fatalf("the wheel didn't scroll column a:\n%s", got)
	}
	r.at("a0")
	r.keys("down")
	r.at("a1")
	r.on("a1")
}

// Columns that don't fit show as the cursor gets to them, or by the arrows at the sides.
func TestPan(t *testing.T) {
	t.Parallel()
	r := rigged(t, sample(), 60, 14)
	if got := r.draw(); strings.Contains(got, "Review") || !strings.Contains(got, "›") || strings.Contains(got, "‹") {
		t.Fatalf("want the first two columns:\n%s", got)
	}
	r.keys("right", "right")
	if got := r.draw(); !strings.Contains(got, "Review") || !strings.Contains(got, "‹") {
		t.Fatalf("the column under the cursor isn't in sight:\n%s", got)
	}
	r.keys("left", "left")
	r.click(image.Pt(59, 0))
	if got := r.draw(); strings.Contains(got, "Backlog") || !strings.Contains(got, "Review") {
		t.Fatalf("a click on the arrow didn't go on:\n%s", got)
	}
	r.at("rate")
	r.click(image.Pt(0, 0))
	if got := r.draw(); !strings.Contains(got, "Backlog") {
		t.Fatalf("a click on the arrow didn't go back:\n%s", got)
	}
}

func TestSetItems(t *testing.T) {
	t.Parallel()
	r := rigged(t, sample(), 110, 30)
	r.m.SetCursor("retry")
	its := items()
	its[4].Column = "done"
	r.m.SetItems(its...)
	r.at("retry")
	if got := r.m.Cursor().Column; got != "done" {
		t.Fatalf("the cursor is in %q, want the card's new column", got)
	}
	r.m.SetItems(slices.Delete(its, 4, 5)...)
	r.at("tls")
	r.m.SetItems()
	r.at("")
	r.m.SetColumns()
	r.at("")
	r.keys("down", "right", "shift+right", "enter", "c", "pgdown")
	r.draw()
	// Items in columns and lanes that there aren't are left out.
	r.m.SetColumns(columns()...).SetLanes(lanes()...).SetItems(Item{Title: "a"}, Item{Title: "b", Column: "todo"}, Item{Title: "c", Column: "todo", Lane: "docs"})
	r.has(" |  |  | \nc |  |  | ")
	if got := len(r.m.Items()); got != 3 {
		t.Fatalf("Items returns %d items, want all 3", got)
	}
}

func TestLimit(t *testing.T) {
	t.Parallel()
	r := rigged(t, sample(), 110, 30)
	if got := r.draw(); !strings.Contains(got, "4/3 ▲") || !strings.Contains(got, "1/3 ") || strings.Contains(got, "1/3 ▲") {
		t.Fatalf("only the column that's over its limit should warn:\n%s", got)
	}
	r.m.SetCursor("cache")
	r.keys("shift+left")
	if got := r.draw(); strings.Contains(got, "▲") {
		t.Fatalf("the column is at its limit, and still warns:\n%s", got)
	}
}

func TestRebind(t *testing.T) {
	t.Parallel()
	km, err := key.NewMap(map[string][]string{"board.move-right": {">"}})
	if err != nil {
		t.Fatal(err)
	}
	r := rigged(t, sample().Rebind(km), 110, 30)
	r.keys(">")
	r.has("login guide | rate cache retry leak intro | deploy | tls typo")
}

// The board draws only the cards in sight.
func TestDrawsInSight(t *testing.T) {
	t.Parallel()
	for name, m := range map[string]*Model{
		"columns": New(Column{Title: "a"}),
		"lanes":   New(Column{Title: "a"}).SetLanes(Lane{}),
	} {
		drawn := map[string]bool{}
		m.SetItems(big("a", 5000)...).Render(func(c Card) bloom.Child {
			drawn[c.Key] = true
			return bloom.Text(c.Item.Title)
		})
		bloom.Render(40, 20, m)
		if len(drawn) > 20 {
			t.Errorf("with %s, drawing 20 lines drew %d cards", name, len(drawn))
		}
	}
}

// Whatever the user does, each card stays on the board once, the cursor is on a place that
// there is, and the board draws.
func TestRandom(t *testing.T) {
	t.Parallel()
	names := []string{
		"up", "down", "left", "right", "home", "end", "pgup", "pgdown", "enter", "c", "f", "esc",
		"shift+up", "shift+down", "shift+left", "shift+right",
	}
	for seed := range uint64(30) {
		t.Run(strconv.FormatUint(seed, 10), func(t *testing.T) {
			t.Parallel()
			rnd := rand.New(rand.NewPCG(seed, 1)) //nolint:gosec // for tests
			m := sample()
			if seed%2 == 0 {
				m.SetLanes(lanes()...)
			}
			m.Look(Look(seed % 3))
			r := rigged(t, m, 20+rnd.IntN(100), 4+rnd.IntN(30))
			held := false
			for range 200 {
				p := image.Pt(rnd.IntN(r.w), rnd.IntN(r.h))
				switch rnd.IntN(8) {
				case 0:
					r.send(down(p))
					held = true
				case 1:
					r.send(up(p))
					held = false
				case 2, 3:
					if held {
						r.send(move(p))
					}
				case 4:
					r.send(tea.MouseWheelMsg{X: p.X, Y: p.Y, Button: tea.MouseWheelDown - tea.MouseButton(rnd.IntN(2))})
				default:
					r.keys(names[rnd.IntN(len(names))])
				}
				var got []string
				for _, cell := range m.cells {
					for _, i := range cell {
						got = append(got, m.items[i].key())
					}
				}
				slices.Sort(got)
				want := make([]string, 0, len(got))
				for _, it := range items() {
					want = append(want, it.key())
				}
				slices.Sort(want)
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("the board has %v", got)
				}
				if at := m.cur.at; at < 0 || at >= max(len(m.cell(m.cur.lane, m.cur.col)), 1) {
					t.Fatalf("the cursor is at %+v", m.cur)
				}
				if i := m.itemAt(m.cur); i >= 0 && m.items[i].key() != m.curKey {
					t.Fatalf("the cursor is on %s, and its key is %s", m.items[i].key(), m.curKey)
				}
			}
		})
	}
}

// Every look's boxes are equally large, so nothing moves with the cursor.
func TestBoxes(t *testing.T) {
	t.Parallel()
	for _, th := range themes {
		for _, look := range []Look{Outlined, Filled, Compact} {
			s := StylesFor(th.theme.Scope, look)
			size := func(st lipgloss.Style) [2]int {
				return [2]int{st.GetHorizontalFrameSize(), st.GetVerticalFrameSize()}
			}
			for name, st := range map[string]lipgloss.Style{
				"Hover": s.Hover, "Cursor": s.Cursor, "CursorBlurred": s.CursorBlurred, "Dragged": s.Dragged,
			} {
				if size(st) != size(s.Card) {
					t.Errorf("%s, %s: %s takes %v, and Card %v", th.name, look, name, size(st), size(s.Card))
				}
			}
		}
	}
}

func TestLookString(t *testing.T) {
	t.Parallel()
	for look, want := range map[Look]string{Outlined: "outlined", Filled: "filled", Compact: "compact", 9: "look(9)"} {
		if got := look.String(); got != want {
			t.Errorf("String() is %q, want %q", got, want)
		}
	}
}

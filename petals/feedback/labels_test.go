// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package feedback

import (
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestBadge(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		b    *Badge
		w    int
		want string
	}{
		"count":         {NewCount(3), 9, "[3]"},
		"at the limit":  {NewCount(99), 9, "[99]"},
		"over it":       {NewCount(100), 9, "[99+]"},
		"another limit": {NewCount(100).Max(9), 9, "[9+]"},
		"label":         {NewCount(100).Label("new"), 9, "[new]"},
		"cut":           {NewBadge("needs review"), 9, "[needs …]"},
		"one line":      {NewBadge("a\nb"), 9, "[a b]"},
	} {
		if got := line(tc.b, tc.w); got != tc.want {
			t.Errorf("%s: drew %q, want %q", name, got, tc.want)
		}
	}
	// The badge keeps its size where there's more room.
	if got := strings.Split(bloom.Render(20, 3, NewBadge("x").Variant(style.Solid)), "\n"); strings.Contains(got[1], "\x1b[") {
		t.Errorf("it fills the second line: %q", got)
	}
}

func TestInitials(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]string{
		"Liam Stanley":         "LS",
		"ada king of lovelace": "AL",
		"mika":                 "MI",
		"X":                    "X",
		"deploy-bot":           "DB",
		"Ann Smith-Jones":      "AS",
		"jo.ray@example.com":   "JR",
		"(Dr.) Émile Zola":     "DZ",
		"山田太郎":                 "山",
		"山田 太郎":                "山",
		"":                     "?",
		" -- ":                 "?",
		"@mika":                "MI",
		"❤️ Ann":               "AN",
		"Ann ❤️":               "AN",
		"❤️Ann ❤️Smith":        "AS",
		"ann❤️smith":           "AS",
		"❤️":                   "?",
		"👨‍👩‍👧 Ann":            "AN",
		"e\u0301mile zola":     "E\u0301Z",
		"हिन्दी भाषा":          "हिभा",
	} {
		if got := Initials(name); got != want {
			t.Errorf("Initials(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestAvatar(t *testing.T) {
	t.Parallel()

	a := NewAvatar("Liam Stanley").Variant(style.Outline)
	for p, want := range map[Presence]string{
		NoPresence: "[LS]", Online: "[LS] ●", Away: "[LS] ◐", Busy: "[LS] ⊖", Offline: "[LS] ○",
	} {
		if got := line(a.Presence(p), 9); got != want {
			t.Errorf("%s: drew %q, want %q", p, got, want)
		}
	}
	if got := line(a.Initials("xy").Presence(Offline), 9); got != "[xy] ○" {
		t.Errorf("with other initials: %q", got)
	}
	if a.tone != AvatarTone("Liam Stanley") || a.Tone(style.Neutral).tone != style.Neutral {
		t.Error("the tone isn't the one picked from the name, or the one set")
	}
}

// The tooltips say what's cut from the label.
func TestLabelTooltips(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		c    bloom.Child
		want string
	}{
		"count":           {NewCount(1234), "1234"},
		"count that fits": {NewCount(12), ""},
		"cut":             {NewBadge("needs a review"), "needs a review"},
		"its own":         {NewBadge("needs a review").Tooltip("by Mika"), "by Mika"},
		"dot":             {NewDot("worker").Note("degraded"), "worker degraded"},
		"tag":             {NewTag("needs-review"), "needs-review"},
		"avatar":          {NewAvatar("Jo Ray").Presence(Away), "Jo Ray, away"},
		"avatar alone":    {NewAvatar("Jo Ray"), "Jo Ray"},
	} {
		ui := bloom.New(bloom.WithTooltips(bloom.Tooltips{Delay: -1, Truncated: bloom.TipSink, Explicit: bloom.TipSink}))
		tree := bloom.Column(bloom.Fixed(1, bloom.Row(bloom.Fixed(8, tc.c))), bloom.Fixed(1, bloom.TooltipSink()))
		ui.Render(24, 2, tree)
		ui.Update(tea.MouseMotionMsg{X: 2})
		_, got, _ := strings.Cut(ansi.Strip(ui.Render(24, 2, tree)), "\n")
		if got = strings.TrimSpace(got); got != tc.want {
			t.Errorf("%s: the tooltip is %q, want %q", name, got, tc.want)
		}
	}
}

// liveDot returns a live dot in a theme of the given depth, whose clock is at at.
func liveDot(sc style.Scope, at *time.Duration) *Dot {
	d := NewDot("").Styles(DotStylesFor(sc, style.Success))
	d.now = func() time.Time { return onEveryPace.Add(*at) }
	d.SetLive(true)
	return d
}

// Where colors mix, a live dot fades. Elsewhere it changes shape, and it's
// drawn still if motion is turned down.
func TestDotPulse(t *testing.T) {
	t.Parallel()

	var at time.Duration
	frames := func(d *Dot) (seen map[string]bool, asked bool) {
		seen = map[string]bool{}
		for at = 0; at < breathe; at += dotFrame {
			st := d.styles.Get()
			s, lasts := d.glyph(&st)
			seen[s], asked = true, asked || lasts > 0
		}
		return seen, asked
	}
	scopes := spinDepths()
	if seen, _ := frames(liveDot(scopes["truecolor"], &at)); len(seen) < 6 {
		t.Errorf("fades in %d steps", len(seen))
	}
	if seen, _ := frames(liveDot(scopes["16"], &at)); len(seen) != 2 {
		t.Errorf("with 16 colors, it's drawn in %d ways, want 2", len(seen))
	}
	for depth, level := range map[string]anim.MotionLevel{"truecolor": anim.Off, "16": anim.Reduced} {
		d := liveDot(scopes[depth], &at)
		st := d.styles.Get()
		st.Motion = level
		seen, asked := frames(d.Styles(st))
		if len(seen) != 1 || asked || line(d, 3) != "◉" {
			t.Errorf("%s with motion %v: drawn in %d ways, asks to be drawn again: %v, as %q", depth, level, len(seen), asked, line(d, 3))
		}
	}
	// Without colors, a still dot has to show its tone too.
	still := DotStylesFor(scopes["nocolor"], style.Danger)
	still.Motion = anim.Off
	if got := line(liveDot(scopes["nocolor"], &at).Styles(still), 3); got != "✗" {
		t.Errorf("a live danger dot without colors or motion is %q", got)
	}
	d := liveDot(scopes["truecolor"], &at)
	st := d.styles.Get()
	st.Motion = anim.Reduced
	if seen, _ := frames(d.Styles(st)); len(seen) < 6 {
		t.Error("with motion reduced, it doesn't fade")
	}
}

func TestDotBeats(t *testing.T) {
	t.Parallel()

	d := NewDot("api").Metronome(NewMetronome())
	beat := beatMsg{m: d.metronome(), gen: 1}
	if _, used := d.Update(beat); used {
		t.Error("a dot that isn't live used a beat")
	}
	if d.SetLive(true) == nil || !d.IsLive() {
		t.Fatal("a live dot asks for no beat")
	}
	if cmd, used := d.Update(beatMsg{m: d.metronome(), gen: d.metronome().gen}); !used || cmd == nil {
		t.Error("a live dot doesn't ask for the next beat")
	}
	if d.SetLive(false) != nil || d.IsLive() {
		t.Error("it's still live")
	}
	if _, used := d.Update(tea.KeyPressMsg{}); used {
		t.Error("it used a key")
	}
}

// send gives msgs to ui, laying c out before each. It returns the messages of
// the commands.
func send(ui *bloom.Root, c bloom.Child, msgs ...tea.Msg) (out []tea.Msg) {
	for _, msg := range msgs {
		ui.Render(24, 1, c)
		out = append(out, run(ui.Update(msg))...)
	}
	return out
}

// run returns the messages of cmd.
func run(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	batch, ok := msg.(tea.BatchMsg)
	if !ok {
		return []tea.Msg{msg}
	}
	var out []tea.Msg
	for _, c := range batch {
		out = append(out, run(c)...)
	}
	return out
}

func removed(msgs []tea.Msg) int {
	n := 0
	for _, m := range msgs {
		if _, ok := m.(RemoveMsg); ok {
			n++
		}
	}
	return n
}

func click(x int) []tea.Msg {
	m := tea.Mouse{X: x, Button: tea.MouseLeft}
	return []tea.Msg{tea.MouseClickMsg(m), tea.MouseReleaseMsg(m)}
}

func TestTagMouse(t *testing.T) {
	t.Parallel()

	tag := NewTag("backend")
	ui := bloom.New(bloom.WithClickDelay(false))
	if got := line(tag, 24); got != "[backend ×]" {
		t.Fatalf("drew %q", got)
	}
	if n := removed(send(ui, tag, click(3)...)); n != 0 {
		t.Error("a click on the text removes it")
	}
	for _, x := range []int{9, 10} { // the mark, and what's after it
		if n := removed(send(ui, tag, click(x)...)); n != 1 {
			t.Errorf("a click at %d asked %d times to remove it", x, n)
		}
	}
	send(ui, tag, tea.MouseMotionMsg{X: 9})
	if !tag.hovered {
		t.Error("the pointer isn't on the mark")
	}
}

func TestTagKeys(t *testing.T) {
	t.Parallel()

	var focus bloom.Focus
	ui := bloom.New(bloom.WithFocus(&focus))
	ran := 0
	a, b := NewTag("a").FocusFrom(&focus), NewTag("b").FocusFrom(&focus).OnRemove(func() tea.Cmd { ran++; return nil })
	row := bloom.Row(a, b)
	del, tab := tea.KeyPressMsg{Code: tea.KeyBackspace}, tea.KeyPressMsg{Code: tea.KeyTab}

	if n := removed(send(ui, row, del)); n != 0 || ran != 0 {
		t.Error("a key removed a tag without focus")
	}
	a.Focus()
	if n := removed(send(ui, row, del)); n != 1 || ran != 0 {
		t.Errorf("asked %d times to remove the first, and %d times the second", n, ran)
	}
	send(ui, row, tab, del)
	if !b.Focused() || ran != 1 {
		t.Errorf("after tab, the second is focused: %v, asked to be removed %d times", b.Focused(), ran)
	}

	own := NewTag("own")
	if _, used := own.HandleKey(del); used {
		t.Error("used a key without focus")
	}
	own.Focus()
	if cmd, used := own.HandleKey(del); !used || removed(run(cmd)) != 1 {
		t.Error("a program that routes keys can't remove it")
	}
	own.Blur()
	if own.Focused() {
		t.Error("still focused after Blur")
	}
}

func BenchmarkBadge(b *testing.B) {
	ui := bloom.New()
	for b.Loop() {
		ui.Render(24, 1, NewBadge("passing").Tone(style.Success))
	}
}

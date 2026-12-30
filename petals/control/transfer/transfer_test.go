// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package transfer

import (
	"slices"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection/list"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// tools are items without groups. The first is disabled.
func tools() list.Items {
	return list.Items{
		{Title: "trim", Disabled: true, Reason: "required"},
		{Title: "gofumpt", Detail: "Go"},
		{Title: "golines", Detail: "Go"},
		{Title: "prettier", Detail: "web"},
		{Title: "ruff", Detail: "Python"},
		{Title: "shfmt", Detail: "shell"},
	}
}

// groups are items in groups.
func groups() list.Items {
	return list.Items{
		list.Heading("Systems"),
		{Title: "C"},
		{Title: "Go"},
		list.Separator(),
		{Title: "Text"},
		list.Separator(),
		list.Heading("Web"),
		{Title: "CSS"},
		{Title: "HTML"},
	}
}

// keyMsgs are the keys the tests press that aren't plain letters.
var keyMsgs = map[string]tea.KeyPressMsg{
	"enter":       {Code: tea.KeyEnter},
	"esc":         {Code: tea.KeyEscape},
	"tab":         {Code: tea.KeyTab},
	"shift+tab":   {Code: tea.KeyTab, Mod: tea.ModShift},
	"space":       {Code: tea.KeySpace, Text: " "},
	"up":          {Code: tea.KeyUp},
	"down":        {Code: tea.KeyDown},
	"left":        {Code: tea.KeyLeft},
	"right":       {Code: tea.KeyRight},
	"shift+left":  {Code: tea.KeyLeft, Mod: tea.ModShift},
	"shift+right": {Code: tea.KeyRight, Mod: tea.ModShift},
	"alt+up":      {Code: tea.KeyUp, Mod: tea.ModAlt},
	"alt+down":    {Code: tea.KeyDown, Mod: tea.ModAlt},
}

func typed(k string) tea.KeyPressMsg {
	if msg, ok := keyMsgs[k]; ok {
		return msg
	}
	return tea.KeyPressMsg{Code: rune(k[0]), Text: k}
}

// rig draws a transfer list, presses keys, and keeps the changes it sends.
type rig struct {
	t    *testing.T
	ui   *bloom.Root
	m    *Model
	w, h int
	got  [][]string
}

func newRig(t *testing.T, m *Model, w, h int) *rig {
	t.Helper()
	r := &rig{t: t, ui: bloom.New(), m: m, w: w, h: h}
	r.draw()
	return r
}

func (r *rig) draw() string { return ansi.Strip(r.ui.Render(r.w, r.h, r.m)) }

// keys presses each of ks, and draws a frame after it, as a program does.
func (r *rig) keys(ks ...string) *rig {
	for _, k := range ks {
		cmd, _ := r.ui.Key(typed(k))
		r.run(cmd)
		r.draw()
	}
	return r
}

func (r *rig) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	switch msg := cmd().(type) {
	case tea.BatchMsg:
		for _, c := range msg {
			r.run(c)
		}
	case ChangeMsg:
		if msg.ID != r.m.ID() {
			r.t.Errorf("changed %v, want %v", msg.ID, r.m.ID())
		}
		r.got = append(r.got, msg.Value)
	}
}

// want checks the chosen items, and that the last change sent has them.
func (r *rig) want(changes int, keys ...string) {
	r.t.Helper()
	if v := r.m.Value(); !slices.Equal(v, keys) {
		r.t.Errorf("Value() = %q, want %q", v, keys)
	}
	if len(r.got) != changes {
		r.t.Fatalf("%d changes were sent, want %d", len(r.got), changes)
	}
	if changes > 0 && !slices.Equal(r.got[changes-1], keys) {
		r.t.Errorf("the last change has %q, want %q", r.got[changes-1], keys)
	}
}

// titles returns the titles a side shows, with "-" for a separator and "#"
// before a heading.
func titles(l *list.Model) string {
	var out []string
	for j := range l.Len() {
		it := l.Collection().Row(j).Item
		switch {
		case !it.Inert:
			out = append(out, it.Text)
		case it.Text == "":
			out = append(out, "-")
		default:
			out = append(out, "#"+it.Text)
		}
	}
	return strings.Join(out, " ")
}

func under(l *list.Model) string {
	_, k, _ := l.Cursor()
	return k
}

func depths() map[string]style.Scope {
	return map[string]style.Scope{
		"truecolor": style.New(style.Derive(style.Colors{
			Bg: lipgloss.Color("#1a1b26"), Fg: lipgloss.Color("#c0caf5"), Paint: true,
		}, style.DepthTrue)).Scope,
		"16":      style.Default().Scope,
		"nocolor": style.New(style.Derive(style.Colors{}, style.DepthNone)).Scope,
	}
}

func TestMove(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		value   []string
		keys    []string
		changes int
		want    []string
	}{
		"the item under the cursor": {nil, []string{"down", "right"}, 1, []string{"gofumpt"}},
		"with a letter":             {nil, []string{"down", "l"}, 1, []string{"gofumpt"}},
		"a disabled item stays":     {nil, []string{"right", "enter", "space", "right"}, 0, nil},
		"the marked items, in the order of the source": {
			nil, []string{"down", "down", "down", "space", "up", "up", "space", "right"}, 1, []string{"gofumpt", "prettier"},
		},
		"after those chosen before": {
			[]string{"ruff"}, []string{"down", "space", "right"}, 1, []string{"ruff", "gofumpt"},
		},
		"enter moves one, whatever is marked": {
			nil, []string{"down", "space", "down", "enter"}, 1, []string{"golines"},
		},
		"all but the disabled": {
			[]string{"shfmt"}, []string{"shift+right"}, 1, []string{"shfmt", "gofumpt", "golines", "prettier", "ruff"},
		},
		"all that the filter shows": {
			nil, []string{"/", "g", "o", "enter", "shift+right"}, 1, []string{"gofumpt", "golines"},
		},
		"nothing back from the available side": {
			[]string{"ruff"}, []string{"left"}, 0, []string{"ruff"},
		},
		"back from the chosen side": {
			[]string{"ruff", "shfmt"}, []string{"tab", "left"}, 1, []string{"shfmt"},
		},
		"the marked back, from the other side": {
			[]string{"ruff", "shfmt"}, []string{"tab", "space", "shift+tab", "left"}, 1, []string{"shfmt"},
		},
		"all back but the disabled": {
			[]string{"ruff", "trim", "shfmt"}, []string{"shift+left"}, 1, []string{"trim"},
		},
		"enter back": {
			[]string{"ruff", "shfmt"}, []string{"tab", "down", "enter"}, 1, []string{"ruff"},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := newRig(t, New(tools()).SetValue(tt.value), 80, 12)
			r.keys(tt.keys...).want(tt.changes, tt.want...)
		})
	}
}

func TestMoveLeavesCursorAndMarks(t *testing.T) {
	t.Parallel()

	r := newRig(t, New(tools()).SetValue([]string{"shfmt"}), 80, 12)
	r.keys("down", "space", "down", "space", "right")
	if a, c := under(r.m.Available()), under(r.m.Chosen()); a != "prettier" || c != "gofumpt" {
		t.Errorf("the cursors are on %q and %q, want on prettier and gofumpt", a, c)
	}
	for _, l := range []*list.Model{r.m.Available(), r.m.Chosen()} {
		if ks := l.Selected(); len(ks) > 0 {
			t.Errorf("%q are still marked", ks)
		}
	}
	// The keys still work on the available side.
	r.keys("enter").want(2, "shfmt", "gofumpt", "golines", "prettier")
}

func TestReorder(t *testing.T) {
	t.Parallel()

	r := newRig(t, New(tools()).SetValue([]string{"ruff", "shfmt", "golines"}), 80, 12)
	r.keys("alt+down").want(0, "ruff", "shfmt", "golines") // not on the available side
	r.keys("tab", "alt+down").want(1, "shfmt", "ruff", "golines")
	r.keys("alt+down").want(2, "shfmt", "golines", "ruff")
	r.keys("alt+down").want(2, "shfmt", "golines", "ruff")
	r.keys("alt+up", "alt+up").want(4, "ruff", "shfmt", "golines")

	r.m.SourceOrder(true)
	r.keys("alt+down")
	if v := r.m.Value(); len(r.got) != 4 || !slices.Equal(v, []string{"golines", "ruff", "shfmt"}) {
		t.Errorf("in the order of the source, Value() = %q after %d changes", v, len(r.got))
	}
	r.m.SourceOrder(false)
	if v := r.m.Value(); !slices.Equal(v, []string{"ruff", "shfmt", "golines"}) {
		t.Errorf("the order chosen is lost: %q", v)
	}
}

func TestGroups(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		value             []string
		bySource          bool
		available, chosen string
	}{
		"none":            {nil, true, "#Systems C Go - Text - #Web CSS HTML", ""},
		"an empty group":  {[]string{"Go", "C"}, true, "Text - #Web CSS HTML", "#Systems C Go"},
		"between groups":  {[]string{"Text"}, true, "#Systems C Go - #Web CSS HTML", "Text"},
		"the last group":  {[]string{"HTML", "CSS"}, true, "#Systems C Go - Text", "#Web CSS HTML"},
		"split groups":    {[]string{"HTML", "C"}, true, "#Systems Go - Text - #Web CSS", "#Systems C - #Web HTML"},
		"in order chosen": {[]string{"HTML", "C"}, false, "#Systems Go - Text - #Web CSS", "HTML C"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m := New(groups()).SourceOrder(tt.bySource).SetValue(tt.value)
			if got := titles(m.Available()); got != tt.available {
				t.Errorf("available: %s\nwant:      %s", got, tt.available)
			}
			if got := titles(m.Chosen()); got != tt.chosen {
				t.Errorf("chosen: %s\nwant:   %s", got, tt.chosen)
			}
		})
	}
}

func TestCounts(t *testing.T) {
	t.Parallel()

	r := newRig(t, New(groups()).SourceOrder(true).SetValue([]string{"Go"}), 80, 14)
	r.keys("space", "down", "space")
	top, _, _ := strings.Cut(r.draw(), "\n")
	if !strings.Contains(top, " 2/4 ") || !strings.Contains(top, " 0/1 ") {
		t.Errorf("the counts aren't 2/4 and 0/1, without headings: %q", top)
	}
}

func TestSetValue(t *testing.T) {
	t.Parallel()

	// The value can come before the items, and keys with no item wait for one.
	m := New(nil).SetValue([]string{"ruff", "gone", "ruff", "golines"})
	if v := m.Value(); len(v) > 0 {
		t.Errorf("without items, Value() = %q", v)
	}
	m.SetSource(tools())
	if v := m.Value(); !slices.Equal(v, []string{"ruff", "golines"}) {
		t.Errorf("Value() = %q, want ruff and golines", v)
	}
	// Once the user changes the value, the keys that weren't in it are gone.
	m.OnChange(func(ChangeMsg) tea.Cmd { return nil }).Add("shfmt", "trim", "nothing", "ruff")
	m.SetSource(append(tools(), list.Item{Title: "gone"}))
	if v := m.Value(); !slices.Equal(v, []string{"ruff", "golines", "shfmt"}) {
		t.Errorf("Value() = %q, want ruff, golines and shfmt", v)
	}
	m.Remove("golines", "gofumpt")
	if v := m.Value(); !slices.Equal(v, []string{"ruff", "shfmt"}) {
		t.Errorf("Value() = %q, want ruff and shfmt", v)
	}
	// The value returned is the program's to change.
	m.Value()[0] = "changed"
	if v := m.Value(); v[0] != "ruff" {
		t.Errorf("Value() = %q after the program changed its copy", v)
	}
}

func TestSides(t *testing.T) {
	t.Parallel()

	r := newRig(t, New(tools()).SetValue([]string{"ruff"}), 80, 12)
	tab := func(k string) bool {
		_, used := r.ui.Key(typed(k))
		r.draw()
		return used
	}
	if tab("shift+tab") {
		t.Error("shift+tab is used on the first side")
	}
	// Leaving a side applies the filter that is open there.
	r.keys("/", "g", "o")
	if !tab("tab") || r.m.Available().Filtering() || r.m.Available().Query() != "go" {
		t.Error("tab didn't apply the filter")
	}
	if r.m.Available().Focused() || !r.m.Chosen().Focused() {
		t.Error("tab didn't move the focus to the chosen side")
	}
	if tab("tab") {
		t.Error("tab is used on the last side")
	}
	if !tab("shift+tab") || !r.m.Available().Focused() {
		t.Error("shift+tab didn't go back")
	}
	// While typing, the keys that move items edit the filter.
	r.keys("/", "l", "left", "h")
	if q := r.m.Available().Query(); q != "gohl" {
		t.Errorf("the query is %q, want gohl", q)
	}
	r.want(0, "ruff")

	r.m.Blur()
	r.draw()
	if _, used := r.ui.Key(typed("right")); used || r.m.Available().Focused() {
		t.Error("it takes keys without the focus")
	}
	if _, used := r.m.HandleKey(typed("right"), nil); used {
		t.Error("HandleKey takes keys without the focus")
	}
}

func TestSharedFocus(t *testing.T) {
	t.Parallel()

	var f bloom.Focus
	ui := bloom.New(bloom.WithFocus(&f))
	first := New(tools()).SetID("first").SetValue([]string{"ruff"}).FocusFrom(&f)
	second := New(tools()).SetID("second").FocusFrom(&f)
	draw := func() { ui.Render(80, 24, bloom.Column(bloom.Fill(first), bloom.Fill(second))) }
	first.Focus()
	draw()
	at := func(want *Model, l *list.Model) {
		t.Helper()
		draw()
		if !want.Focused() || !l.Focused() {
			t.Errorf("the focus is on %v, or on its other side", f.Current())
		}
	}
	at(first, first.Available())
	for _, step := range []struct {
		m *Model
		l *list.Model
	}{{first, first.Chosen()}, {second, second.Available()}, {second, second.Chosen()}, {first, first.Available()}} {
		ui.Key(typed("tab"))
		at(step.m, step.l)
	}
	if second.Available().Focused() || second.Chosen().Focused() {
		t.Error("a list is focused in the one without the focus")
	}
}

func TestHandleKey(t *testing.T) {
	t.Parallel()

	keys, err := key.NewMap(map[string][]string{"transfer.add": {"a"}})
	if err != nil {
		t.Fatal(err)
	}
	m := New(tools()).OnChange(func(ChangeMsg) tea.Cmd { return nil }).Rebind(keys)
	for _, k := range []string{"down", "a", "right"} {
		m.HandleKey(typed(k), nil)
	}
	if v := m.Value(); !slices.Equal(v, []string{"gofumpt"}) {
		t.Errorf("Value() = %q, want only gofumpt", v)
	}
}

func TestLayout(t *testing.T) {
	t.Parallel()

	r := newRig(t, New(tools()), 80, 12)
	// where returns the top left of button a, and whether it's on screen.
	where := func(a action) (x, y int, ok bool) {
		rect, ok := r.ui.Frame().Rect(r.m.buttons[a].ID())
		return rect.Min.X, rect.Min.Y, ok
	}
	size := func(w, h int) { r.w, r.h = w, h; r.draw() }

	ax, ay, _ := where(add)
	bx, by, _ := where(addAll)
	if ax != bx || by != ay+1 {
		t.Errorf("side by side, the buttons are at %d,%d and %d,%d, want one under the other", ax, ay, bx, by)
	}
	size(40, 16)
	ax, ay, _ = where(add)
	bx, by, _ = where(addAll)
	if ay != by || bx <= ax {
		t.Errorf("stacked, the buttons are at %d,%d and %d,%d, want in a row", ax, ay, bx, by)
	}
	r.m.StackBelow(0)
	r.draw()
	if _, y, _ := where(addAll); y == ay {
		t.Error("StackBelow(0) didn't keep the lists side by side")
	}

	// With little height, the buttons for all go first.
	for h, all := range map[int]bool{5: true, 4: true, 3: false} {
		size(80, h)
		_, y, one := where(remove)
		_, _, shown := where(removeAll)
		if !one || y >= h || shown != all {
			t.Errorf("%d lines tall, < is on line %d, and << shows: %v", h, y, shown)
		}
	}
}

func TestSmall(t *testing.T) {
	t.Parallel()

	for w := range 24 {
		for h := range 8 {
			r := newRig(t, New(tools()), w+1, h+1)
			for i, line := range strings.Split(r.draw(), "\n") {
				if ansi.StringWidth(line) > w+1 || i > h {
					t.Fatalf("at %dx%d, line %d is out of bounds: %q", w+1, h+1, i, line)
				}
			}
		}
	}
}

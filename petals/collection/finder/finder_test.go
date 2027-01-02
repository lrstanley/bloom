// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package finder

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestTyping(t *testing.T) {
	t.Parallel()
	p := show(60, 12, New(paths()...))
	p.has(t, "Search", "README.md", " 9")
	p.typing("lyrst")
	if got, want := shown(p.m), []string{"layer/stack.go", "layer/stack_test.go", "internal/layers/restack.go"}; !slices.Equal(got, want) {
		t.Errorf("results = %q, want %q", got, want)
	}
	p.has(t, "3/9")
	p.press("down", "down", "down")
	if it, _ := p.m.Cursor(); it.Text != "internal/layers/restack.go" {
		t.Errorf("the cursor is on %q", it.Text)
	}
	p.typing("k") // the cursor goes back to the best
	if it, _ := p.m.Cursor(); it.Text != "layer/stack.go" {
		t.Errorf("after typing, the cursor is on %q", it.Text)
	}
	p.press("down", "space")
	if it, _ := p.m.Cursor(); it.Text != "layer/stack_test.go" {
		t.Errorf("a space at the end moved the cursor to %q", it.Text)
	}
	p.typing("zzz")
	p.has(t, "No matches", "0/9")
	p.press("enter")
	for _, msg := range p.got {
		if _, ok := msg.(PickMsg); ok {
			t.Error("it picked with no results")
		}
	}

	// Esc clears the query first.
	p.press("esc")
	if p.m.Query() != "" || p.m.Matches() != 9 {
		t.Errorf("query = %q with %d results", p.m.Query(), p.m.Matches())
	}
	p.press("esc")
	last[CancelMsg](t, p)
}

func TestPick(t *testing.T) {
	t.Parallel()
	p := show(60, 12, New(paths()...))
	p.press("down", "enter")
	if got := last[PickMsg](t, p); got.ID != p.m.ID() || !slices.Equal(texts(got.Items), []string{"go.mod"}) {
		t.Errorf("picked %v", got)
	}
	if got := last[MoveMsg](t, p); got.Item.Text != "go.mod" {
		t.Errorf("moved to %v", got)
	}
	p.press("tab") // there's nothing to mark
	if len(p.m.Marked()) != 0 {
		t.Error("it marks without Multiple")
	}
}

func TestMark(t *testing.T) {
	t.Parallel()
	p := show(60, 12, New(paths()...).Multiple(true))
	p.press("down", "tab")
	if it, _ := p.m.Cursor(); it.Text != "layer/stack.go" {
		t.Errorf("after a mark, the cursor is on %q", it.Text)
	}
	// Marks stay while the query changes, and are picked in the order they were made.
	p.typing("read")
	p.press("tab")
	if got, want := texts(last[MarkMsg](t, p).Items), []string{"go.mod", "README.md"}; !slices.Equal(got, want) {
		t.Errorf("marked %q, want %q", got, want)
	}
	p.has(t, "2 marked")
	p.press("enter")
	if got, want := texts(last[PickMsg](t, p).Items), []string{"go.mod", "README.md"}; !slices.Equal(got, want) {
		t.Errorf("picked %q, want %q", got, want)
	}
	p.press("tab", "esc")
	if got, want := texts(p.m.Marked()), []string{"go.mod"}; !slices.Equal(got, want) {
		t.Errorf("marked %q, want %q", got, want)
	}
	p.typing("stack")
	p.press("alt+m")
	if got := len(p.m.Marked()); got != 4 {
		t.Errorf("%d marked, want go.mod and the three results", got)
	}
	p.press("alt+m")
	if got, want := texts(p.m.Marked()), []string{"go.mod"}; !slices.Equal(got, want) {
		t.Errorf("marked %q, want %q", got, want)
	}

	p.m.SetMarked("nodes.go", "gone", "go.mod")
	if got, want := texts(p.m.Marked()), []string{"nodes.go", "go.mod"}; !slices.Equal(got, want) {
		t.Errorf("SetMarked marked %q, want %q", got, want)
	}
	p.m.SetItems(Item{Text: "nodes.go", Detail: "new"})
	if got := p.m.Marked(); len(got) != 1 || got[0].Detail != "new" {
		t.Errorf("after SetItems, %v are marked", got)
	}
}

func TestReverse(t *testing.T) {
	t.Parallel()
	p := show(40, 8, New(paths()[:4]...).Reverse(true).Multiple(true))
	want := []string{
		"", "", "",
		"    layer/stack_test.go          12 kB",
		"    layer/stack.go              8.8 kB",
		"    go.mod                      1.2 kB",
		"▎   README.md                   2.1 kB",
		"❯ Search                              4",
	}
	if got := p.rows(); !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	p.press("tab", "up") // a mark goes on to the next best
	if it, _ := p.m.Cursor(); it.Text != "layer/stack.go" {
		t.Errorf("the cursor is on %q", it.Text)
	}
	p.typing("st")
	if it, _ := p.m.Cursor(); it.Text != "layer/stack.go" {
		t.Errorf("the cursor is on %q, want the best", it.Text)
	}
}

// While items come, what the user is at stays where it is on the screen.
func TestStaysInPlace(t *testing.T) {
	t.Parallel()
	for _, reverse := range []bool{false, true} {
		m := New(many(200)...).Reverse(reverse)
		p := show(60, 12, m)
		p.typing("stack")
		for range 30 {
			p.press(map[bool]string{false: "down", true: "up"}[reverse])
		}
		p.press(map[bool]string{true: "down", false: "up"}[reverse])
		it, _ := m.Cursor()
		_, y := p.find(t, it.Text)
		for i := range 5 {
			m.fed(fedMsg{items: []Item{{Text: strings.Repeat("s", i) + "stack"}, {Text: "stack/" + strings.Repeat("z", i)}}})
			if _, now := p.find(t, it.Text); now != y {
				t.Fatalf("reverse = %v: %q went from line %d to %d", reverse, it.Text, y, now)
			}
		}
		if now, _ := m.Cursor(); now != it {
			t.Errorf("the cursor went to %q", now.Text)
		}
	}
}

func TestMouse(t *testing.T) {
	t.Parallel()
	p := show(60, 12, New(paths()...).Multiple(true))
	p.click(t, "layout.go", 2)
	if it, _ := p.m.Cursor(); it.Text != "layout.go" {
		t.Errorf("a click put the cursor on %q", it.Text)
	}
	p.click(t, "nodes.go", -2)
	p.click(t, "go.mod", -2)
	if got, want := texts(p.m.Marked()), []string{"nodes.go", "go.mod"}; !slices.Equal(got, want) {
		t.Errorf("marked %q, want %q", got, want)
	}
	p.click(t, "go.mod", -2) // as quick as a double click
	for _, msg := range p.got {
		if _, ok := msg.(PickMsg); ok {
			t.Error("clicks on a mark picked")
		}
	}
	if got, want := texts(p.m.Marked()), []string{"nodes.go"}; !slices.Equal(got, want) {
		t.Errorf("marked %q, want %q", got, want)
	}
	x, y := p.find(t, "docs/")
	p.mouse(tea.MouseMotionMsg{X: x, Y: y})
	p.has(t, "◇ docs/")

	p = show(60, 12, New(paths()...))
	p.click(t, "layout.go", 2)
	p.click(t, "layout.go", 2)
	if got := texts(last[PickMsg](t, p).Items); !slices.Equal(got, []string{"layout.go"}) {
		t.Errorf("a double click picked %q", got)
	}
	p.mouse(tea.MouseWheelMsg{X: 5, Y: 5, Button: tea.MouseWheelDown})
	if it, _ := p.m.Cursor(); it.Text == "layout.go" {
		t.Error("the wheel didn't move the cursor")
	}
}

func TestPreview(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var made []string
		m := New(paths()...).Preview(func(ctx context.Context, it Item) (Preview, error) {
			made = append(made, it.Text)
			return source(ctx, it)
		})
		p := show(90, 12, m)
		p.has(t, "Can't be previewed: the disk is gone")
		p.press("down")
		p.has(t, "line 1 of go.mod")
		p.press("shift+down", "shift+down")
		p.hasNot(t, "line 1 of go.mod")
		p.press("shift+up", "shift+up")
		p.has(t, "line 1 of go.mod")
		p.press("shift+down", "down")
		p.has(t, "line 1 of layer/stack.go") // from its start

		// None is made while it's hidden.
		n := len(made)
		p.press("ctrl+o", "down")
		p.hasNot(t, "line 1 of")
		if m.PreviewShown() || len(made) != n {
			t.Errorf("shown = %v, made %q", m.PreviewShown(), made[n:])
		}
		p.press("ctrl+o")
		p.has(t, "line 1 of layer/stack_test.go")
		m.ShowPreview(false)
		p.hasNot(t, "line 1 of")
		m.ShowPreview(true)
		p.has(t, "line 1 of")

		n = len(made)
		p.run(m.RefreshPreview())
		if len(made) != n+1 {
			t.Errorf("refreshing made %d", len(made)-n)
		}

		// There's no room for it, and then there is.
		p.w = 40
		p.hasNot(t, "line 1 of")
		p.w = 90
		p.typing("nodes")
		p.has(t, "line 1 of nodes.go")
		p.typing("zzz")
		p.hasNot(t, "line 1 of")
	})
}

// Going past items makes no previews of them.
func TestPreviewWaits(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var made []string
		m := New(paths()...).Preview(func(_ context.Context, it Item) (Preview, error) {
			made = append(made, it.Text)
			return Preview{Child: bloom.Text("the child of " + it.Text)}, nil
		})
		p := show(90, 12, m)
		p.has(t, "the child of README.md")
		cmds := []tea.Cmd{m.rows.Step(1), m.rows.Step(1), m.rows.Step(1)}
		p.has(t, "the child of README.md") // it stays until the next is there
		p.run(tea.Batch(cmds...))
		if want := []string{"README.md", "layer/stack_test.go"}; !slices.Equal(made, want) {
			t.Errorf("made %q, want %q", made, want)
		}
		// Back where it was, there's nothing to make.
		m.rows.Step(1)
		p.run(m.rows.Step(-1))
		if len(made) != 2 {
			t.Errorf("made %q", made)
		}
	})
}

func TestPreviewSlow(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		stopped := false
		m := New(Item{Text: "a"}, Item{Text: "b"}).Preview(func(ctx context.Context, _ Item) (Preview, error) {
			<-ctx.Done()
			stopped = true
			return Preview{}, ctx.Err()
		})
		p := show(90, 12, New())
		p.m = m
		cmd, _ := m.Update(nil, nil)
		go each(cmd, func(tea.Msg) {})
		synctest.Wait()
		m.Update(previewSlowMsg{m.id, m.pv.seq}, nil)
		p.has(t, "Reading…")
		m.rows.Step(1)
		synctest.Wait()
		if !stopped {
			t.Error("the preview wasn't stopped when the cursor moved on")
		}
		time.Sleep(time.Second) // for the timer to end
	})
}

func TestUnsafeText(t *testing.T) {
	t.Parallel()
	nasty := Item{Text: "a\x1b[31mred\nb", Detail: "\x1b]0;x\a"}
	p := show(60, 5, New(nasty, Item{}))
	p.has(t, "a␛[31mred␊b", "␛]0;x␇")
	p.typing("red")
	p.press("enter")
	if got := last[PickMsg](t, p).Items; len(got) != 1 || got[0] != nasty {
		t.Errorf("picked %q, want the item as it was given", got)
	}
}

func TestUnsafePreview(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		p := show(80, 8, New(Item{Text: "a"}).Preview(func(context.Context, Item) (Preview, error) {
			return Preview{Text: "\x1b[31mred\x1b[m x\u202egnp.exe\n\x1b]8;;https://bad.example\aok\x1b]8;;\a"}, nil
		}))
		p.run(p.m.follow())
		p.has(t, "red x<U+202E>gnp.exe", "␛]8;;https://bad.example␇ok")
		if screen := p.draw(); strings.ContainsRune(screen, '\u202e') || strings.Contains(screen, "\x1b]8") {
			t.Errorf("it's sent as it is: %q", screen)
		}
	})
}

func TestInline(t *testing.T) {
	t.Parallel()
	height := func(m *Model) int {
		return strings.Count(bloom.New().Render(60, 0, m), "\n") + 1
	}
	m := New(paths()...).Inline(4)
	if got := height(m); got != 5 {
		t.Errorf("%d lines, want the query and 4 rows", got)
	}
	m.SetQuery("lyrst")
	if got := height(m); got != 4 {
		t.Errorf("%d lines, want the query and 3 rows", got)
	}
	m.SetQuery("zzz")
	if got := height(m.Boxed(true).Title("Find")); got != 4 {
		t.Errorf("%d lines, want a box around the query and a line", got)
	}
	if got := height(New(paths()...).Title("Find").Footer(bloom.Text("keys"))); got != 12 {
		t.Errorf("%d lines, want all 9 rows and 3 around them", got)
	}
}

func TestRender(t *testing.T) {
	t.Parallel()
	m := New(paths()...)
	m.Render(func(r Row) bloom.Child {
		if m.items[r.Index].Text != r.Key {
			t.Errorf("index %d is for %q, not %q", r.Index, m.items[r.Index].Text, r.Key)
		}
		return bloom.Row(bloom.Fixed(3, bloom.Text("»")), bloom.Fill(m.Content(r)))
	})
	p := show(60, 12, m)
	p.typing("stack")
	p.has(t, "»  layer/stack.go", "8.8 kB")
}

// The program draws the parts its own way, and they still work.
func TestParts(t *testing.T) {
	t.Parallel()
	m := New(paths()...).Multiple(true)
	p := show(60, 12, m)
	p.view = bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child {
		p := m.Parts(ctx)
		if p.Scanning() != nil || p.Preview() != nil || !p.Focused {
			t.Errorf("parts: %+v", p)
		}
		return p.Box(lipgloss.NewStyle(), bloom.Column(bloom.Fixed(1, p.Query()), bloom.Fill(p.Rows(func(r Row) bloom.Child {
			mark := "off"
			if r.Marked {
				mark = "on "
			}
			return bloom.Row(bloom.Auto(bloom.Text(mark).On(r.MarkHandlers()...)), bloom.Fill(bloom.Text(" "+r.Item.Detail+" "+r.Text)))
		}))))
	})
	p.typing("stack")
	p.has(t, "off 8.8 kB layer/stack.go")
	p.click(t, "off", 0)
	p.has(t, "on  8.8 kB layer/stack.go")
	if got := m.Marked(); len(got) != 1 || got[0].Text != "layer/stack.go" {
		t.Errorf("marked %v", got)
	}
}

// Without a query of its own, the finder is driven by the program.
func TestDetached(t *testing.T) {
	t.Parallel()
	var picked []string
	m := New(Item{Text: "one", Data: 1}, Item{Text: "two", Data: 2}, Item{Text: "twofold", Data: 3}).Detached(true).PickOnClick(true).
		OnPick(func(msg PickMsg) tea.Cmd { picked = append(picked, fmt.Sprint(msg.Items[0].Data)); return nil })
	p := show(20, 3, m)
	p.typing("x")
	m.Update(tea.PasteMsg{Content: "x"}, nil)
	if m.Query() != "" {
		t.Errorf("it took %q", m.Query())
	}
	p.has(t, "one", "twofold")
	m.SetQuery("tw")
	m.Step(1)
	m.Pick()
	p.click(t, "two", 0)
	if got := strings.Join(picked, " "); got != "3 2" {
		t.Errorf("picked %s", got)
	}
}

func TestHandleKey(t *testing.T) {
	t.Parallel()
	m := New(paths()...)
	m.HandleKey(tea.KeyPressMsg{Code: 'g', Text: "g"}, nil)
	if m.Query() != "g" {
		t.Errorf("query = %q", m.Query())
	}
	cancelled := false
	m.OnCancel(func(CancelMsg) tea.Cmd { cancelled = true; return nil })
	m.HandleKey(tea.KeyPressMsg{Code: tea.KeyEscape}, nil)
	m.HandleKey(tea.KeyPressMsg{Code: tea.KeyEscape}, nil)
	if m.Query() != "" || !cancelled {
		t.Errorf("query = %q, cancelled = %v", m.Query(), cancelled)
	}
	m.Blur()
	if _, used := m.HandleKey(tea.KeyPressMsg{Code: 'g', Text: "g"}, nil); used || m.Focused() {
		t.Error("it takes keys without the focus")
	}
}

func TestClip(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		text string
		pos  []int
		w    int
		want string
		at   string // the letters at the positions returned
	}{
		{"layer/stack.go", []int{0, 6}, 20, "layer/stack.go", "ls"},
		{"layer/stack.go", nil, 8, "layer/s…", ""},
		{"layer/stack.go", []int{0, 1}, 8, "layer/s…", "la"},
		{"layer/stack.go", []int{0, 12, 13}, 8, "…tack.go", "go"},
		{"layer/stack.go", []int{6}, 8, "…r/stac…", "s"},
		{"abcdefgh", []int{0}, 6, "abcde…", "a"},
		{"界界界界界界", []int{15}, 7, "…界界界", "界"},
		{"layer", []int{4}, 1, "…", ""},
		{"layer", []int{4}, 0, "layer", "r"},
	} {
		got, pos := clip(tt.text, tt.pos, tt.w, ansi.GraphemeWidth)
		var at strings.Builder
		for _, p := range pos {
			r, _ := utf8.DecodeRuneInString(got[p:])
			at.WriteRune(r)
		}
		if got != tt.want || at.String() != tt.at {
			t.Errorf("clip(%q, %v, %d) = %q with %q, want %q with %q", tt.text, tt.pos, tt.w, got, at.String(), tt.want, tt.at)
		}
	}
}

// The query has no fill of its own, which would show as a box on a terminal whose
// background isn't the theme's.
func TestQueryNotFilled(t *testing.T) {
	t.Parallel()

	in := DefaultStyles(terminals()["truecolor"].theme.On(style.Surface)).Input
	for name, st := range map[string]lipgloss.Style{
		"field": in.Field, "focused": in.Focused, "invalid": in.Invalid,
		"invalid and focused": in.InvalidFocused, "disabled": in.Disabled,
	} {
		if bg := st.GetBackground(); style.HasColor(bg) {
			t.Errorf("the %s style has the background %v", name, bg)
		}
	}
}

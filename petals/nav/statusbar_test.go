// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package nav

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"getsteep.dev/steep/snapshot"
	"github.com/charmbracelet/x/ansi"
)

// sampleStatus returns a bar with a segment of every kind.
func sampleStatus() *StatusBar {
	click := func() tea.Cmd { return nil }
	return NewStatusBar().Left(
		Segment{Text: "NORMAL", Short: "N", Tone: style.Primary, Badge: true, Weight: 3},
		Segment{Text: "main", OnClick: click},
		Segment{Text: "nav/statusbar.go", Short: "statusbar.go", MinWidth: 6, Weight: 2},
	).Center(
		Segment{Child: bloom.Text("*"), Text: "2 tasks", Short: "2", Tone: style.Info, Weight: 1},
	).Right(
		Segment{Text: "3 changes", Tone: style.Warning},
		Segment{Text: "go"},
		Segment{Text: "142:8", Tone: style.Primary, Badge: true, Weight: 2},
	)
}

func TestStatusBarLooks(t *testing.T) {
	t.Parallel()

	for depth, sc := range depths() {
		for _, look := range StatusBarLooks() {
			t.Run(depth+"-"+look.String(), func(t *testing.T) {
				t.Parallel()
				st := StatusBarStylesFor(sc, look)
				rest, hover := sampleStatus().Styles(st), sampleStatus().Styles(st)
				hover.over = hover.id.Sub(int(left)).Sub(1)
				narrow := sampleStatus().Styles(st)
				r := bloom.New(bloom.WithTheme(sc.Theme()))
				snapshot.RequireEqual(t, r.Render(90, 3, bloom.Column(
					rest, hover, bloom.Row(bloom.Fixed(40, narrow)),
				)))
			})
		}
	}
}

// TestStatusBarGivesWay checks what a bar shows at each width as it gets
// narrower.
func TestStatusBarGivesWay(t *testing.T) {
	t.Parallel()

	b := sampleStatus()
	for _, tt := range []struct {
		w    int
		want string
	}{
		{90, " NORMAL  main │ nav/statusbar.go        * 2 tasks                   3 changes │ go  142:8"},
		{70, " NORMAL  main │ nav/statusbar.go  * 2 tasks     3 changes │ go  142:8"},
		// The path is cut first, as it has a MinWidth. Its short text takes
		// its place where that fits whole.
		{64, " NORMAL  main │ statusbar.go  * 2 tasks   3 changes │ go  142:8"},
		// Next, segments are shortened: the tasks, then the path, then the
		// mode, by weight.
		{58, " NORMAL  main │ nav/st…  * 2 tasks  3 changes │ go  142:8"},
		{52, " NORMAL  main │ nav/st…  * 2  3 changes │ go  142:8"},
		{50, " N  main │ statusbar…  * 2  3 changes │ go  142:8"},
		// Then they are left out. Of those with no weight, the right goes
		// before the left, from the middle of the bar out.
		{34, " N  main │ statu…  * 2  go  142:8"},
		{30, " N  main │ statu…  * 2  142:8"},
		{24, " N  status…  * 2  142:8"},
		// The tasks go next, then the position before the path, which has the
		// same weight.
		{20, " N  statusb…  142:8"},
		{14, " N  statusba…"},
		{8, " N"},
		{2, ""},
	} {
		got := screen(bloom.Render(tt.w, 1, b))
		if got != tt.want {
			t.Errorf("at %d:\n got %q\nwant %q", tt.w, got, tt.want)
		}
	}
}

// TestStatusBarFits checks that at any width, the bar is exactly as wide as
// it's given, in every look, and that a narrower bar never shows a segment
// that a wider one left out.
func TestStatusBarFits(t *testing.T) {
	t.Parallel()

	for _, look := range StatusBarLooks() {
		b := sampleStatus().Look(look)
		st := b.styles.Get()
		sc := style.Default().On(st.Layer)
		shown := 0
		for w := range 100 {
			items := st.fitSegments(b.place(&st, sc, w, ansi.GraphemeWidth), w, ansi.GraphemeWidth)
			if len(items) < shown {
				t.Fatalf("%v: %d segments at %d, and %d when narrower", look, len(items), w, shown)
			}
			shown = len(items)
			if w == 0 {
				continue
			}
			if need := st.least(items, ansi.GraphemeWidth); need > w && len(items) > 1 {
				t.Fatalf("%v: %d segments need %d cells of %d", look, len(items), need, w)
			}
			if got := ansi.StringWidth(bloom.Render(w, 1, b)); got != w {
				t.Fatalf("%v: %d cells wide at %d", look, got, w)
			}
		}
		if shown != 7 {
			t.Fatalf("%v: %d segments when wide, want all 7", look, shown)
		}
	}
}

func TestStatusBarNaturalSize(t *testing.T) {
	t.Parallel()

	b := NewStatusBar().Left(Segment{Text: "left"}).Center(Segment{Text: "mid"}).Right(Segment{Text: "right"})
	// Two cells of padding each. The space around the center doesn't count.
	if got, want := bloom.Measure(80, 5, b), (bloom.Size{W: 18, H: 1}); got != want {
		t.Fatalf("it measures %v, want %v", got, want)
	}
	if got, want := bloom.Measure(0, 0, b), (bloom.Size{W: 18, H: 1}); got != want {
		t.Fatalf("it measures %v without a width, want %v", got, want)
	}
	// Pills have a gap between two sections, but not beside a lone one.
	seg := []Segment{{Text: "abc"}}
	for _, tt := range []struct {
		left, center, right []Segment
		want                int
	}{
		{seg, nil, nil, 5},
		{nil, seg, nil, 5},
		{nil, nil, seg, 5},
		{seg, seg, nil, 11},
		{seg, nil, seg, 11},
		{nil, seg, seg, 11},
		{seg, seg, seg, 17},
	} {
		pills := NewStatusBar().Look(StatusPills).Left(tt.left...).Center(tt.center...).Right(tt.right...)
		if got := bloom.Measure(80, 5, pills).W; got != tt.want {
			t.Errorf("%d, %d and %d pills are %d wide, want %d", len(tt.left), len(tt.center), len(tt.right), got, tt.want)
		}
	}
}

func TestStatusBarCenter(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct{ left, right, want string }{
		{"", "", "         mid"},
		{"a", "b", " a       mid        b"},
		// It moves aside for a side that needs the room.
		{"a long left", "b", " a long left  mid   b"},
		{"a", "a long right", " a  mid  a long right"},
	} {
		b := NewStatusBar().Left(Segment{Text: tt.left}).Center(Segment{Text: "mid"}).Right(Segment{Text: tt.right})
		if got := screen(bloom.Render(22, 1, b)); got != tt.want {
			t.Errorf("with %q and %q:\n got %q\nwant %q", tt.left, tt.right, got, tt.want)
		}
	}
}

func TestStatusBarLeavesOutEmpty(t *testing.T) {
	t.Parallel()

	b := NewStatusBar().Left(
		Segment{Text: "a"},
		Segment{Text: "hidden", Hidden: true},
		Segment{},
		Segment{Child: bloom.Text("")},
		Segment{Text: "b\nc"},
	)
	if got, want := screen(bloom.Render(20, 1, b)), " a │ b c"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if got := screen(bloom.Render(20, 1, NewStatusBar())); got != "" {
		t.Fatalf("an empty bar draws %q", got)
	}
}

// TestStatusBarChildTheme checks that a segment's child is given the styles
// of the bar's layer, both to measure it and to draw it.
func TestStatusBarChildTheme(t *testing.T) {
	t.Parallel()

	child := bloom.LayoutFunc(func(ctx bloom.Context) bloom.Child { return bloom.Text(ctx.Theme().Layer().String()) })
	if got := screen(bloom.Render(20, 1, NewStatusBar().Left(Segment{Child: child}))); got != " surface" {
		t.Fatalf("got %q, want the surface layer", got)
	}
}

func TestStatusBarMouse(t *testing.T) {
	t.Parallel()

	var clicked []string
	record := func(s string) func() tea.Cmd {
		return func() tea.Cmd { clicked = append(clicked, s); return nil }
	}
	b := NewStatusBar()
	segments := func(branch bool) *StatusBar {
		return b.Left(
			Segment{Text: "NORMAL", Badge: true, OnClick: record("mode")},
			Segment{ID: "branch", Text: "main", OnClick: record("branch"), Hidden: !branch},
			Segment{Text: "main.go"},
		)
	}
	r := bloom.New(bloom.WithClickDelay(false))
	draw := func() string { return r.Render(30, 1, segments(true)) }
	rest := draw()
	if rect, ok := r.Frame().Rect("branch"); !ok || rect.Min.X != 8 || rect.Dx() != 6 {
		t.Fatalf("the branch is at %v, want 6 cells from 8", rect)
	}

	// The padding is part of the segment.
	for _, x := range []int{0, 13, 18} {
		for _, msg := range click(x, 0) {
			r.Update(msg)
			draw()
		}
	}
	if got := fmt.Sprint(clicked); got != "[mode branch]" {
		t.Fatalf("clicked %v, want the mode, then the branch", got)
	}

	// Only a segment that can be clicked is highlighted.
	move := func(x int) string { r.Update(tea.MouseMotionMsg{X: x}); return draw() }
	if move(18) != rest {
		t.Error("a segment that can't be clicked is highlighted")
	}
	if move(9) == rest {
		t.Error("the branch isn't highlighted")
	}
	if move(29) != rest {
		t.Error("the branch is still highlighted with the pointer elsewhere")
	}

	// A segment that goes while the pointer is over it leaves no highlight
	// on the one that comes back.
	move(9)
	r.Render(30, 1, segments(false))
	r.Update(tea.MouseMotionMsg{X: 29})
	if draw() != rest {
		t.Error("the branch is highlighted once it's back")
	}
}

// TestStatusBarHoverFollows checks that the highlight stays with the pointer
// when another clickable segment moves under it.
func TestStatusBarHoverFollows(t *testing.T) {
	t.Parallel()

	noop := func() tea.Cmd { return nil }
	b := NewStatusBar()
	r := bloom.New()
	draw := func(errors bool) string {
		return r.Render(30, 1, b.Left(
			Segment{Text: "errors", OnClick: noop, Hidden: !errors},
			Segment{Text: "branch", OnClick: noop},
		))
	}
	rest := draw(true)
	r.Update(tea.MouseMotionMsg{X: 2})
	if draw(true) == rest {
		t.Fatal("the first segment isn't highlighted")
	}
	draw(false)
	for _, x := range []int{3, 29} {
		r.Update(tea.MouseMotionMsg{X: x})
		draw(false)
	}
	if draw(true) != rest {
		t.Error("a segment is highlighted with the pointer elsewhere")
	}
}

// TestStatusBarChildHover checks that a segment with only a child is
// highlighted under the pointer at every color depth.
func TestStatusBarChildHover(t *testing.T) {
	t.Parallel()

	for depth, sc := range depths() {
		b := NewStatusBar().Left(Segment{Child: bloom.Text("*"), OnClick: func() tea.Cmd { return nil }})
		r := bloom.New(bloom.WithTheme(sc.Theme()))
		rest := r.Render(10, 1, b)
		r.Update(tea.MouseMotionMsg{X: 1})
		if r.Render(10, 1, b) == rest {
			t.Errorf("%s: it isn't highlighted", depth)
		}
	}
}

func TestStatusBarTips(t *testing.T) {
	t.Parallel()

	b := NewStatusBar().
		Left(Segment{Text: "NORMAL", Short: "N", Weight: 1}).
		Right(Segment{Text: "Ln 142", Short: "142", Tip: "Go to a line", Weight: 1})
	tips := func(w int) string {
		r := bloom.New(bloom.WithTooltips(bloom.Tooltips{Delay: -1}))
		var got []string
		for _, x := range []int{1, w - 2} {
			r.Render(w, 3, bloom.Column(b))
			r.Update(tea.MouseMotionMsg{X: x})
			r.Render(w, 3, bloom.Column(b))
			s, _ := r.Tooltip()
			got = append(got, s)
		}
		return strings.Join(got, "|")
	}
	if got, want := tips(30), "|Go to a line"; got != want {
		t.Errorf("wide: got %q, want %q", got, want)
	}
	// A segment that's shortened shows its whole text, unless it has a tip.
	if got, want := tips(9), "NORMAL|Go to a line"; got != want {
		t.Errorf("narrow: got %q, want %q", got, want)
	}
}

func BenchmarkStatusBar(b *testing.B) {
	bar := sampleStatus()
	r := bloom.New()
	for _, w := range []int{120, 40} {
		b.Run(strconv.Itoa(w), func(b *testing.B) {
			b.ReportAllocs()
			for i := range b.N {
				bar.segments[right][1].Text = [...]string{"go", "md"}[i%2]
				r.Render(w, 1, bar)
			}
		})
	}
}

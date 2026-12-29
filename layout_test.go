// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package bloom

import (
	"fmt"
	"image"
	"strconv"
	"strings"
	"testing"

	"bloomfx.dev/bloom/flex"
	"bloomfx.dev/bloom/fx"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"getsteep.dev/steep/snapshot"
	uv "github.com/charmbracelet/ultraviolet"

	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/canvas"
	"github.com/charmbracelet/x/ansi"
)

var rounded = lipgloss.NewStyle().Border(lipgloss.RoundedBorder())

func expectRect(t *testing.T, f *Frame, id ID, want image.Rectangle) {
	t.Helper()
	if got, ok := f.Rect(id); !ok || got != want {
		t.Fatalf("%s rect = %v, %v; want %v", id, got, ok, want)
	}
}

// trimLines trims the spaces at the end of each line of s.
func trimLines(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n")
}

// meteredLeaf counts how often it is measured.
type meteredLeaf struct{ n *int }

func (meteredLeaf) View() string { return "abcdefghij" }

func (l meteredLeaf) Measure(avail Size) Size {
	*l.n++
	return Size{W: min(10, avail.W), H: 1}
}

func nested(depth int, leaf Child) Child {
	c := leaf
	for d := range depth {
		if d%2 == 0 {
			c = Row(c, Text("x"))
		} else {
			c = Column(c, Text("x"))
		}
	}
	return c
}

func TestNestedMeasureIsLinear(t *testing.T) {
	t.Parallel()

	var n int
	Solve(200, 60, nested(16, View(meteredLeaf{n: &n})))
	if n > 200 {
		t.Fatalf("the leaf was measured %d times at depth 16", n)
	}
}

func TestGrid(t *testing.T) {
	t.Parallel()
	children := []Child{Text("a").ID("a"), Text("bb").ID("b"), Text("c").ID("c")}
	n := Grid(2, children...).Gap(1, 1)
	f := Solve(11, 7, n)
	expectRect(t, f, "a", image.Rect(0, 0, 5, 3))
	expectRect(t, f, "b", image.Rect(6, 0, 11, 3))
	expectRect(t, f, "c", image.Rect(0, 4, 5, 7))
	if got := Render(0, 0, n); got != "a  bb\n     \nc    " {
		t.Fatalf("natural: %q", got)
	}
	f = Solve(10, 2, Grid(2, Fixed(2, Text("a")).ID("fixed"), Fill(Text("b")).ID("fill")))
	expectRect(t, f, "fixed", image.Rect(0, 0, 2, 2))
	expectRect(t, f, "fill", image.Rect(5, 0, 10, 2))
	expectRect(t, Solve(4, 2, Grid(0, Text("a").ID("a"))), "a", image.Rect(0, 0, 4, 2))
	if got := Render(0, 0, Grid(2)); got != "" {
		t.Fatalf("empty: %q", got)
	}
	n = Grid(2, Text("a\nb"), Text("c"), Text("d\ne\nf")).Gap(0, 1)
	if got := Render(10, 0, Column(n, Text("end").ID("end"))); len(strings.Split(got, "\n")) != 7 {
		t.Fatalf("natural row heights: %q", got)
	}
}

func TestWrap(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name  string
		node  WrapNode
		width int
		want  string
	}{
		{"one line", Wrap(Text("aa"), Text("bbb")), 6, "aabbb"},
		{"wrap", Wrap(Text("aa"), Text("bbb")).Gap(1, 1), 5, "aa \n   \nbbb"},
		{"overwide", Wrap(Text("abcdefgh"), Text("bb")).Gap(1, 0), 4, "abcd\nbb  "},
		{"tall", Wrap(Text("a\nb"), Text("c"), Text("dd")).Gap(1, 1), 3, "a c\nb  \n   \ndd "},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := ansi.Strip(Render(tt.width, 0, tt.node)); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
	n := Wrap(Text("aaa").ID("a"), Text("bbb").ID("b")).Gap(1, 1)
	expectRect(t, Solve(5, 10, Column(Auto(n), Text("end").ID("end"))), "end", image.Rect(0, 3, 5, 4))
	if got := Render(0, 0, n); got != "aaa bbb" {
		t.Fatalf("natural width: %q", got)
	}
	if got := Render(0, 0, Wrap()); got != "" {
		t.Fatalf("empty: %q", got)
	}
}

func TestWrapMeasureCache(t *testing.T) {
	t.Parallel()
	var calls int
	children := make([]Child, 120)
	for i := range children {
		children[i] = View(meteredLeaf{n: &calls})
	}
	Solve(40, 60, Column(Auto(Wrap(children...).Gap(1, 1)), Text("footer")))
	if calls != len(children) {
		t.Fatalf("measured %d times for %d children", calls, len(children))
	}
}

func TestGridNaturalRows(t *testing.T) {
	t.Parallel()
	n := Grid(2, Text("a"), Text("b"), Text("c\nd\ne").ID("tall")).Gap(1, 1)
	expectRect(t, Solve(9, 0, n), "tall", image.Rect(0, 2, 4, 5))
}

func TestPresent(t *testing.T) {
	t.Parallel()
	p := anim.NewPresence()
	for _, vertical := range []bool{false, true} {
		children := []Child{Text("a").ID("a"), Fill(Present(p, Text("hidden").ID("hidden"))).ID("slot"), Text("b").ID("b")}
		n := Row(children...).Gap(2)
		if vertical {
			n = Column(children...).Gap(2)
		}
		f := Solve(10, 10, n)
		if _, ok := f.Rect("hidden"); ok {
			t.Fatal("hidden presence has an entry")
		}
		if _, ok := f.Rect("slot"); ok {
			t.Fatal("hidden slot has an entry")
		}
		want := image.Rect(3, 0, 4, 10)
		if vertical {
			want = image.Rect(0, 3, 10, 4)
		}
		expectRect(t, f, "b", want)
	}
	if got := Render(0, 0, Present(p, Text("hidden"))); got != "" {
		t.Fatalf("absent root: %q", got)
	}
	p.Show()
	f := Solve(10, 1, Row(Present(p, Text("shown").ID("shown")), Text("b").ID("b")).Gap(1))
	expectRect(t, f, "b", image.Rect(6, 0, 7, 1))
	expectRect(t, f, "shown", image.Rect(0, 0, 5, 1))
}

func BenchmarkWrapFrame(b *testing.B) {
	children := make([]Child, 120)
	for i := range children {
		children[i] = Text("service running").Style(benchItem)
	}
	tree := Wrap(children...).Gap(1, 1)
	r := New()
	b.ReportAllocs()
	for b.Loop() {
		r.ViewSize(benchW, benchH, tree)
	}
}

func BenchmarkGridFrame(b *testing.B) {
	children := make([]Child, 40)
	for i := range children {
		children[i] = Box(benchBorder, Text("service\n100 req/s"))
	}
	tree := Grid(5, children...).Gap(1, 1)
	r := New()
	b.ReportAllocs()
	for b.Loop() {
		r.ViewSize(benchW, benchH, tree)
	}
}

func TestBoxTooSmallForItsFrame(t *testing.T) {
	t.Parallel()

	box := Box(lipgloss.NewStyle().Border(lipgloss.RoundedBorder()), Text("x"))
	if got := Render(4, 3, Row(Fixed(1, box), Text("y"))); strings.ContainsAny(got, "╭│╰") {
		t.Fatalf("a box one cell wide drew part of its border:\n%s", got)
	}
	if got := Render(4, 3, Row(Fixed(2, box))); !strings.Contains(got, "╭╮") {
		t.Fatalf("a box just big enough for its border was not drawn:\n%s", got)
	}
}

// A frame with nothing inside it, such as that of a section that's folded, has its
// bottom. Lip Gloss gives even empty text a row.
func TestBoxWithNothingInside(t *testing.T) {
	t.Parallel()

	line := lipgloss.NewStyle().Border(lipgloss.RoundedBorder())
	pattern := line.BorderStyle(lipgloss.Border{Top: "-=", Bottom: "-=", Left: "|", Right: "|", TopLeft: "+", TopRight: "+", BottomLeft: "+", BottomRight: "+"})
	for name, tt := range map[string]struct {
		style lipgloss.Style
		want  string
	}{
		"border":    {line, "╭────╮\n╰────╯\nx     "},
		"padding":   {line.Padding(1, 0), "╭────╮\n│    │\n│    │\n╰────╯\nx     "},
		"margin":    {line.Margin(1, 0), "      \n╭────╮\n╰────╯\n      \nx     "},
		"no bottom": {line.BorderTop(true).BorderLeft(true).BorderRight(true).BorderBottom(false), "╭────╮\nx     "},
		"pattern":   {pattern, "+-=-=+\n+-=-=+\nx     "},
	} {
		for _, c := range []Child{nil, Column(), Column(Fixed(0, Text("y")))} {
			tree := Column(Box(tt.style, c), Text("x"))
			if got := ansi.Strip(Render(6, strings.Count(tt.want, "\n")+1, tree)); got != tt.want {
				t.Errorf("%s: got:\n%s\nwant:\n%s", name, got, tt.want)
			}
		}
	}
	// The same in the box's hover style, which is drawn another way.
	ui := New()
	tree := Column(Box(line, nil).HoverStyle(line.BorderForeground(lipgloss.Color("1"))), Text("x"))
	ui.Render(6, 3, tree)
	ui.Update(tea.MouseMotionMsg{X: 1, Y: 0})
	if got := ansi.Strip(ui.Render(6, 3, tree)); got != "╭────╮\n╰────╯\nx     " {
		t.Errorf("hovered: got:\n%s", got)
	}
}

func TestEmptySlotTakesNoGap(t *testing.T) {
	t.Parallel()
	for _, n := range []Child{Fixed(0, Text("x")), Auto(Text(""))} {
		f := Solve(10, 1, Row(n, Text("b").ID("b"), n, Text("c").ID("c"), n).Gap(2))
		expectRect(t, f, "b", image.Rect(0, 0, 1, 1))
		expectRect(t, f, "c", image.Rect(3, 0, 4, 1))
		if got := Render(0, 0, Row(n, Text("b"), n, Text("c")).Gap(2)); got != "b  c" {
			t.Fatalf("natural size: %q", got)
		}
	}
	// A growing slot with no content still takes its gap. Measuring must
	// leave room for the gap, so that the text does not wrap.
	if got := Render(0, 0, Row(Text("a b"), Space()).Gap(1)); got != "a b " {
		t.Fatalf("natural size with Space: %q", got)
	}
}

// TestColumnCutsOffTheEnd checks that a column too short for its children
// keeps the first at their natural size and cuts off the last. It must not
// shrink every child and lose rows from the middle. Fixed and growing
// children keep their sizes, and collapsible ones are dropped first.
func TestColumnCutsOffTheEnd(t *testing.T) {
	t.Parallel()

	texts := func(format string, n int) []Child {
		var kids []Child
		for i := 1; i <= n; i++ {
			kids = append(kids, Text(fmt.Sprintf(format, i)))
		}
		return kids
	}
	fields := []string{
		"Type", "Latest version", "Min encryption", "Min decryption", "Min available",
		"Auto-rotate", "Exportable", "Derived", "Deletion allowed",
	}
	var fieldRows []Child
	for _, f := range fields {
		fieldRows = append(fieldRows, Text(fmt.Sprintf("%-18s value", f)))
	}
	for _, tt := range []struct {
		name string
		w, h int
		tree Child
		want []string
	}{
		{"rows", 20, 6, Column(texts("row %d", 20)...), []string{"row 1", "row 2", "row 3", "row 4", "row 5", "row 6"}},
		// A row that is cut off takes no gap, so the rows before it keep
		// that space.
		{"rows with gaps", 20, 6, Column(texts("row %d", 20)...).Gap(1), []string{"row 1", "", "row 2", "", "row 3", ""}},
		{
			"a details panel", 34, 8,
			Column(Text("key orders"), Fixed(1, nil), Fill(Column(fieldRows...)), Text("o rotate  T trim  D delete")),
			[]string{
				"key orders", "",
				"Type               value", "Latest version     value", "Min encryption     value",
				"Min decryption     value", "Min available      value",
				"o rotate  T trim  D delete",
			},
		},
		{
			"fixed and growing children kept", 10, 6,
			Column(append(append([]Child{Fixed(1, Text("header"))}, texts("row %d", 10)...), Space(), Fixed(1, Text("footer")))...),
			[]string{"header", "row 1", "row 2", "row 3", "row 4", "footer"},
		},
		{"down to a minimum", 10, 4, Column(Text("a"), Text("b"), Auto(Column(texts("c%d", 3)...)).Min(2)), []string{"a", "b", "c1", "c2"}},
		{
			"nested", 10, 6,
			Column(Column(texts("a%d", 4)...), Column(texts("b%d", 4)...)),
			[]string{"a1", "a2", "a3", "a4", "b1", "b2"},
		},
		{
			"collapsible dropped first", 10, 6,
			Column(append(append([]Child{Fixed(2, Text("banner")).Collapsible(1)}, texts("row %d", 10)...), Fixed(1, Text("footer")))...),
			[]string{"row 1", "row 2", "row 3", "row 4", "row 5", "footer"},
		},
		{
			"a form, then hints", 20, 4,
			Column(Fill(Column(texts("field %d", 5)...)), Text("tab next  esc quit")),
			[]string{"field 1", "field 2", "field 3", "tab next  esc quit"},
		},
		{
			"a grid's rows", 20, 4, Grid(2, texts("cell %d", 20)...),
			[]string{"cell 1    cell 2", "cell 3    cell 4", "cell 5    cell 6", "cell 7    cell 8"},
		},
		{
			"wrapped text cut short", 10, 3,
			Column(Text("one two three four"), Text("last")),
			[]string{"one two", "three four", "last"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got, want := trimLines(Render(tt.w, tt.h, tt.tree)), strings.Join(tt.want, "\n"); got != want {
				t.Fatalf("drawn:\n%s\nwant:\n%s", got, want)
			}
		})
	}

	// Laying out the same tree at the same size gives the same rectangles.
	tree := func() Child {
		kids := texts("row %d", 20)
		for i, k := range kids {
			kids[i] = Auto(k).ID(ID(fmt.Sprintf("r%d", i+1)))
		}
		return Column(kids...)
	}
	a, b := Solve(20, 6, tree()), Solve(20, 6, tree())
	for i := 1; i <= 20; i++ {
		id := ID(fmt.Sprintf("r%d", i))
		ra, oka := a.Rect(id)
		rb, okb := b.Rect(id)
		if ra != rb || oka != okb {
			t.Fatalf("%s: %v, %v then %v, %v", id, ra, oka, rb, okb)
		}
		if want := (i <= 6); oka && !ra.Empty() != want {
			t.Fatalf("%s at %v, shown %v, want %v", id, ra, !ra.Empty(), want)
		}
	}
}

// TestRowKeepsACellEach checks that a row too narrow for its children
// shrinks them in proportion, and keeps one cell of each for as long as they
// all fit. When they do not, it must cut off the last children and none from
// the middle.
func TestRowKeepsACellEach(t *testing.T) {
	t.Parallel()

	var cells []Child
	for c := 'a'; c <= 't'; c++ {
		cells = append(cells, Text(string(c)))
	}
	long := func(c string) TextNode { return Text(strings.Repeat(c, 40)).Truncate() }
	for _, tt := range []struct {
		name string
		w    int
		tree Child
		want string
	}{
		{"one cell each, too many", 6, Row(cells...), "abcdef"},
		{"too many, with gaps", 11, Row(cells...).Gap(1), "a b c d e f"},
		{"pieces cut short", 20, Row(long("x"), Text(" | "), long("y")), "xxxxxxxxx… yyyyyyyy…"},
		{"a cell each", 12, Row(Text("name").Truncate(), Text(" · "), Text("status").Truncate(), Text(" · "), Text("a long description").Truncate()), "n… st… a lo…"},
		{"a one cell separator", 21, Row(long("x"), Text("|"), long("y")), "xxxxxxxxx…|yyyyyyyyy…"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := ansi.Strip(Render(tt.w, 1, tt.tree)); got != tt.want {
				t.Fatalf("drawn %q, want %q", got, tt.want)
			}
		})
	}
}

// TestFillNaturalSize checks a row of growing children drawn at its natural
// size. The children share space by weight, not by size, but each must get
// at least its natural size.
func TestFillNaturalSize(t *testing.T) {
	t.Parallel()
	row := Row(
		Fill(Text("ab")).ID("a"),
		Fill(Text("abcdef")).ID("b"),
		Grow(2, Text("abcd")).ID("c"),
	).Gap(1)
	// 22 cells, plus the gaps, is the smallest width in which b gets its 6.
	f := Solve(0, 0, row)
	expectRect(t, f, "a", image.Rect(0, 0, 5, 1))
	expectRect(t, f, "b", image.Rect(6, 0, 12, 1))
	expectRect(t, f, "c", image.Rect(13, 0, 24, 1))

	// A child held to its Min or Max leaves the rest of the space to the
	// others. The row therefore needs only the sum of the children's sizes.
	for want, row := range map[int]Child{
		11: Row(Fill(Text("x")).Max(1), Fill(Text("abcdefghij"))),
		30: Row(Fill(Text("x")).Min(20), Fill(Text("abcdefghij"))),
	} {
		r, _ := Solve(0, 0, Column(row, Text("end").ID("end"))).Rect("end")
		if r.Dx() != want || r.Min.Y != 1 {
			t.Fatalf("row of %d cells measured %v", want, r)
		}
	}

	// A column measures the row's height at the row's width. The row is as
	// tall when stretched across the column as at its natural size.
	for _, w := range []int{0, 40} {
		if r, _ := Solve(w, 0, Column(row, Text("end").ID("end"))).Rect("end"); r.Min.Y != 1 {
			t.Fatalf("at width %d, the row is %d lines tall; want 1", w, r.Min.Y)
		}
	}
}

func TestGridRowHeights(t *testing.T) {
	t.Parallel()
	grid := Grid(1, Text("a").ID("a"), Text("b\nc\nd").ID("b"))
	// Extra height is added to each row's own height, so no row loses
	// content that it had at its natural height.
	for h, want := range map[int][2]image.Rectangle{
		4: {image.Rect(0, 0, 1, 1), image.Rect(0, 1, 1, 4)},
		6: {image.Rect(0, 0, 1, 2), image.Rect(0, 2, 1, 6)},
		7: {image.Rect(0, 0, 1, 2), image.Rect(0, 2, 1, 7)},
		// When there is too little height, the last row gives it up first.
		2: {image.Rect(0, 0, 1, 1), image.Rect(0, 1, 1, 2)},
	} {
		f := Solve(1, h, grid)
		expectRect(t, f, "a", want[0])
		expectRect(t, f, "b", want[1])
	}
	if got := Render(1, 5, grid); !strings.Contains(got, "d") {
		t.Fatalf("height 5 lost a line:\n%s", got)
	}
}

func TestBoxEdges(t *testing.T) {
	t.Parallel()

	box := Box(rounded, Text("body").ID("body")).
		Edge(Top, Start, Text("title").ID("title")).
		Edge(Top, End, Text("1/9").ID("count")).
		Edge(Top, End, Text("!").ID("flag")).
		Edge(Bottom, Center, Text("help").ID("help")).
		Edge(Right, Stretch, Text("x\nx\nx").ID("bar"))
	f := Solve(20, 5, box)
	expectRect(t, f, "body", image.Rect(1, 1, 19, 4))
	expectRect(t, f, "title", image.Rect(2, 0, 7, 1))
	expectRect(t, f, "count", image.Rect(15, 0, 18, 1))
	expectRect(t, f, "flag", image.Rect(13, 0, 14, 1))
	expectRect(t, f, "help", image.Rect(8, 4, 12, 1+4))
	expectRect(t, f, "bar", image.Rect(19, 1, 20, 4))

	want := strings.Join([]string{
		"╭─title──────!─1/9─╮",
		"│body              x",
		"│                  x",
		"│                  x",
		"╰───────help───────╯",
	}, "\n")
	if got := ansi.Strip(Render(20, 5, box)); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestBoxEdgesShareWhatIsLeft(t *testing.T) {
	t.Parallel()

	// The children at the ends are placed first, and get what they want
	// while there is room. The middle gets what is left, and is centered as
	// far as the ends allow.
	box := Box(rounded, nil).
		Edge(Top, Center, Text("mid").ID("mid")).
		Edge(Top, Start, Text("abcdef").ID("a")).
		Edge(Top, End, Text("xyz").ID("z"))
	f := Solve(14, 3, box)
	expectRect(t, f, "a", image.Rect(2, 0, 8, 1))
	expectRect(t, f, "z", image.Rect(9, 0, 12, 1))
	if _, ok := f.Rect("mid"); ok {
		t.Fatal("a middle child with no room left was shown")
	}

	f = Solve(20, 3, box)
	expectRect(t, f, "mid", image.Rect(9, 0, 12, 1))

	// A child is clipped to the room there is, and not drawn over the
	// corner.
	if got := ansi.Strip(Render(8, 3, Box(rounded, nil).Edge(Top, Start, Text("abcdefgh")))); !strings.HasPrefix(got, "╭─abcd─╮") {
		t.Fatalf("got:\n%s", got)
	}
}

func TestBoxEdgesNeedABorder(t *testing.T) {
	t.Parallel()

	noTop := lipgloss.NewStyle().Border(lipgloss.RoundedBorder(), false, true, true, true)
	f := Solve(10, 3, Box(noTop, Text("x")).Edge(Top, Start, Text("t").ID("t")))
	if _, ok := f.Rect("t"); ok {
		t.Fatal("a child on a side with no border was shown")
	}

	// A box too small for its frame shows nothing on its edges either.
	box := Box(rounded, Text("x")).Edge(Top, Start, Text("t").ID("t"))
	if got := Render(4, 3, Row(Fixed(1, box))); strings.Contains(got, "t") {
		t.Fatalf("a cramped box showed its edge:\n%s", got)
	}

	// Margins are outside the border.
	margins := rounded.Margin(1, 2)
	f = Solve(12, 6, Box(margins, Text("x")).Edge(Top, Start, Text("t").ID("t")).Edge(Left, Start, Text("l").ID("l")))
	expectRect(t, f, "t", image.Rect(4, 1, 5, 2))
	expectRect(t, f, "l", image.Rect(2, 2, 3, 3))
}

func TestBoxEdgeTextRunsDownTheSides(t *testing.T) {
	t.Parallel()

	box := Box(rounded, Text("")).
		Edge(Left, Start, Text("AB").Truncate()).
		Edge(Right, End, Text("\x1b[31m✕\x1b[m"))
	got := Render(4, 4, box)
	c := canvas.Parse(got, ansi.GraphemeWidth)
	if a, b := c.CellAt(0, 1).Content, c.CellAt(0, 2).Content; a != "A" || b != "B" {
		t.Fatalf("left edge shows %q, %q:\n%s", a, b, ansi.Strip(got))
	}
	if x := c.CellAt(3, 2); x.Content != "✕" || x.Style.Fg == nil {
		t.Fatalf("right edge shows %+v:\n%s", x, ansi.Strip(got))
	}
}

func TestBoxEdgeAt(t *testing.T) {
	t.Parallel()

	// Junctions go at exact cells, counted from either end, and may be on a
	// corner. A title placed with Edge beside them keeps its own place.
	box := Box(rounded, Text("")).
		EdgeAt(Top, 4, Text("┬")).
		EdgeAt(Top, -3, Text("┬").ID("back")).
		EdgeAt(Left, 0, Text("├")).
		Edge(Top, Start, Text("ab").ID("title")).
		EdgeAt(Bottom, 20, Text("x").ID("outside")).
		EdgeAt(Bottom, 8, Text("long")). // clipped to the side, corner and all
		EdgeAt(Right, -1, Text("┤"))     // then drawn over the corner
	want := strings.Join([]string{
		"├─ab┬───┬─╮",
		"│         │",
		"╰───────lo┤",
	}, "\n")
	if got := ansi.Strip(Render(11, 3, box)); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	f := Solve(11, 3, box)
	expectRect(t, f, "back", image.Rect(8, 0, 9, 1))
	expectRect(t, f, "title", image.Rect(2, 0, 4, 1))
	if _, ok := f.Rect("outside"); ok {
		t.Fatal("a child past the end of the side was shown")
	}

	// Children are drawn in the order given, so the title covers the
	// junction under it.
	box = Box(rounded, Text("")).EdgeAt(Top, 2, Text("┬")).Edge(Top, Start, Text("ab"))
	if got := ansi.Strip(Render(8, 3, box)); !strings.HasPrefix(got, "╭─ab───╮") {
		t.Fatalf("got:\n%s", got)
	}

	// A side without a border shows nothing.
	noTop := lipgloss.NewStyle().Border(lipgloss.RoundedBorder(), false, true, true, true)
	f = Solve(10, 3, Box(noTop, Text("x")).EdgeAt(Top, 2, Text("t").ID("t")).EdgeAt(Left, 0, Text("l").ID("l")))
	if _, ok := f.Rect("t"); ok {
		t.Fatal("a child on a side with no border was shown")
	}
	expectRect(t, f, "l", image.Rect(0, 0, 1, 1))
}

func TestCenteredIgnoresSlotSizing(t *testing.T) {
	t.Parallel()

	// A slot's sizing applies in a row or column, but not in Centered, which
	// places its child at its natural size.
	for _, c := range []Child{
		Centered(Fill(Text("x").ID("x"))),
		Centered(Fixed(0, Text("x").ID("x"))),
		Centered(Auto(Text("x").ID("x")).Align(Stretch)),
	} {
		expectRect(t, Solve(9, 5, c), "x", image.Rect(4, 2, 5, 3))
	}
}

// sided is a menu that reads its side from the Context. It draws an arrow
// toward the node its layer is against, and is taller below the node than
// above it.
type sided struct{}

func (sided) Layout(ctx Context) Child {
	side, ok := ctx.Side()
	if !ok {
		return Text("none").ID("arrow")
	}
	if side == Top {
		return Column(Text("item"), Text("item"), Text("vvvv").ID("arrow"))
	}
	return Column(Text("^^^^").ID("arrow"), Text("item"), Text("item"), Text("item"))
}

// pointerLayout implements Child only on its pointer.
type pointerLayout struct{}

func (*pointerLayout) Layout(Context) Child { return Text("laid out") }

// selfView is a component whose Layout returns a View of itself.
type selfView string

func (v selfView) Layout(Context) Child { return View(v) }
func (v selfView) View() string         { return string(v) }

// both is a component with a Layout, and with a View for use as a string.
type both struct{}

func (both) Layout(Context) Child { return Text("laid out") }
func (both) View() string         { return "viewed" }

func TestComponent(t *testing.T) {
	t.Parallel()

	if got := ansi.Strip(Render(0, 0, &pointerLayout{})); got != "laid out" {
		t.Fatalf("as a pointer: got %q, want %q", got, "laid out")
	}
	if got := ansi.Strip(Render(0, 0, both{})); got != "laid out" {
		t.Fatalf("placed directly: got %q, want %q", got, "laid out")
	}
	if got := ansi.Strip(Render(0, 0, View(both{}))); got != "viewed" {
		t.Fatalf("given to View: got %q, want %q", got, "viewed")
	}
	if got := ansi.Strip(Render(0, 0, selfView("self"))); got != "self" {
		t.Fatalf("laid out as a View of itself: got %q, want %q", got, "self")
	}
}

func TestLayoutFunc(t *testing.T) {
	t.Parallel()

	responsive := LayoutFunc(func(ctx Context) Child {
		if ctx.Width() >= 5 {
			return Row(Text("abc"), Text("de"))
		}
		return Column(Text("abc"), Text("de"))
	})
	if got := ansi.Strip(Render(5, 0, responsive)); got != "abcde" {
		t.Fatalf("wide: got %q", got)
	}
	if got := ansi.Strip(Render(4, 0, responsive)); got != "abc\nde " {
		t.Fatalf("narrow: got %q", got)
	}
	var none LayoutFunc
	f := Solve(10, 2, Row(Fixed(3, none), Fill(Text("x")).ID("x")))
	expectRect(t, f, "x", image.Rect(3, 0, 10, 2))
	f = Solve(10, 2, Row(Auto(none), Fill(Text("x")).ID("x")))
	expectRect(t, f, "x", image.Rect(0, 0, 10, 2))
}

// counted counts how often it is laid out, and reads the sizes set in reads.
type counted struct {
	n     *int
	reads uint32
	inner Child
}

func (c counted) Layout(ctx Context) Child {
	*c.n++
	label := "leaf"
	if c.reads&readW != 0 {
		label = fmt.Sprintf("w%d", min(ctx.Width(), 99))
	}
	if c.reads&readH != 0 {
		label += fmt.Sprintf("h%d", min(ctx.Height(), 99))
	}
	if c.inner == nil {
		return Text(label)
	}
	return Box(rounded, Column(Auto(c.inner), Text(label)))
}

// chain returns nested components, one for each of counts, outermost first.
// Each counts its layouts in counts, and reads the sizes set in reads.
func chain(counts []int, reads uint32) Child {
	var c Child
	for d := len(counts) - 1; d >= 0; d-- {
		c = counted{n: &counts[d], reads: reads, inner: c}
	}
	return c
}

func TestLayoutReusedForSizesNotRead(t *testing.T) {
	t.Parallel()

	tree := func(c Child) Child { return Row(Auto(c), Fill(Text("x")), Centered(Auto(c))) }
	counts := make([]int, 5)
	Render(80, 24, tree(chain(counts, 0)))
	for _, n := range counts {
		// The component is placed twice, and laid out once in each place.
		if n != 2 {
			t.Fatalf("reading no size: laid out %v times, outermost first", counts)
		}
	}

	// A component that reads only its width is not laid out again when it is
	// measured at a different height.
	counts = make([]int, 3)
	Render(80, 24, Column(Auto(chain(counts, readW)), Fill(Text("x"))))
	for _, n := range counts {
		if n != 1 {
			t.Fatalf("reading the width in a column: laid out %v times, outermost first", counts)
		}
	}

	// A component that reads its size is laid out for each size it is given,
	// and must draw the same result every time.
	counts = make([]int, 3)
	got := Render(80, 24, tree(chain(counts, readW|readH)))
	if counts[0] < 2 || counts[len(counts)-1] <= counts[0] {
		t.Fatalf("reading both sizes: laid out %v times, outermost first", counts)
	}
	want := Render(80, 24, tree(chain(make([]int, 3), readW|readH)))
	if got != want {
		t.Fatalf("not the same twice:\n%s\n%s", got, want)
	}
}

// viewCount counts how often its View is called.
type viewCount struct{ n *int }

func (v viewCount) View() string { *v.n++; return "view" }

func TestViewCalledOnceAFrame(t *testing.T) {
	t.Parallel()

	var n int
	r := New()
	r.Render(20, 5, Row(Auto(Box(rounded, View(viewCount{n: &n}))), Fill(Text("x"))))
	if n != 1 {
		t.Fatalf("View called %d times in a frame", n)
	}
	n = 0
	r.Render(20, 5, Row(Fixed(0, View(viewCount{n: &n})).Collapsible(1), Fill(Text("x"))))
	if n > 1 {
		t.Fatalf("View called %d times in a frame for a collapsed slot", n)
	}
}

func TestContextSide(t *testing.T) {
	t.Parallel()

	tree := func(row int) Child {
		return Overlay(
			Column(Fixed(row, nil), Text("field").ID("field")),
			Layer(sided{}).ID("menu").AnchorTo("field", Bottom),
		)
	}

	// There is room below the field.
	r := New()
	r.Render(10, 10, tree(2))
	f := r.Frame()
	expectRect(t, f, "menu", image.Rect(0, 3, 4, 7))
	expectRect(t, f, "arrow", image.Rect(0, 3, 4, 4))

	// Near the bottom, the menu is built again for the top. It has its size
	// for that side, and its arrow points toward the field.
	r.Render(10, 10, tree(8))
	f = r.Frame()
	expectRect(t, f, "menu", image.Rect(0, 5, 4, 8))
	expectRect(t, f, "arrow", image.Rect(0, 7, 4, 8))
	lines := strings.Split(ansi.Strip(r.Render(10, 10, tree(8))), "\n")
	if got := strings.TrimSpace(lines[7]); got != "vvvv" {
		t.Fatalf("row above the field is %q, want the arrow\n%s", got, strings.Join(lines, "\n"))
	}

	// A gap set below the field is kept above it when the menu flips.
	r.Render(10, 10, Overlay(
		Column(Fixed(8, nil), Text("field").ID("field")),
		Layer(sided{}).ID("menu").AnchorTo("field", Bottom).Offset(0, 1),
	))
	expectRect(t, r.Frame(), "menu", image.Rect(0, 4, 4, 7))

	// SelectAll finds what is on screen, and not what was built for the
	// bottom before the menu flipped.
	r.Render(10, 10, Overlay(
		Column(Fixed(8, nil), Text("field").ID("field")),
		Layer(Column(sided{}).ID("body").Selectable()).AnchorTo("field", Bottom),
	))
	if !r.SelectAll("body") {
		t.Fatal("select all found nothing in the menu")
	}
	if got, _ := r.Selection(); got != "item\nitem\nvvvv" {
		t.Fatalf("selected %q", got)
	}

	// A component outside an anchored layer has no side.
	if got := ansi.Strip(Render(10, 1, sided{})); strings.TrimSpace(got) != "none" {
		t.Fatalf("outside a layer drew %q", got)
	}
	if got := ansi.Strip(Render(10, 1, Overlay(Text(""), Layer(sided{})))); !strings.Contains(got, "none") {
		t.Fatalf("in a layer that is not anchored drew %q", got)
	}
}

func TestLayoutReadLater(t *testing.T) {
	t.Parallel()

	// The list builds its item after Layout has returned, and the item reads
	// the height of the component. The component is laid out again when it
	// is arranged at its natural height, so the item must show that height.
	c := LayoutFunc(func(ctx Context) Child {
		return List(1, func(int) Child { return Text(strconv.Itoa(ctx.Height())) })
	})
	got, _, _ := strings.Cut(ansi.Strip(Render(10, 10, Column(Auto(c), Fill(Text("x"))))), "\n")
	if strings.TrimSpace(got) != "1" {
		t.Fatalf("got %q, want the height it was arranged at, 1", got)
	}
}

func TestLayoutReadAfterReuse(t *testing.T) {
	t.Parallel()

	// The outer component reads no size, so it is not laid out again when it
	// is arranged narrower than it was measured. The inner one reads the
	// outer's width only once it is narrow. It must get the width the outer
	// is arranged at, and not the one it was measured at.
	outer := LayoutFunc(func(ctx Context) Child {
		return LayoutFunc(func(in Context) Child {
			if in.Width() < 5 {
				return Text(strconv.Itoa(ctx.Width()))
			}
			return Text("wide")
		})
	})
	if got := strings.TrimSpace(ansi.Strip(Render(10, 1, Centered(outer)))); got != "4" {
		t.Fatalf("got %q, want the width the outer component is arranged at, 4", got)
	}
}

// view is a component drawn from a fixed string.
type view string

func (v view) View() string { return string(v) }

// responsive switches between a row and a column at 30 columns.
type responsive struct{}

func (responsive) View() string { return "fallback" }

func (responsive) Layout(ctx Context) Child {
	if ctx.Width() >= 30 {
		return Row(Fill(Text("wide-a")), Fill(Text("wide-b")))
	}
	return Column(Text("narrow-a"), Text("narrow-b"))
}

// hatch draws a pattern on every cell it is given and past their edges, to
// show clipping.
type hatch struct{}

func (hatch) Draw(scr uv.Screen, area uv.Rectangle) {
	for y := area.Min.Y; y < area.Max.Y+2; y++ {
		for x := area.Min.X; x < area.Max.X+2; x++ {
			scr.SetCell(x, y, uv.NewCell(scr.WidthMethod(), "/"))
		}
	}
}

var (
	border = lipgloss.NewStyle().Border(lipgloss.NormalBorder())
	dots   = view(strings.TrimSuffix(strings.Repeat(strings.Repeat(".", 30)+"\n", 8), "\n"))
)

func sidebarTree() Child {
	return Column(
		Fill(Row(
			Fixed(14, Box(border, Column(Text("Home"), Text("Settings"), Space(), Text("v1.0")))).ID("sidebar").Collapsible(1),
			Fill(Box(border, Text("reader"))).ID("reader").Min(20),
		).Gap(1)),
		Text("status"),
	)
}

func TestLayout(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		w, h int
		tree Child
	}{
		{"row", 30, 3, Row(Fixed(8, Box(border, Text("fixed"))), Fill(Box(border, Text("fill"))), Box(border, Text("auto"))).Gap(1)},
		{"grow weights", 30, 3, Row(Grow(1, Box(border, Text("1"))), Grow(2, Box(border, Text("2"))))},
		{"min and max", 30, 3, Row(Fill(Box(border, Text("max 8"))).Max(8), Fill(Box(border, Text("min 18"))).Min(18))},
		{"column space", 10, 5, Column(Text("top"), Space(), Text("bottom"))},
		{"justify", 20, 1, Row(Text("a"), Text("b"), Text("c")).Justify(flex.SpaceBetween)},
		{"align", 12, 3, Row(Text("top"), Text("mid").Style(lipgloss.NewStyle()), Text("x\ny\nz")).Align(Center).Gap(1)},
		{"slot align", 12, 3, Row(Auto(Text("end")).Align(End), Text("x\ny\nz")).Gap(1)},
		{"sidebar wide", 40, 6, sidebarTree()},
		{"sidebar collapsed", 30, 6, sidebarTree()},
		{"nested boxes", 20, 6, Box(border.Padding(0, 1), Column(Box(border, Text("inner")), Text("below")))},
		{"styled text wraps", 12, 4, Column(Text("hello wrapping world").Style(lipgloss.NewStyle().Padding(0, 1)))},
		{"scroll", 6, 3, Scroll(View(view("1\n2\n3\n4\n5\n6")), 2)},
		{"centered", 11, 5, Centered(Box(border, Text("mid")))},
		{"layer anchors", 30, 8, Overlay(View(dots),
			Layer(Text("TL")).Anchor(Start, Start),
			Layer(Text("BR")).Anchor(End, End).Margin(1),
			Layer(Column(Text("opaque"), Space(), Text("layer"))).Size(8, 4).Offset(0, -1),
		)},
		{"anchor to", 30, 8, Overlay(
			Column(Row(Text("find: "), Fixed(12, Text("[query     ]")).ID("input")), Fill(View(dots))),
			Layer(Box(border, Text("result 1\nresult 2"))).AnchorTo("input", Bottom),
		)},
		{"layouter wide", 40, 1, responsive{}},
		{"layouter narrow", 20, 2, responsive{}},
		{"drawable clipped", 12, 4, Row(Fixed(3, Text("ab")), Fixed(4, Drawable(hatch{})), Text("cd"))},
		{"wide glyphs clipped", 7, 2, Row(Fixed(3, Text("世界世").NoWrap()), Text("|界"))},
		{"slide half way", 20, 6, Overlay(View(view(strings.Repeat("....................\n", 6))), Layer(Box(border, Text("up"))).Transition(0.5, fx.Slide{From: fx.Bottom}))},
		{"natural size", 0, 0, Row(Box(border, Text("a")), Box(border, Text("bb\nbb"))).Gap(1)},
		{"natural size of a percent", 0, 0, Row(Percent(50, Box(border, Text("half"))), Text("|"))},
		{"fill wraps at its share", 10, 4, Column(Row(
			Fill(Text("aa aa aa")),
			Fill(Text("bb bb bb")),
		), Text("--"))},
		{"transformed text", 0, 0, Row(Text("x").Style(lipgloss.NewStyle().Transform(strings.ToUpper)), Text("y").Style(lipgloss.NewStyle().Transform(func(string) string { return "hello" })))},
		{"transform wraps", 4, 4, Column(Text("x").Style(lipgloss.NewStyle().Transform(func(string) string { return "aa aa aa" })), Text("end"))},
		{"style width wraps", 10, 3, Column(Text("abcdef").Style(lipgloss.NewStyle().Width(3)), Text("end"))},
		{"anchor scrolled away", 20, 4, Overlay(
			Scroll(Column(Text("anchor").ID("a"), Text("1"), Text("2"), Text("3"), Text("4")), 2),
			Layer(Text("popup")).AnchorTo("a", Bottom),
		)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			snapshot.RequireEqual(t, Render(tt.w, tt.h, tt.tree), snapshot.WithANSI(false))
		})
	}
}

func TestMinSize(t *testing.T) {
	t.Parallel()

	app := Text("app").ID("app")
	f := Solve(80, 24, MinSize(80, 24, app))
	expectRect(t, f, "app", image.Rect(0, 0, 80, 24))

	for _, size := range []image.Point{{79, 24}, {80, 23}, {10, 2}} {
		n := MinSize(80, 24, app)
		if _, ok := Solve(size.X, size.Y, n).Rect("app"); ok {
			t.Fatalf("%v: the child was laid out in a space too small for it", size)
		}
		if got := ansi.Strip(Render(size.X, size.Y, n)); !strings.Contains(got, "window") {
			t.Fatalf("%v: no note:\n%s", size, got)
		}
	}

	// An axis without a minimum is never too small.
	expectRect(t, Solve(5, 1, MinSize(0, 0, app)), "app", image.Rect(0, 0, 5, 1))
	expectRect(t, Solve(80, 1, MinSize(80, -1, app)), "app", image.Rect(0, 0, 80, 1))
}

func TestMinSizeNote(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		w, h, minW, minH int
		want             string
	}{
		{40, 10, 30, 24, "window too small, min 30x24"},
		{40, 10, 0, 24, "window too small, min 24h"},
		{30, 10, 40, 0, "window too small, min 40w"},
		{20, 10, 30, 0, "window too small"},
		{26, 10, 80, 24, "window too small"},
		{27, 10, 80, 24, "window too small, min 80x24"},
		{10, 10, 80, 24, "window to…"},
	} {
		got := ansi.Strip(Render(c.w, c.h, MinSize(c.minW, c.minH, Text("app"))))
		lines := strings.Split(got, "\n")
		if len(lines) != c.h {
			t.Fatalf("%dx%d: %d lines", c.w, c.h, len(lines))
		}
		// The note is on one line, in the middle.
		mid := lines[(c.h-1)/2]
		lines[(c.h-1)/2] = ""
		if strings.TrimSpace(mid) != c.want || strings.TrimSpace(strings.Join(lines, "")) != "" {
			t.Fatalf("%dx%d with a minimum of %dx%d: want %q in the middle:\n%s", c.w, c.h, c.minW, c.minH, c.want, got)
		}
		if lead, trail := len(mid)-len(strings.TrimLeft(mid, " ")), len(mid)-len(strings.TrimRight(mid, " ")); lead-trail > 0 || trail-lead > 1 {
			t.Fatalf("%dx%d: the note is not centered: %q", c.w, c.h, mid)
		}
	}
}

func TestMinSizeNoteFaded(t *testing.T) {
	t.Parallel()

	// The note is drawn in a gray between the terminal's foreground and
	// background. These are light gray on black until the terminal reports
	// its own.
	got := Render(40, 1, MinSize(80, 24, Text("app")))
	var r, g, b int
	at := strings.Index(got, "\x1b[38;2;")
	if at < 0 {
		t.Fatalf("the note has no color of its own: %q", got)
	}
	if _, err := fmt.Sscanf(got[at:], "\x1b[38;2;%d;%d;%dm", &r, &g, &b); err != nil || r != g || g != b || r <= 0x40 || r >= 0xc0 {
		t.Fatalf("the note is not faded to gray: %q", got)
	}
}

func TestMinSizeNaturalSize(t *testing.T) {
	t.Parallel()

	// Drawn at its natural height, the node gets its minimum height.
	got := Render(30, 0, MinSize(0, 5, Text("app")))
	if lines := strings.Split(got, "\n"); len(lines) != 5 || !strings.HasPrefix(lines[0], "app") {
		t.Fatalf("natural height:\n%s", got)
	}
	if got = Render(0, 0, MinSize(6, 2, Text("app"))); got != "app   \n      " {
		t.Fatalf("view: %q", got)
	}

	// In a slot sized by its content, the node asks for its minimum when
	// there is room for it.
	f := Solve(40, 3, Row(Auto(MinSize(12, 0, Text("app"))).ID("side"), Fill(Text("main"))))
	expectRect(t, f, "side", image.Rect(0, 0, 12, 3))
	f = Solve(40, 3, Row(Auto(MinSize(5, 0, Text("a long label"))).ID("side"), Fill(Text("main"))))
	expectRect(t, f, "side", image.Rect(0, 0, 12, 3))
}

// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package bloom

import (
	"fmt"
	"image/color"
	"math/rand/v2"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"bloomfx.dev/bloom/anim"

	"bloomfx.dev/bloom/fx"
	"bloomfx.dev/bloom/internal/linebuf"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// The benchmarks lay out and draw a dashboard on a 200×60 terminal. It has a
// header, a collapsible sidebar of 30 styled items, four stat cards, a
// scrolled list of 200 rows, a log panel, and a status bar. At 120 frames a
// second, a frame has 8.3ms. The layout engine should take only a small part
// of that, and leave the rest to the application.

const benchW, benchH = 200, 60

type benchView struct{ s string }

func (v benchView) View() string { return v.s }

var (
	benchBorder   = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("#5f87af"))
	benchItem     = lipgloss.NewStyle().Foreground(lipgloss.Color("#c0c0c0"))
	benchSelected = lipgloss.NewStyle().Foreground(lipgloss.Color("#ffffff")).Background(lipgloss.Color("#005f87")).Bold(true)
	benchHeader   = lipgloss.NewStyle().Foreground(lipgloss.Color("#000000")).Background(lipgloss.Color("#87afd7")).Bold(true)
	benchList     = benchListView()
	// benchItemIDs are the IDs of the sidebar's items. They are made once,
	// like an application's constants.
	benchItemIDs = func() []ID {
		ids := make([]ID, 30)
		for i := range ids {
			ids[i] = ID("item").Sub(i)
		}
		return ids
	}()
)

func benchListView() benchView {
	var b strings.Builder
	for i := range 200 {
		fmt.Fprintf(&b, "\x1b[38;5;%dm%04d\x1b[m  service-%02d  \x1b[1mok\x1b[m  %s\n", 16+i%200, i, i%40, strings.Repeat("·", 40+i%30))
	}
	return benchView{s: strings.TrimSuffix(b.String(), "\n")}
}

func benchLog(frame int) benchView {
	var b strings.Builder
	for i := range 40 {
		fmt.Fprintf(&b, "\x1b[2m%06d\x1b[m request served in %dms ✓\n", frame+i, (frame+i)%97)
	}
	return benchView{s: b.String()}
}

// benchTree builds the dashboard for a frame. selected picks the sidebar
// item, and frame changes the log. If dialog is not negative, it is the
// progress of a dialog fading in over a dimmed backdrop.
func benchTree(selected, frame int, dialog float64) Child {
	items := make([]Child, 0, 31)
	for i := range 30 {
		st := benchItem
		if i == selected {
			st = benchSelected
		}
		items = append(items, Text(fmt.Sprintf(" • item %02d", i)).Style(st).ID(benchItemIDs[i]))
	}
	items = append(items, Space())

	cards := make([]Child, 0, 4)
	for i := range 4 {
		cards = append(cards, Fill(Box(benchBorder, Text(fmt.Sprintf("metric %d\n%d req/s\n▁▂▃▅▇", i, 1000+i*37)))))
	}

	base := Column(
		Text("dashboard").Style(benchHeader),
		Fill(Row(
			Fixed(28, Box(benchBorder, Column(items...))).ID("sidebar").Collapsible(1),
			Fill(Column(
				Row(cards...).Gap(1),
				Fill(Box(benchBorder, Scroll(View(benchList), selected*3))),
			)).Min(60),
			Fixed(48, Box(benchBorder, View(benchLog(frame)))).ID("log").Collapsible(2),
		).Gap(1)),
		Text(fmt.Sprintf("frame %d", frame)).Style(benchHeader),
	)
	if dialog < 0 {
		return base
	}
	return Overlay(base, benchDialog().Transition(dialog, fx.Fade{}, fx.Slide{From: fx.Bottom}))
}

// benchDialog is a dialog over a dimmed backdrop, with a shadow.
func benchDialog() LayerNode {
	return Layer(Box(benchBorder.Padding(1, 2), Text("Deploy service-07?\n\n[ yes ]  [ no ]"))).
		ID("dialog").
		Modal().
		Backdrop(fx.Dim{Amount: 0.6}).
		Shadow(2, 1, fx.Dim{Amount: 0.8})
}

// BenchmarkSolveNested lays out rows and columns nested 16 deep.
func BenchmarkSolveNested(b *testing.B) {
	tree := nested(16, Text("abcdefghij"))
	b.ReportAllocs()
	for b.Loop() {
		Solve(benchW, benchH, tree)
	}
}

func BenchmarkSolve(b *testing.B) {
	tree := benchTree(3, 0, -1)
	b.ReportAllocs()
	for b.Loop() {
		Solve(benchW, benchH, tree)
	}
}

// BenchmarkRenderUnchanged draws the same frame repeatedly. The frame is
// laid out each time, but not composited again.
func BenchmarkRenderUnchanged(b *testing.B) {
	r := New(WithColors(color.White, color.Black))
	tree := benchTree(3, 0, -1)
	b.ReportAllocs()
	for b.Loop() {
		r.ViewSize(benchW, benchH, tree)
	}
}

// BenchmarkRenderChanged draws a frame where the selection, the scroll, the
// log, and the status bar change every time, like when a key is held down.
func BenchmarkRenderChanged(b *testing.B) {
	r := New(WithColors(color.White, color.Black))
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		r.ViewSize(benchW, benchH, benchTree(i%30, i, -1))
	}
}

// BenchmarkRenderDialog draws a dialog sliding and fading in over a dimmed
// backdrop with a shadow, with the progress changing every frame.
func BenchmarkRenderDialog(b *testing.B) {
	r := New(WithColors(color.White, color.Black))
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		r.ViewSize(benchW, benchH, benchTree(3, 0, float64(i%60)/60))
	}
}

// BenchmarkRenderSpinner changes one row of the screen on every frame, on its own
// and under a dialog that's open.
func BenchmarkRenderSpinner(b *testing.B) {
	spin := [...]string{"⠋ working", "⠙ working", "⠹ working", "⠸ working"}
	for _, dialog := range []bool{false, true} {
		b.Run("dialog="+strconv.FormatBool(dialog), func(b *testing.B) {
			r := New()
			frame := 0
			b.ReportAllocs()
			for b.Loop() {
				tree := Column(Fill(benchTree(3, 0, -1)), Text(spin[frame%len(spin)]))
				if dialog {
					r.Render(benchW, benchH, Overlay(tree, benchDialog()))
				} else {
					r.Render(benchW, benchH, tree)
				}
				frame++
			}
		})
	}
}

// BenchmarkRenderShimmer has an effect run on one row of the screen: one that
// changes each row by itself, and one that doesn't.
func BenchmarkRenderShimmer(b *testing.B) {
	for _, from := range []Direction{Left, TopLeft} {
		b.Run("from="+from.String(), func(b *testing.B) {
			r := New(WithColors(color.White, color.Black))
			frame := 0
			b.ReportAllocs()
			for b.Loop() {
				label := Transition(float64(frame%60)/60, Text("working on it"), fx.Shimmer{From: from})
				r.Render(benchW, benchH, Column(Fill(benchTree(3, 0, -1)), label))
				frame++
			}
		})
	}
}

// BenchmarkFrameRoundTrip is BenchmarkRenderChanged plus what Bubble Tea
// does with the result: parsing the frame's string back into cells.
func BenchmarkFrameRoundTrip(b *testing.B) {
	r := New(WithColors(color.White, color.Black))
	scr := uv.NewScreenBuffer(benchW, benchH)
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		v := r.ViewSize(benchW, benchH, benchTree(i%30, i, -1))
		uv.NewStyledString(v.Content).Draw(scr, scr.Bounds())
	}
}

// BenchmarkRenderReflow draws several nodes moving and resizing at 200×60.
func BenchmarkRenderReflow(b *testing.B) {
	now := time.Unix(1, 0)
	r := New(WithClock(func() time.Time { return now }))
	tree := func(p int) Child {
		return Row(
			Percent(p, Box(benchBorder, Text("sidebar"))).ID("sidebar").Animate(anim.Spring(14, 0.8)),
			Fill(benchTree(3, 0, -1)).ID("main").Animate(),
			Percent(30-p/2, Box(benchBorder, Text("details"))).ID("details").Animate(),
		)
	}
	r.ViewSize(benchW, benchH, tree(10))
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		now = now.Add(time.Second / 120)
		r.ViewSize(benchW, benchH, tree(10+(i/30)%3*10))
	}
}

// BenchmarkRenderMoving draws three panes trading places at 200×60 with
// fx.Fly. They trade places every half second and take a second to move, so
// every frame has panes in flight.
func BenchmarkRenderMoving(b *testing.B) {
	now := time.Unix(1, 0)
	r := New(WithClock(func() time.Time { return now }))
	opts := []anim.Option{anim.Duration(time.Second), anim.Ease(anim.Linear)}
	panes := []SlotNode{
		Fixed(40, Box(benchBorder, Text("sidebar"))).ID("sidebar"),
		Fill(benchTree(3, 0, -1)).ID("main"),
		Fixed(50, Box(benchBorder, Text("details"))).ID("details"),
	}
	tree := func(turn int) Child {
		row := make([]Child, len(panes))
		for i, p := range panes {
			row[(i+turn)%len(panes)] = p.Animate(opts...).MoveWith(fx.Fly{})
		}
		return Row(row...)
	}
	r.ViewSize(benchW, benchH, tree(0))
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		now = now.Add(time.Second / 120)
		r.ViewSize(benchW, benchH, tree(1+i/60))
	}
}

// BenchmarkRenderWrappedText scrolls a wrapped text of ten thousand lines,
// styled and unstyled. The text should be wrapped and measured once, not on
// every frame.
func BenchmarkRenderWrappedText(b *testing.B) {
	lines := make([]string, 10_000)
	for i := range lines {
		lines[i] = benchLogLine(i)
	}
	plain := Text(strings.Join(lines, "\n"))
	texts := []struct {
		name string
		text TextNode
	}{{"styled", plain.Style(benchItem)}, {"unstyled", plain}}
	for k := range texts {
		name, text := texts[k].name, &texts[k].text
		b.Run(name, func(b *testing.B) {
			r := New(WithColors(color.White, color.Black))
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				r.ViewSize(benchW, benchH, Box(benchBorder, Scroll(*text, i*3%10_000)))
			}
		})
	}
	// The row measures the text at its own width, and at the width left
	// beside a sidebar. Both measurements should be kept.
	b.Run("unstyled beside", func(b *testing.B) {
		r := New(WithColors(color.White, color.Black))
		b.ReportAllocs()
		for b.Loop() {
			r.ViewSize(benchW, benchH, Row(Auto(plain).Align(Start), Fixed(10, Text("side"))))
		}
	})
}

// The viewport benchmarks draw a buffer of styled log lines of mixed
// lengths, in a bordered viewport that fills a 200×60 terminal, with line
// numbers. Their cost should not grow with the number of lines in the
// buffer.

const benchLines = 1_000_000

var (
	benchLogLines []string
	benchLogOnce  sync.Once
)

func benchLogLine(i int) string {
	return fmt.Sprintf("\x1b[2m%07d\x1b[m GET /api/v1/items/%d served in %dms by worker-%02d %s",
		i, i*7, i%97, i%32, strings.Repeat("lorem ipsum ", 3+i%24))
}

func benchBuffer(b *testing.B, n int) *Buffer {
	b.Helper()
	benchLogOnce.Do(func() {
		benchLogLines = make([]string, benchLines)
		for i := range benchLogLines {
			benchLogLines[i] = benchLogLine(i)
		}
	})
	var buf Buffer
	buf.Append(benchLogLines[:n]...)
	return &buf
}

func benchViewport(buf *Buffer, pos ViewportPos, wrap WrapMode) Child {
	return Box(benchBorder, Viewport(buf).ID("log").At(pos).Wrap(wrap).LineNumbers(benchItem)).
		Edge(Right, Stretch, ScrollbarOf("log"))
}

// BenchmarkViewportScroll scrolls through a million lines, three rows a
// frame.
func BenchmarkViewportScroll(b *testing.B) {
	buf := benchBuffer(b, benchLines)
	r := New(WithColors(color.White, color.Black))
	r.ViewSize(benchW, benchH, benchViewport(buf, ViewportPos{}, WrapNone))
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		r.ViewSize(benchW, benchH, benchViewport(buf, ViewportPos{Line: i * 3 % benchLines}, WrapNone))
	}
}

// BenchmarkViewportSelectAll selects all of the lines and scrolls through
// them, three rows a frame. The selection is drawn over the rows in sight.
// It should cost about as much as BenchmarkViewportScroll, for a thousand
// lines and for a million.
func BenchmarkViewportSelectAll(b *testing.B) {
	for _, n := range []int{1000, benchLines} {
		b.Run(fmt.Sprintf("lines=%d", n), func(b *testing.B) {
			buf := benchBuffer(b, n)
			r := New(WithColors(color.White, color.Black))
			tree := func(line int) Child {
				return Box(benchBorder, Viewport(buf).ID("log").At(ViewportPos{Line: line}).LineNumbers(benchItem).Selectable()).
					Edge(Right, Stretch, ScrollbarOf("log"))
			}
			r.ViewSize(benchW, benchH, tree(0))
			if !r.SelectAll("log") {
				b.Fatal("SelectAll found nothing")
			}
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				r.ViewSize(benchW, benchH, tree(i*3%(n-benchH)))
			}
		})
	}
}

// BenchmarkViewportInsets scrolls through a million lines with insets between them, three
// rows a frame.
func BenchmarkViewportInsets(b *testing.B) {
	for _, n := range []int{100, 10_000} {
		b.Run(fmt.Sprintf("insets=%d", n), func(b *testing.B) {
			buf := benchBuffer(b, benchLines)
			insets := make([]Inset, n)
			for i := range insets {
				insets[i] = Inset{After: i * 20, Rows: 2}
			}
			show := func(int) Child { return Text("something about the line above").Style(benchItem) }
			r := New(WithColors(color.White, color.Black))
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				r.ViewSize(benchW, benchH, Box(benchBorder, Viewport(buf).ID("log").At(ViewportPos{Line: i * 3 % (n * 20)}).
					LineNumbers(benchItem).Insets(insets, show)).Edge(Right, Stretch, ScrollbarOf("log")))
			}
		})
	}
}

// BenchmarkViewportScrollWrapped scrolls through a million lines wrapped at
// words, three rows a frame.
func BenchmarkViewportScrollWrapped(b *testing.B) {
	buf := benchBuffer(b, benchLines)
	r := New(WithColors(color.White, color.Black))
	r.ViewSize(benchW, benchH, benchViewport(buf, ViewportPos{}, WrapWords))
	v, _ := r.Frame().Viewport("log")
	b.ReportAllocs()
	for b.Loop() {
		r.ViewSize(benchW, benchH, benchViewport(buf, v.Pos, WrapWords))
		v, _ = r.Frame().Viewport("log")
		if v.AtBottom() {
			v.Pos = ViewportPos{}
		} else {
			v.Pos = v.Down(3)
		}
	}
}

// BenchmarkViewportTail appends one line a frame to a million lines wrapped
// at words, and follows the end, like tailing a log.
func BenchmarkViewportTail(b *testing.B) {
	buf := benchBuffer(b, benchLines)
	r := New(WithColors(color.White, color.Black))
	r.ViewSize(benchW, benchH, benchViewport(buf, ViewportEnd, WrapWords))
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		buf.Append(benchLogLine(benchLines + i))
		r.ViewSize(benchW, benchH, benchViewport(buf, ViewportEnd, WrapWords))
	}
}

// BenchmarkViewportResize draws a hundred thousand lines wrapped at words,
// at a width that changes every frame. This happens, for example, when the
// pane around the viewport animates open. Every line must be wrapped again.
func BenchmarkViewportResize(b *testing.B) {
	buf := benchBuffer(b, benchLines/10)
	r := New(WithColors(color.White, color.Black))
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		r.ViewSize(benchW-i%60, benchH, benchViewport(buf, ViewportPos{Line: 5000}, WrapWords))
	}
}

// BenchmarkViewportSetContent replaces a million lines with SetContent, and
// draws the first frame that shows them.
func BenchmarkViewportSetContent(b *testing.B) {
	benchBuffer(b, 0)
	s := strings.Join(benchLogLines, "\n")
	var buf Buffer
	r := New(WithColors(color.White, color.Black))
	b.ReportAllocs()
	for b.Loop() {
		buf.SetContent(s)
		r.ViewSize(benchW, benchH, benchViewport(&buf, ViewportPos{}, WrapWords))
	}
}

// The edit benchmarks change a buffer of a million styled log lines. The
// buffer is drawn once before they start, in a viewport wrapped at words, so
// that it holds what it works out about its lines.
//
// After each edit, the benchmark asks for the widths and rows that a
// viewport needs. The buffer should keep these through an edit, not work
// them all out again, so the cost should not grow with the number of lines.

// benchEditBuffer returns a buffer of a million lines that r has drawn once
// in a viewport. It also returns a function that asks the buffer for the
// widths and rows that the viewport draws from.
func benchEditBuffer(b *testing.B, r *Root) (buf *Buffer, index func()) {
	b.Helper()
	buf = benchBuffer(b, benchLines)
	r.ViewSize(benchW, benchH, benchViewport(buf, ViewportPos{Line: benchLines / 2}, WrapWords))
	v, _ := r.Frame().Viewport("log")
	return buf, func() { buf.s.Index(ansi.GraphemeWidth, linebuf.Words, v.Width) }
}

// benchPair returns two capital letters for edit i. They differ from the
// text they replace, except in one of several hundred edits at the same
// place.
func benchPair(i int) string {
	return string([]byte{byte('A' + i%26), byte('A' + i/26%26)})
}

// BenchmarkBufferEdit makes typical editor edits to a million lines.
func BenchmarkBufferEdit(b *testing.B) {
	r := New(WithColors(color.White, color.Black))
	buf, index := benchEditBuffer(b, r)
	rng := rand.New(rand.NewPCG(1, 2))
	b.Run("char", func(b *testing.B) {
		// Change characters on a random line.
		b.ReportAllocs()
		for i := 0; b.Loop(); i++ {
			at := Pos{Line: rng.IntN(benchLines), Col: 20}
			buf.Replace(at, Pos{Line: at.Line, Col: 22}, benchPair(i))
			index()
		}
	})
	b.Run("type", func(b *testing.B) {
		// Type characters at one place, and delete them every 64 edits.
		at := Pos{Line: benchLines / 2, Col: 30}
		b.ReportAllocs()
		for i := 0; b.Loop(); i++ {
			if i%64 == 63 {
				buf.Delete(Pos{Line: at.Line, Col: 30}, at)
				at.Col = 30
			} else {
				at = buf.Insert(at, "k").End()
			}
			index()
		}
	})
	b.Run("line", func(b *testing.B) {
		// Insert a line at a random place, and delete another random line.
		line := benchLogLine(7) + "\n"
		b.ReportAllocs()
		for b.Loop() {
			buf.Insert(Pos{Line: rng.IntN(benchLines)}, line)
			at := rng.IntN(benchLines)
			buf.Delete(Pos{Line: at}, Pos{Line: at + 1})
			index()
		}
	})
	b.Run("half", func(b *testing.B) {
		// Delete half of the lines at once, after restoring all of them from
		// a snapshot.
		all := buf.Snapshot()
		b.ReportAllocs()
		for b.Loop() {
			buf.Restore(all)
			buf.Delete(Pos{Line: benchLines / 4}, Pos{Line: 3 * benchLines / 4})
			index()
		}
		buf.Restore(all)
	})
	b.Run("snapshot", func(b *testing.B) {
		// Take a snapshot before each change, as an editor does for undo.
		b.ReportAllocs()
		for i := 0; b.Loop(); i++ {
			buf.Snapshot()
			at := Pos{Line: rng.IntN(benchLines), Col: 20}
			buf.Replace(at, Pos{Line: at.Line, Col: 22}, benchPair(i))
			index()
		}
	})
}

// BenchmarkViewportEdit changes a character on a line in sight of a million
// lines, and draws the frame scrolled three rows further each time. It
// should cost about as much as BenchmarkViewportScroll.
func BenchmarkViewportEdit(b *testing.B) {
	r := New(WithColors(color.White, color.Black))
	buf, _ := benchEditBuffer(b, r)
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		line := i * 3 % benchLines
		buf.Replace(Pos{Line: line + 10, Col: 20}, Pos{Line: line + 10, Col: 22}, benchPair(i))
		r.ViewSize(benchW, benchH, benchViewport(buf, ViewportPos{Line: line}, WrapNone))
	}
}

// BenchmarkViewportRestore is like BenchmarkViewportEdit, but restores a
// snapshot taken before the change, like undo does, and then draws the
// frame.
func BenchmarkViewportRestore(b *testing.B) {
	r := New(WithColors(color.White, color.Black))
	buf, _ := benchEditBuffer(b, r)
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		line := i * 3 % benchLines
		before := buf.Snapshot()
		buf.Replace(Pos{Line: line + 10, Col: 20}, Pos{Line: line + 10, Col: 22}, benchPair(i))
		buf.Restore(before)
		r.ViewSize(benchW, benchH, benchViewport(buf, ViewportPos{Line: line}, WrapNone))
	}
}

// BenchmarkViewportCaret does what an editor does for each key, in a
// viewport of a million lines. It types a character at the caret, moves the
// caret three rows down in the same column, and scrolls to keep the caret in
// sight. It then draws the frame with the terminal cursor at the caret. It
// should cost about as much as BenchmarkViewportEdit.
func BenchmarkViewportCaret(b *testing.B) {
	r := New(WithColors(color.White, color.Black))
	buf, _ := benchEditBuffer(b, r)
	sel := Range{Anchor: Pos{Line: 10, Col: 20}, Head: Pos{Line: 10, Col: 20}}
	pos := ViewportPos{}
	cur := tea.NewCursor(0, 0)
	tree := func() Child {
		return Box(benchBorder, Viewport(buf).ID("log").At(pos).LineNumbers(benchItem).Caret(&sel).Cursor(cur)).
			Edge(Right, Stretch, ScrollbarOf("log"))
	}
	r.ViewSize(benchW, benchH, tree())
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		at := buf.Insert(sel.Head, benchPair(i)[:1]).End()
		sel = Range{Anchor: at, Head: at}
		v, _ := r.Frame().Viewport("log")
		sel = v.MoveRows(sel, 3, v.Column(sel)).Collapse()
		pos = v.Show(sel)
		if r.ViewSize(benchW, benchH, tree()).Cursor == nil {
			b.Fatal("no cursor at the caret")
		}
	}
}

// benchListItems are the rows of BenchmarkListSelection's list. They are
// made once, so that building an item involves no formatting.
var benchListItems = func() []string {
	rows := make([]string, 1000)
	for i := range rows {
		rows[i] = fmt.Sprintf("%04d  service-%02d  ok  %s", i, i%40, strings.Repeat("·", 20+i%30))
	}
	return rows
}()

// BenchmarkListSelection scrolls a selectable list of a million items back
// and forth, one row a frame. It compares these cases:
//
//   - nothing is selected
//   - some rows in sight are selected, from an item in sight ("in-view") or
//     from one scrolled out of sight ("anchor-off")
//   - all rows in sight are selected, from items in sight ("view-all") or by
//     selecting the whole list ("all")
//
// The two cases of a pair should cost about the same, because a frame builds
// only the items in sight.
func BenchmarkListSelection(b *testing.B) {
	const count, first = 1_000_000, 500_005
	item := func(i int) Child { return Text(benchListItems[i%len(benchListItems)]) }
	tree := func(offset int) Child {
		return Box(benchBorder, List(count, item).Offset(offset).ID("list").Selectable())
	}
	// drag selects from cell x0, y0 to cell x1, y1, with the list at offset.
	drag := func(r *Root, offset, x0, y0, x1, y1 int) {
		r.ViewSize(benchW, benchH, tree(offset))
		r.Update(down(x0, y0))
		r.ViewSize(benchW, benchH, tree(offset))
		r.Update(dragTo(x1, y1))
		r.ViewSize(benchW, benchH, tree(offset))
		r.Update(release(x1, y1))
	}
	for _, c := range []struct {
		name string
		pick func(r *Root)
	}{
		{"none", func(*Root) {}},
		// These end at column 9 of item 500,029. The first starts at item
		// 500,005, which is in sight, and the second at item 500,000, which
		// is not.
		{"in-view", func(r *Root) { drag(r, first, 1, 1, 10, 25) }},
		{"anchor-off", func(r *Root) { drag(r, first-5, 1, 1, 10, 30) }},
		// These cover all the rows in sight. The first starts at item
		// 500,005, and the second selects the whole list.
		{"view-all", func(r *Root) { drag(r, first, 1, 1, benchW-2, benchH-3) }},
		{"all", func(r *Root) {
			r.ViewSize(benchW, benchH, tree(first))
			if !r.SelectAll("list") {
				b.Fatal("SelectAll found nothing")
			}
		}},
	} {
		b.Run(c.name, func(b *testing.B) {
			r := New(WithColors(color.White, color.Black))
			c.pick(r)
			if _, ok := r.Selection(); !ok && c.name != "none" {
				b.Fatal("nothing selected")
			}
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				r.ViewSize(benchW, benchH, tree(first-i%2))
			}
		})
	}
}

// BenchmarkBufferWordAt finds the word in the middle of a line of tens of
// megabytes. The cost should depend on the text around the word, not on the
// length of the line.
func BenchmarkBufferWordAt(b *testing.B) {
	buf := NewBuffer(strings.Repeat("some words-and_more ", 1<<21))
	mid := Pos{Col: len(buf.Text(0)) / 2}
	b.ReportAllocs()
	for b.Loop() {
		if _, _, ok := buf.WordAt(mid); !ok {
			b.Fatal("no word")
		}
		buf.NextWord(mid)
		buf.PrevWord(mid)
	}
}

// benchCells are the cells of a table of 60 rows and 5 columns. Each cell is
// too long for its column.
var benchCells = func() [][]string {
	rows := make([][]string, 60)
	for y := range rows {
		for x := range 5 {
			rows[y] = append(rows[y], fmt.Sprintf("row %02d column %d: %s", y, x, strings.Repeat("value ", 2+(x+y)%5)))
		}
	}
	return rows
}()

// benchTable returns a table of benchCells, with row selected highlighted.
// Every cell is cut to fit.
func benchTable(selected int) Child {
	rows := make([]Child, len(benchCells))
	for y, cells := range benchCells {
		cols := make([]Child, len(cells))
		for x, s := range cells {
			cell := Text(s).Truncate()
			if y == selected {
				cell = cell.Style(benchSelected)
			}
			cols[x] = Fixed(16, cell)
		}
		rows[y] = Row(cols...)
	}
	return Column(rows...)
}

// BenchmarkRenderTruncated draws a table of 300 cells cut to fit, with the
// selection moving every frame. It runs with tooltips off and on. With
// tooltips on, each cut cell has its full text as a tooltip.
func BenchmarkRenderTruncated(b *testing.B) {
	for _, tt := range []struct {
		name string
		opts []Option
	}{
		{"off", nil},
		{"on", []Option{WithTooltips(Tooltips{})}},
	} {
		b.Run(tt.name, func(b *testing.B) {
			r := New(append([]Option{WithColors(color.White, color.Black)}, tt.opts...)...)
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				r.ViewSize(80, benchH, benchTable(i%len(benchCells)))
			}
		})
	}
}

// The Drawable benchmarks paint a whole 200×60 terminal from cells kept
// outside the tree, like an application that embeds a terminal emulator. The
// cells are half blocks in true color in a uv.Buffer, with different colors
// in every cell.

// benchCellBuffer returns a w×h buffer of half blocks, colored by a gradient
// that is shifted by frame.
func benchCellBuffer(w, h, frame int) *uv.Buffer {
	buf := uv.NewBuffer(w, h)
	for y := range h {
		for x := range w {
			buf.SetCell(x, y, &uv.Cell{Content: "▀", Width: 1, Style: uv.Style{
				Fg: color.RGBA{R: uint8(x + frame), G: uint8(2 * y), B: uint8(x * y), A: 0xff},
				Bg: color.RGBA{R: uint8(x), G: uint8(2*y + 1 + frame), B: uint8(x + y), A: 0xff},
			}})
		}
	}
	return buf
}

// BenchmarkRenderDrawable draws a full screen buffer as a Drawable, with the
// same buffer every frame and with a different one every frame.
//
// For comparison, it draws the same cells as the string of a View. bloom
// parses such a string, and keeps the result while the string is in use. The
// changing case cycles through more strings than bloom keeps parsed, so each
// frame parses one.
func BenchmarkRenderDrawable(b *testing.B) {
	bufs := [2]*uv.Buffer{benchCellBuffer(benchW, benchH, 0), benchCellBuffer(benchW, benchH, 1)}
	strs := make([]benchView, 32)
	for i := range strs {
		strs[i] = benchView{s: benchCellBuffer(benchW, benchH, i).Render()}
	}
	for _, tt := range []struct {
		name string
		tree func(i int) Child
	}{
		{"drawable unchanged", func(int) Child { return Drawable(bufs[0]) }},
		{"drawable changed", func(i int) Child { return Drawable(bufs[i%2]) }},
		{"view unchanged", func(int) Child { return View(strs[0]) }},
		{"view changed", func(i int) Child { return View(strs[i%len(strs)]) }},
	} {
		b.Run(tt.name, func(b *testing.B) {
			r := New(WithColors(color.White, color.Black))
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				r.ViewSize(benchW, benchH, tt.tree(i))
			}
		})
	}
}

// BenchmarkRenderPixels draws a full screen of pixels, all of which change
// every frame: opaque ones, and ones blended with a background.
func BenchmarkRenderPixels(b *testing.B) {
	for _, tt := range []struct {
		name  string
		alpha uint8
	}{{"opaque", 0xff}, {"blended", 0x80}} {
		b.Run(tt.name, func(b *testing.B) {
			var ramp [256]color.Color
			for i := range ramp {
				ramp[i] = color.NRGBA{R: uint8(i), G: uint8(255 - i), B: uint8(i / 2), A: tt.alpha}
			}
			st := lipgloss.NewStyle().Background(lipgloss.Color("#202040"))
			r := New(WithColors(color.White, color.Black))
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				r.ViewSize(benchW, benchH, Box(st, Pixels(func(x, y, _, _ int) color.Color { return ramp[(x+3*y+i)%len(ramp)] })))
			}
		})
	}
}

// BenchmarkRenderUnchangedDrawable is BenchmarkRenderUnchanged with an extra
// row holding a small Drawable that doesn't change either. bloom can't tell
// whether a Drawable would draw the same cells, so its row is drawn again.
func BenchmarkRenderUnchangedDrawable(b *testing.B) {
	r := New(WithColors(color.White, color.Black))
	tree := Column(Fill(benchTree(3, 0, -1)), Fixed(1, Row(Text("load "), Fixed(20, Drawable(benchCellBuffer(20, 1, 0))))))
	b.ReportAllocs()
	for b.Loop() {
		r.ViewSize(benchW, benchH, tree)
	}
}

// benchScreen is a screen of cells that knows whether they changed.
type benchScreen struct{ *uv.Buffer }

func (s benchScreen) Changed(prev uv.Drawable, area uv.Rectangle) uv.Rectangle {
	if prev == uv.Drawable(s) {
		return uv.Rectangle{}
	}
	return area
}

// BenchmarkRenderLine draws a screen on which only the last line changes,
// beneath the dashboard, or beneath a Drawable with cells in colors of their
// own, which knows that it didn't change or doesn't.
func BenchmarkRenderLine(b *testing.B) {
	buf := benchCellBuffer(benchW, benchH-1, 0)
	for _, tt := range []struct {
		name string
		body Child
	}{
		{"dashboard", benchTree(3, 0, -1)},
		{"drawable", Drawable(buf)},
		{"incremental drawable", Drawable(benchScreen{buf})},
	} {
		b.Run(tt.name, func(b *testing.B) {
			r := New(WithColors(color.White, color.Black))
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				r.ViewSize(benchW, benchH, Column(Fill(tt.body), Text(benchClock[i%len(benchClock)])))
			}
		})
	}
}

// benchClock holds lines that are all different.
var benchClock = func() (out [60]string) {
	for i := range out {
		out[i] = fmt.Sprintf("12:00:%02d", i)
	}
	return out
}()

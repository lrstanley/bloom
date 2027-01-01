// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package hex

import (
	"encoding/binary"
	"errors"
	"slices"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// counted returns n bytes that count up.
func counted(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i)
	}
	return b
}

func TestMove(t *testing.T) {
	t.Parallel()
	// There are 16 bytes to a row, 23 rows in sight, and 5 bytes in the last row.
	const n = 16*99 + 5
	for name, tt := range map[string]struct {
		from int
		keys []string
		want int
	}{
		"right":                  {3, []string{"right", "l"}, 5},
		"left":                   {3, []string{"left", "h"}, 1},
		"left at the start":      {0, []string{"left"}, 0},
		"right at the end":       {n - 1, []string{"right"}, n - 1},
		"right to the next row":  {15, []string{"right"}, 16},
		"down":                   {3, []string{"down", "j"}, 35},
		"up":                     {35, []string{"up", "k"}, 3},
		"up in the first row":    {3, []string{"up"}, 3},
		"down to a shorter row":  {16*98 + 9, []string{"down"}, n - 1},
		"down in the last row":   {16*99 + 2, []string{"down"}, 16*99 + 2},
		"start of the row":       {35, []string{"home"}, 32},
		"end of the row":         {35, []string{"end"}, 47},
		"end of the last row":    {16 * 99, []string{"end"}, n - 1},
		"page down":              {3, []string{"pgdown"}, 23*16 + 3},
		"page down and up":       {3, []string{"pgdown", "pgup"}, 3},
		"half a page down":       {3, []string{"d"}, 12*16 + 3},
		"half a page down, up":   {3, []string{"d", "u"}, 3},
		"page up at the start":   {35, []string{"pgup"}, 3},
		"to the end":             {3, []string{"G"}, n - 1},
		"to the end and back":    {3, []string{"G", "g"}, 0},
		"page down near the end": {16*97 + 3, []string{"pgdown"}, 16*99 + 3},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := plainPage(counted(n))
			p.v.Go(tt.from)
			p.draw()
			p.press(tt.keys...)
			if got := p.v.Offset(); got != tt.want {
				t.Fatalf("the cursor is at %d, want %d", got, tt.want)
			}
			d := &p.v.drawn
			if row := p.v.Offset() / 16; row < d.top/16 || row >= d.top/16+d.rows {
				t.Fatalf("row %d isn't in sight, which are %d from %d", row, d.rows, d.top/16)
			}
			if tt.from != tt.want && len(tt.keys) == 1 {
				if m := last[MoveMsg](t, p); m != (MoveMsg{p.v.ID(), tt.want}) {
					t.Fatalf("sent %v", m)
				}
			} else if tt.from == tt.want && len(tt.keys) == 1 && slices.ContainsFunc(p.got, func(m tea.Msg) bool { _, ok := m.(MoveMsg); return ok }) {
				t.Fatalf("sent %v", p.got)
			}
		})
	}
}

func TestEmpty(t *testing.T) {
	t.Parallel()
	p := plainPage(nil)
	p.has(t, "No data")
	for _, b := range p.v.keys.Get().all() {
		p.press(b...)
	}
	p.v.Inspect(true).Ranges(parts()...).Select(0, 10).Go(5).SetPane(Text)
	if _, _, ok := p.v.Selection(); ok || p.v.Offset() != 0 || p.v.Next() || p.v.Copy() != nil {
		t.Fatal("there's something in no data")
	}
	bloom.Render(40, 20, p.v.Inspector())
	p.v.Empty(bloom.Text("nothing here"))
	p.has(t, "nothing here")
}

// all returns the keys of each binding.
func (km KeyMap) all() (out [][]string) {
	return append(out, km.Right.Keys, km.Down.Keys, km.RowEnd.Keys, km.PageDown.Keys, km.Bottom.Keys, km.SelectDown.Keys,
		km.Select.Keys, km.Text.Keys, km.Find.Keys[:1], km.NextRange.Keys, km.Copy.Keys, km.CopyOffset.Keys, km.Inspect.Keys)
}

func TestSizes(t *testing.T) {
	t.Parallel()
	// Nothing is drawn past the edges, or panics, however little room there is.
	for _, f := range []Format{Hex, Binary} {
		for _, boxed := range []bool{false, true} {
			v := New(elf()).Format(f).Boxed(boxed).Inspect(true).Ruler(true).Title("a.out").Ranges(parts()...)
			v.OpenFind()
			for w := range 130 {
				for _, h := range []int{0, 1, 2, 3, 5, 20} {
					v.Go(w)
					bloom.Render(w, h, v)
					if d := &v.drawn; d.cols > 1 && w > 4 && d.w > w {
						t.Fatalf("%d columns in %d", d.w, w)
					}
				}
			}
		}
	}
}

func TestPlan(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		w, most      int
		format       Format
		cols         int
		offset, text bool
	}{
		{200, 32, Hex, 32, true, true},
		{77, 32, Hex, 16, true, true},
		{76, 32, Hex, 8, true, true},
		{44, 32, Hex, 8, true, true},
		{43, 32, Hex, 4, true, true},
		{27, 32, Hex, 4, false, true},
		{17, 32, Hex, 4, false, false},
		{5, 32, Hex, 2, false, false},
		{1, 32, Hex, 1, false, false},
		{200, 12, Hex, 12, true, true},
		{50, 12, Hex, 8, true, true},
		{80, 32, Binary, 4, true, true},
		{100, 32, Binary, 8, true, true},
	} {
		p := New(counted(100)).Columns(tt.most).Format(tt.format).plan(tt.w)
		if p.cols != tt.cols || p.offset > 0 != tt.offset || p.text >= 0 != tt.text {
			t.Errorf("%d columns: %+v, want %d bytes, offset %v and text %v", tt.w, p, tt.cols, tt.offset, tt.text)
		}
	}
}

// The bytes at the top stay there when rows get longer or shorter.
func TestResize(t *testing.T) {
	t.Parallel()
	p := plainPage(counted(1 << 14))
	p.v.Go(4000)
	p.draw()
	p.v.scroll(100)
	p.draw()
	for _, w := range []int{50, 30, 80, 200, 80} {
		p.w = w
		p.draw()
		if top, cols := p.v.drawn.top, p.v.drawn.cols; 1600 < top || 1600 >= top+2*cols {
			t.Fatalf("with %d to a row, the top is at %d", cols, top)
		}
	}
	p.press("right") // the cursor comes back into sight
	p.has(t, "00000fa0")
}

func TestWheel(t *testing.T) {
	t.Parallel()
	p := plainPage(counted(1 << 10))
	p.mouse(tea.MouseWheelMsg{X: 15, Y: 5, Button: tea.MouseWheelDown})
	if p.v.drawn.top == 0 || p.v.Offset() != 0 {
		t.Fatalf("the top is at %d, and the cursor at %d", p.v.drawn.top, p.v.Offset())
	}
	p.mouse(tea.MouseWheelMsg{X: 15, Y: 5, Button: tea.MouseWheelUp})
	if p.v.drawn.top != 0 {
		t.Fatalf("the top is at %d", p.v.drawn.top)
	}
}

func TestMouse(t *testing.T) {
	t.Parallel()
	p := plainPage(elf())
	p.click(t, "3e") // at 0x12
	if p.v.Offset() != 0x12 || p.v.Pane() != Digits {
		t.Fatalf("at %d in pane %d", p.v.Offset(), p.v.Pane())
	}
	p.click(t, "bloom!")
	if p.v.Offset() != 0x27 || p.v.Pane() != Text {
		t.Fatalf("at %d in pane %d", p.v.Offset(), p.v.Pane())
	}

	// Dragging selects, in both directions, and so does shift.
	x, y := p.find(t, "7f 45")
	p.drag(x+3, y, x+1, y+1)
	if from, to, ok := p.v.Selection(); from != 1 || to != 17 || !ok {
		t.Fatalf("%d to %d are selected", from, to)
	}
	p.drag(x+6, y, x, y)
	if from, to, _ := p.v.Selection(); from != 0 || to != 3 {
		t.Fatalf("%d to %d are selected", from, to)
	}
	at := tea.Mouse{X: x + 12, Y: y, Button: tea.MouseLeft}
	p.mouse(tea.MouseClickMsg(at), tea.MouseReleaseMsg(at))
	if _, _, ok := p.v.Selection(); ok {
		t.Fatal("a click doesn't end the selection")
	}
	at.X, at.Mod = x+18, tea.ModShift
	p.mouse(tea.MouseClickMsg(at), tea.MouseReleaseMsg(at))
	if from, to, _ := p.v.Selection(); from != 4 || to != 7 {
		t.Fatalf("%d to %d are selected", from, to)
	}
}

// Dragging past the last row scrolls.
func TestDragScrolls(t *testing.T) {
	t.Parallel()
	p := plainPage(counted(1 << 12))
	from := tea.Mouse{X: 10, Y: 5, Button: tea.MouseLeft}
	below := tea.Mouse{X: 10, Y: 24, Button: tea.MouseLeft}
	p.mouse(tea.MouseClickMsg(from), tea.MouseMotionMsg(below))
	top := p.v.drawn.top
	below.X++
	p.mouse(tea.MouseMotionMsg(below))
	if top == 0 || p.v.drawn.top <= top {
		t.Fatalf("the top is at %d, then at %d", top, p.v.drawn.top)
	}
}

func TestPanes(t *testing.T) {
	t.Parallel()
	p := plainPage(elf())
	p.press("tab")
	if p.v.Pane() != Text || !p.v.Focused() {
		t.Fatal("tab doesn't go to the text")
	}
	p.press("shift+tab")
	if p.v.Pane() != Digits || !p.v.Focused() {
		t.Fatal("shift+tab doesn't go back")
	}
	p.v.HideText(true)
	p.draw()
	p.press("tab")
	if p.v.Pane() != Digits {
		t.Fatal("the cursor is in a pane that isn't there")
	}
}

func TestSelect(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		keys     []string
		from, to int // 0, 0 for none
	}{
		"right":                 {[]string{"shift+right", "shift+right"}, 20, 23},
		"left":                  {[]string{"shift+left"}, 19, 21},
		"down":                  {[]string{"J"}, 20, 37},
		"ends by moving":        {[]string{"shift+right", "right"}, 0, 0},
		"kept":                  {[]string{"v", "right", "down"}, 20, 38},
		"kept, a byte":          {[]string{"v"}, 20, 21},
		"kept, pressed again":   {[]string{"v", "right", "v"}, 0, 0},
		"cleared":               {[]string{"v", "right", "esc"}, 0, 0},
		"cleared, moved after":  {[]string{"v", "right", "esc", "right"}, 0, 0},
		"past where it started": {[]string{"shift+right", "shift+left", "shift+left"}, 19, 21},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := plainPage(elf())
			p.v.Go(20)
			p.press(tt.keys...)
			from, to, ok := p.v.Selection()
			if from != tt.from || to != tt.to || ok != (tt.to > 0) {
				t.Fatalf("%d to %d are selected, want %d to %d", from, to, tt.from, tt.to)
			}
		})
	}
	v := New(elf()).Select(-5, 1<<20)
	if from, to, _ := v.Selection(); from != 0 || to != len(elf()) {
		t.Fatalf("%d to %d are selected", from, to)
	}
	if _, _, ok := v.Select(5, 5).Selection(); ok {
		t.Fatal("nothing is selected")
	}
}

func TestCopy(t *testing.T) {
	t.Parallel()
	p := plainPage(elf())
	p.press("y")
	p.v.Select(1, 4)
	p.press("y", "Y", "tab", "y", "b", "shift+tab", "y")
	p.v.Base(0x1000).Go(16)
	p.press("Y")
	want := []string{"7f", "45 4c 46", "0x1", "ELF", "01000101 01001100 01000110", "0x1010"}
	if !slices.Equal(p.clip, want) {
		t.Fatalf("copied %q, want %q", p.clip, want)
	}
}

func TestQuery(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		q       Query
		pattern string
		fold    bool
		err     error
	}{
		"text":            {Query{Text: "abc"}, "abc", true, nil},
		"upper case":      {Query{Text: "aBc"}, "aBc", false, nil},
		"case":            {Query{Text: "abc", Case: true}, "abc", false, nil},
		"bytes":           {Query{Text: "7f 45", Bytes: true}, "\x7f\x45", false, nil},
		"joined":          {Query{Text: "7F454c", Bytes: true}, "\x7f\x45\x4c", false, nil},
		"prefixes":        {Query{Text: "0x7f, 0X45", Bytes: true}, "\x7f\x45", false, nil},
		"half a byte":     {Query{Text: "7f 4", Bytes: true}, "\x7f", false, nil},
		"half a prefix":   {Query{Text: "7f 0x", Bytes: true}, "\x7f", false, nil},
		"not hexadecimal": {Query{Text: "7f zz", Bytes: true}, "", false, ErrQuery},
		"empty":           {Query{Bytes: true}, "", false, nil},
	} {
		pattern, fold, err := tt.q.compile()
		if string(pattern) != tt.pattern || fold != tt.fold || !errors.Is(err, tt.err) {
			t.Errorf("%s: got %q, %v, %v", name, pattern, fold, err)
		}
	}
}

func TestSearch(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		data, pattern string
		fold          bool
		want          []int
	}{
		"several":           {"abcab", "ab", false, []int{0, 3}},
		"without overlap":   {"aaaaa", "aa", false, []int{0, 2}},
		"either case":       {"Ab aB AB b", "ab", true, []int{0, 3, 6}},
		"no letter first":   {"1A 1a 1b", "1a", true, []int{0, 3}},
		"at the end":        {"xxab", "ab", true, []int{2}},
		"cut at the end":    {"xxa", "ab", true, nil},
		"longer than it is": {"a", "abc", true, nil},
		"nothing":           {"abc", "", false, nil},
		"not ascii":         {"caf\u00e9 CAF\u00e9", "caf\u00e9", true, []int{0, 6}},
	} {
		s := search{pattern: []byte(tt.pattern), fold: tt.fold}
		s.find([]byte(tt.data))
		if !slices.Equal(s.found, tt.want) {
			t.Errorf("%s: found %v, want %v", name, s.found, tt.want)
		}
	}
	// There's an end to how many there are.
	s := search{pattern: []byte{0}}
	s.find(make([]byte, 2*maxMatches))
	if len(s.found) != maxMatches {
		t.Errorf("found %d", len(s.found))
	}
}

func FuzzFold(f *testing.F) {
	f.Add([]byte("Hello"), []byte("LL"))
	f.Fuzz(func(t *testing.T, data, pattern []byte) {
		lower := func(b []byte) []byte {
			b = slices.Clone(b)
			for i, c := range b {
				if c >= 'A' && c <= 'Z' {
					b[i] += 'a' - 'A'
				}
			}
			return b
		}
		if pattern = lower(pattern); len(pattern) == 0 {
			return
		}
		got, want := search{pattern: pattern, fold: true}, search{pattern: pattern}
		got.find(data)
		want.find(lower(data))
		if !slices.Equal(got.found, want.found) {
			t.Fatalf("%q in %q: %d, want %d", pattern, data, got.found, want.found)
		}
	})
}

// While the find bar is typed in, tab goes to what's next in the program.
func TestFindTab(t *testing.T) {
	t.Parallel()
	p := plainPage(elf())
	p.press("/", "tab")
	if p.v.Pane() != Digits {
		t.Fatal("tab went to the text")
	}
	p.press("esc", "tab")
	if p.v.Pane() != Text {
		t.Fatal("tab didn't go to the text")
	}
}

func TestFindBar(t *testing.T) {
	t.Parallel()
	p := plainPage(elf())
	p.press("/")
	p.has(t, "find bytes")
	p.press("0", "1", "space", "0", "1")
	p.has(t, "1 of ")
	if p.v.Offset() != 5 || !p.v.Finding() {
		t.Fatalf("the cursor is at %d", p.v.Offset())
	}
	// As the query gets longer, it's looked for from where the bar was opened.
	p.press("backspace", "backspace", "backspace")
	if p.v.Offset() != 5 {
		t.Fatalf("the cursor is at %d", p.v.Offset())
	}
	p.press("z")
	p.has(t, "invalid")
	p.press("backspace", "enter")
	if p.v.Finding() || !p.v.FindOpen() {
		t.Fatal("enter doesn't leave the bar")
	}
	p.press("n")
	if p.v.Offset() != 6 {
		t.Fatalf("n goes to %d", p.v.Offset())
	}
	p.press("N", "N") // around the start
	if at, total := p.v.Matches(); at != total || total < 3 {
		t.Fatalf("at match %d of %d", at, total)
	}
	p.press("esc")
	if _, total := p.v.Matches(); p.v.FindOpen() || total != 0 {
		t.Fatal("esc doesn't end the search")
	}

	// From the text, it looks for text.
	p.v.Go(0)
	p.press("tab", "/", "h", "e", "l", "l", "o")
	p.has(t, "1 of 2")
	p.press("down")
	p.has(t, "2 of 2")
	p.press("alt+c")
	p.has(t, "1 of 1")
	p.press("alt+x")
	p.has(t, "invalid")
	p.press("esc")
	p.hasNot(t, "invalid")
}

func TestPaste(t *testing.T) {
	t.Parallel()
	p := plainPage(elf())
	p.press("/")
	p.take(tea.PasteMsg{Content: "62 6c 6f"})
	if p.v.Offset() != 0x27 {
		t.Fatalf("the cursor is at %d", p.v.Offset())
	}
}

func TestRanges(t *testing.T) {
	t.Parallel()
	p := plainPage(elf())
	p.v.Ranges(append(parts(), Range{From: 9, To: 9}, Range{From: 1 << 20, To: 1 << 21})...)
	if r, ok := p.v.RangeAt(2); !ok || r.Label != "magic" {
		t.Fatalf("got %v", r)
	}
	if r, ok := p.v.RangeAt(10); !ok || r.Label != "ident" {
		t.Fatalf("got %v", r)
	}
	if _, ok := p.v.RangeAt(16); ok {
		t.Fatal("there's no range there")
	}
	p.has(t, "magic · 0x0")
	for _, tt := range []struct {
		key  string
		want int
	}{{"]", 24}, {"]", 0}, {"[", 24}, {"[", 0}} {
		p.press(tt.key)
		if p.v.Offset() != tt.want {
			t.Fatalf("%s goes to %d, want %d", tt.key, p.v.Offset(), tt.want)
		}
	}
}

func TestRangeOfSelection(t *testing.T) {
	t.Parallel()
	p := plainPage(elf())
	p.v.Title("a.out").Ranges(parts()...).Select(2, 30)
	p.has(t, "magic · 28 bytes from 0x2")
	p.v.Select(24, 25)
	p.has(t, "entry · 1 byte from 0x18")
}

func TestInspector(t *testing.T) {
	t.Parallel()
	data := []byte{0xfe, 0xff, 0xff, 0xff, 0, 0, 0x80, 0x3f, 0xe2, 0x82, 0xac}
	values := func(v *View) map[string]string {
		out := map[string]string{}
		for line := range strings.SplitSeq(ansi.Strip(bloom.Render(40, 20, v.Inspector())), "\n") {
			if f := strings.Fields(line); len(f) > 1 {
				out[f[0]] = strings.Join(f[1:], " ")
			}
		}
		return out
	}
	v := New(data)
	check := func(want map[string]string) {
		t.Helper()
		got := values(v)
		for k, s := range want {
			if got[k] != s {
				t.Errorf("at %d, %s is %q, want %q", v.Offset(), k, got[k], s)
			}
		}
	}
	check(map[string]string{
		"Inspector": "little endian", "u8": "254", "i8": "-2", "u16": "65534", "i16": "-2", "u32": "4294967294", "i32": "-2",
		"u64": "4575657225703391230", "bits": "1111 1110", "char": "—",
	})
	v.BigEndian(true)
	check(map[string]string{"Inspector": "big endian", "u16": "65279", "i16": "-257"})
	v.BigEndian(false).Go(4)
	check(map[string]string{"f32": "1", "u64": "—", "char": `'\x00'`})
	v.Go(8)
	check(map[string]string{"char": "'€'", "u32": "—"})
	v.Select(4, 8) // what's at the start of the selection
	check(map[string]string{"offset": "0x4", "f32": "1"})
	v.SetData([]byte{1, 2, 3, 4, 5})
	check(map[string]string{"u8": "5"})

	if got := DefaultFields()[8].Read([]byte{0, 0, 0xc0, 0x7f}, binary.LittleEndian); got != "NaN" {
		t.Errorf("got %q", got)
	}
}

func TestInspectorMouse(t *testing.T) {
	t.Parallel()
	p := plainPage(elf())
	p.v.Inspect(true).Go(18)
	p.click(t, "little endian")
	p.has(t, "big endian")
	p.click(t, "15872")
	if !slices.Equal(p.clip, []string{"15872"}) {
		t.Fatalf("copied %q", p.clip)
	}
	p.press("right") // the view still has the keys
	if p.v.Offset() != 19 {
		t.Fatalf("the cursor is at %d", p.v.Offset())
	}
	p.press("i")
	p.hasNot(t, "Inspector")
}

func TestKeys(t *testing.T) {
	t.Parallel()
	p := plainPage(elf())
	p.has(t, "7f 45 4c 46")
	for _, want := range []string{"7f45 4c46", "7f454c46 02010100", "7f454c4602010100  0000", "7f 45 4c 46"} {
		p.press("w")
		p.has(t, want)
	}
	p.press("b")
	p.has(t, "01111111 01000101")
	p.press("b", "e")
	if !p.v.IsBigEndian() {
		t.Fatal("e doesn't switch the order")
	}
}

func TestSetData(t *testing.T) {
	t.Parallel()
	p := plainPage(elf())
	_ = p.v.Find(Query{Text: "hello"})
	p.v.Go(200)
	p.v.SetData([]byte("hello"))
	p.has(t, "68 65 6c 6c 6f")
	if _, total := p.v.Matches(); total != 1 || p.v.Offset() != 4 {
		t.Fatalf("there are %d matches, and the cursor is at %d", total, p.v.Offset())
	}
}

// The button that comes up after a click isn't a drag.
func TestClickRuler(t *testing.T) {
	t.Parallel()
	p := plainPage(counted(4000))
	p.v.Ruler(true).Go(2000)
	p.draw()
	top := p.v.drawn.top
	p.drag(20, 1, 20, 1) // below the title
	if _, _, ok := p.v.Selection(); ok || p.v.drawn.top != top {
		t.Fatalf("a click selected bytes, or scrolled from %d to %d", top, p.v.drawn.top)
	}
}

// A terminal may not report where the pointer went before the button came up.
func TestDragWithoutMotion(t *testing.T) {
	t.Parallel()
	p := plainPage(elf())
	from, to := tea.Mouse{X: 10, Y: 1, Button: tea.MouseLeft}, tea.Mouse{X: 16, Y: 1, Button: tea.MouseLeft}
	p.mouse(tea.MouseClickMsg(from), tea.MouseReleaseMsg(to))
	if a, b, ok := p.v.Selection(); !ok || a != 0 || b != 3 {
		t.Fatalf("selected %d to %d, %v", a, b, ok)
	}
}

// Past the edge, dragging scrolls by a row for each time the pointer moves, and not as the
// button comes up.
func TestDragPastEdge(t *testing.T) {
	t.Parallel()
	p := plainPage(counted(4000))
	p.v.Ruler(true).Go(2000)
	p.draw()
	top, cols := p.v.drawn.top, p.v.drawn.cols
	p.drag(20, 5, 20, 0)
	if p.v.drawn.top != top-cols {
		t.Fatalf("scrolled from %d to %d", top, p.v.drawn.top)
	}
}

// Without room for the characters, the cursor is among the digits.
func TestNarrowPane(t *testing.T) {
	t.Parallel()
	p := plainPage(elf())
	p.press("tab")
	p.w = 14
	p.draw()
	p.press("y")
	if p.v.Pane() != Digits || p.clip[0] != "7f" {
		t.Fatalf("copied %q from pane %d", p.clip, p.v.Pane())
	}
	p.w = 80
	p.draw()
	if p.v.Pane() != Text {
		t.Fatal("the cursor isn't back in the text")
	}
}

func TestBaseInspected(t *testing.T) {
	t.Parallel()
	p := plainPage(elf())
	p.v.Inspect(true).HideTitle(true)
	p.draw()
	p.v.Base(0x1000)
	p.has(t, "offset  0x1000")
}

// What the program says is never sent to the terminal as it is, and neither is the data.
func TestSafe(t *testing.T) {
	t.Parallel()
	v := New([]byte("\x1b]0;x\x07\x9b31m")).Title("a\x1b[2Jb").Ranges(Range{To: 9, Label: "c\x1b[2J\u202ed", Tone: style.Info}).
		Inspect(true).Boxed(true)
	if s := bloom.Render(100, 20, v); strings.Contains(s, "\x1b[2J") || strings.Contains(s, "\x1b]0") || strings.ContainsAny(s, "\u009b\u202e") {
		t.Fatalf("got %q", s)
	}
}

func TestHandleKey(t *testing.T) {
	t.Parallel()
	v := New(elf())
	r := bloom.New()
	r.Render(80, 24, v)
	if _, used := v.HandleKey(tea.KeyPressMsg{Code: tea.KeyRight}, r.Frame()); !used || v.Offset() != 1 {
		t.Fatal("the key wasn't used")
	}
	if _, used := v.HandleKey(tea.KeyPressMsg{Code: tea.KeyF5}, r.Frame()); used {
		t.Fatal("the key was used")
	}
	v.Blur()
	if _, used := v.HandleKey(tea.KeyPressMsg{Code: tea.KeyRight}, r.Frame()); used {
		t.Fatal("a view without focus used a key")
	}
}

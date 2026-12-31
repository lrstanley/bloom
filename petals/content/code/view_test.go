// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package code

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
)

func mustMatch(s string) *regexp.Regexp { return regexp.MustCompile(s) }

func TestTextRoundTrips(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		text  string
		lines []string
		crlf  bool
	}{
		"empty":         {"", nil, false},
		"a newline":     {"\n", []string{""}, false},
		"no newline":    {"a\nb", []string{"a", "b"}, false},
		"dos":           {"a\r\nb\r\n", []string{"a", "b"}, true},
		"dos, no end":   {"a\r\nb", []string{"a", "b"}, true},
		"mixed":         {"a\r\nb\n", []string{"a\r", "b"}, false},
		"a lone return": {"a\rb\r\n", []string{"a\rb"}, true},
		"escapes":       {"\x1b[31mred\x1b[m\x00\n", []string{"\x1b[31mred\x1b[m\x00"}, false},
		"not UTF-8":     {"caf\xe9\n\xff", []string{"caf\xe9", "\xff"}, false},
	} {
		v := New(tc.text)
		var lines []string
		for i := range v.Buffer().Len() {
			lines = append(lines, v.Buffer().Text(i))
		}
		if v.Text() != tc.text || !slices.Equal(lines, tc.lines) || v.CRLF() != tc.crlf {
			t.Errorf("%s: got %q, of the lines %q, dos %v", name, v.Text(), lines, v.CRLF())
		}
	}
	v := New("a\r\nb").SetCRLF(false).SetFinalNewline(true)
	if v.Text() != "a\nb\n" {
		t.Errorf("converted to %q", v.Text())
	}
}

func TestGutters(t *testing.T) {
	t.Parallel()
	p := newPage(terminals()["nocolor"], 40, 6, src)
	p.v.HideScrollbar(true).FirstLine(98).
		Bars(func(line int) Bar { return []Bar{Covered, NoBar, Uncovered}[line%3] })
	want := strings.Join([]string{
		" 98 │ package main",
		" 99",
		"100 ┃ import \"fmt\"",
		"101 │",
		"102   /* greet says hello,",
		"103 ┃    unless there's no one there. *",
	}, "\n")
	if got := strings.Join(p.rows(), "\n"); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	sel := bloom.Range{Anchor: bloom.Pos{Line: 2}, Head: bloom.Pos{Line: 2}}
	p.v.Bars().Numbers(Relative).Caret(&sel, nil)
	var numbers []string
	for _, r := range p.rows() {
		numbers = append(numbers, strings.Fields(r)[0])
	}
	if want := []string{"2", "1", "100", "1", "2", "3"}; !slices.Equal(numbers, want) {
		t.Errorf("numbered %v, want %v", numbers, want)
	}
	if got := p.v.Numbers(NoNumbers); got.numbers != NoNumbers || p.rows()[0] != "package main" {
		t.Errorf("without numbers: %q", p.rows()[0])
	}
}

func TestClickNumbers(t *testing.T) {
	t.Parallel()
	p := newPage(terminals()["nocolor"], 40, 10, src)
	var copied string
	p.v.OnCopy(func(s string) tea.Cmd { copied = s; return nil })
	p.draw()
	p.click(1, 2, 0)
	if msg := p.sent(t); msg != (LinesMsg{ID: p.v.ID(), From: 2, To: 2}) {
		t.Errorf("got %+v", msg)
	}
	p.click(0, 0, tea.ModShift)
	if msg := p.sent(t); msg != (LinesMsg{ID: p.v.ID(), From: 0, To: 2}) {
		t.Errorf("with shift: got %+v", msg)
	}
	p.press("y")
	if want := "package main\n\nimport \"fmt\"\n"; copied != want {
		t.Errorf("copied %q, want %q", copied, want)
	}
	p.press("esc", "y")
	if copied != src {
		t.Errorf("without a selection, copied %q", copied)
	}
	p.v.SelectLines(2, 0).SetCRLF(true)
	p.press("y")
	if want := "package main\r\n\r\nimport \"fmt\"\r\n"; copied != want {
		t.Errorf("copied %q, want %q", copied, want)
	}
	// A click on the text doesn't select a line.
	n := len(p.got)
	p.click(10, 2, 0)
	if !p.v.Selection().Empty() || slices.ContainsFunc(p.got[n:], func(m tea.Msg) bool { _, ok := m.(LinesMsg); return ok }) {
		t.Errorf("a click on the text selected %v", p.v.Selection())
	}
}

func TestKeysScroll(t *testing.T) {
	t.Parallel()
	p := newPage(terminals()["nocolor"], 30, 5, strings.Repeat(src, 4))
	p.draw()
	for _, tc := range []struct {
		key  string
		want bloom.ViewportPos
	}{
		{"j", bloom.ViewportPos{Line: 1}},
		{"down", bloom.ViewportPos{Line: 2}},
		{"k", bloom.ViewportPos{Line: 1}},
		{"pgdown", bloom.ViewportPos{Line: 6}},
		{"b", bloom.ViewportPos{Line: 1}},
		{"l", bloom.ViewportPos{Line: 1, X: 4}},
		{"h", bloom.ViewportPos{Line: 1}},
		{"G", bloom.ViewportPos{Line: 51}},
		{"g", bloom.ViewportPos{}},
	} {
		p.press(tc.key)
		if p.v.Pos() != tc.want {
			t.Errorf("%s: at %v, want %v", tc.key, p.v.Pos(), tc.want)
		}
	}
	p.press("w")
	if !p.v.Wraps() {
		t.Error("w didn't wrap")
	}
	p.v.HideScrollbar(true)
	p.press("s")
	if got := p.rows()[0]; !strings.HasSuffix(got, "package·main¬") {
		t.Errorf("s shows %q", got)
	}
}

func TestSearchKeys(t *testing.T) {
	t.Parallel()
	p := newPage(terminals()["truecolor"], 50, 4, src)
	p.v.Search(mustMatch(`no|nil`))
	p.draw()
	var got []int
	for range 4 {
		p.press("n")
		m, _ := p.v.Match()
		got = append(got, m.Line)
	}
	p.press("N")
	m, _ := p.v.Match()
	if got = append(got, m.Line); !slices.Equal(got, []int{5, 8, 12, 5, 12}) {
		t.Errorf("went to the lines %v", got)
	}
	if at, n := p.v.Matches(); at != 3 || n != 3 {
		t.Errorf("at %d of %d", at, n)
	}
	if !strings.Contains(plain(p.draw()), "return nil") {
		t.Error("the match isn't in sight")
	}
	p.press("esc")
	if p.v.search.re != nil {
		t.Error("esc didn't end the search")
	}
	if v := New("a").Search(mustMatch("x")); v.Next(bloom.Pos{}, nil) {
		t.Error("found what isn't there")
	}
}

func TestFindBar(t *testing.T) {
	t.Parallel()
	p := newPage(terminals()["truecolor"], 60, 8, src)
	p.draw()
	bar := func() string { rows := p.rows(); return strings.TrimSpace(rows[len(rows)-1]) }
	at := func(want int, says string) {
		t.Helper()
		m, ok := p.v.Match()
		if !ok || m.Line != want || !strings.Contains(bar(), says) {
			t.Errorf("at line %d (%v), want %d; the bar is %q, want %q", m.Line, ok, want, bar(), says)
		}
	}
	p.press("/", "n", "o")
	at(5, "/ no") // the first letters already go there
	if !strings.Contains(bar(), "1 of 2") {
		t.Errorf("the bar is %q", bar())
	}
	p.press("down")
	at(8, "2 of 2")
	p.press("alt+w")
	at(5, "1 of 2") // from where the bar was opened
	p.press("alt+c", "backspace", "backspace", "N", "o")
	if _, ok := p.v.Match(); ok || !strings.Contains(bar(), "no matches") {
		t.Errorf("found %q", bar())
	}
	p.press("alt+w", "alt+c", "backspace", "backspace", "g", "r", "(")
	if p.v.find.err != nil {
		t.Error("the text was taken as a regular expression")
	}
	p.press("alt+r")
	if !strings.Contains(bar(), "invalid") {
		t.Errorf("the bar is %q", bar())
	}
	p.press("backspace")
	at(4, "1 of 2")
	p.press("enter", "n") // which goes on in the view
	at(6, "2 of 2")
	if p.v.Finding() || !p.v.FindOpen() {
		t.Error("enter didn't leave the bar")
	}
	p.press("esc")
	if p.v.FindOpen() || p.v.search.re != nil {
		t.Error("esc didn't end the search")
	}
	p.v.Select(bloom.Range{Anchor: bloom.Pos{Line: 6, Col: 5}, Head: bloom.Pos{Line: 6, Col: 10}})
	p.press("/")
	if q := p.v.Query(); q.Text != "greet" || q.Regexp {
		t.Errorf("looks for %+v, not for what's selected", q)
	}
	p.focus.Clear()
	p.press("x")
	if q := p.v.Query(); q.Text != "greet" {
		t.Errorf("typed %q without the focus", q.Text)
	}
}

func TestDiagnostics(t *testing.T) {
	t.Parallel()
	p := newPage(terminals()["truecolor"], 70, 16, src)
	p.v.Diagnostics(problems()...)
	p.draw()
	p.press("]")
	if h := p.v.Selection().Head; h != (bloom.Pos{Line: 2, Col: 7}) {
		t.Errorf("] went to %v", h)
	}
	p.press("]", "]", "]", "[")
	if h := p.v.Selection().Head; h != (bloom.Pos{Line: 8, Col: 9}) {
		t.Errorf("and then to %v", h)
	}
	rows := p.rows()
	if !strings.HasPrefix(rows[8], "✗") || !strings.HasSuffix(rows[8], "■ undefined: errors") {
		t.Errorf("the error is drawn as %q", rows[8])
	}
	// They move with the text.
	p.v.Buffer().Insert(bloom.Pos{}, "// new\n// lines\n")
	p.v.Buffer().Insert(bloom.Pos{Line: 10}, "\t")
	if d := p.v.Problems()[2]; d.From != (bloom.Pos{Line: 10, Col: 10}) || d.To != (bloom.Pos{Line: 10, Col: 16}) {
		t.Errorf("the error moved to %v-%v", d.From, d.To)
	}
	scr := uv.NewScreenBuffer(70, 16)
	uv.NewStyledString(p.draw()).Draw(scr, scr.Bounds())
	c := scr.CellAt(strings.Index(p.rows()[10], "errors")-len("✗")+1, 10)
	if c.Style.Underline != uv.UnderlineCurly || !colorIs(c.Style.UnderlineColor, p.v.styles.Get().SignStyles[style.Danger].GetForeground()) {
		t.Errorf("%q has the underline %v in %v", c.Content, c.Style.Underline, c.Style.UnderlineColor)
	}
	p.v.Messages(NoMessages)
	if strings.Contains(plain(p.draw()), "undefined") {
		t.Error("the message is still there")
	}
}

func TestPair(t *testing.T) {
	t.Parallel()
	v := New("f(a[1], \")\") {\n\t// }\n\tg(\"(x)\")\n}\n)").Highlighter(&words{})
	for from, want := range map[bloom.Pos]bloom.Pos{
		{Line: 0, Col: 1}:  {Line: 0, Col: 11},
		{Line: 0, Col: 11}: {Line: 0, Col: 1},
		{Line: 0, Col: 3}:  {Line: 0, Col: 5},
		{Line: 2, Col: 4}:  {Line: 2, Col: 6}, // both in the string
	} {
		if got, ok := v.Pair(from); !ok || got != want {
			t.Errorf("the pair of %v is %v, %v, want %v", from, got, ok, want)
		}
	}
	for _, p := range []bloom.Pos{{Line: 0, Col: 0}, {Line: 0, Col: 9}, {Line: 4, Col: 0}, {Line: 9, Col: 9}} {
		if got, ok := v.Pair(p); ok {
			t.Errorf("%v has the pair %v", p, got)
		}
	}
}

func TestIndent(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		text, unit string
	}{
		"none":   {"a\nb", "\t"},
		"tabs":   {src, "\t"},
		"two":    {"a:\n  b:\n    c\n  d\n", "  "},
		"four":   {"def f():\n    if x:\n        y\n    z\n", "    "},
		"prose":  {"/*\n * a\n * b\n */\n", "\t"},
		"mostly": {"f {\n\tx\n\ty\n  z\n\ta\n}", "\t"},
	} {
		if unit, _ := Indent(New(tc.text).Buffer()); unit != tc.unit {
			t.Errorf("%s: got %q, want %q", name, unit, tc.unit)
		}
	}
}

func TestHighlightedLinesMove(t *testing.T) {
	t.Parallel()
	v := New(src).HighlightLines(Lines{From: 3, To: 5, Tone: style.Info})
	v.Buffer().Insert(bloom.Pos{Line: 1}, "\n\n")
	v.Buffer().Insert(bloom.Pos{Line: 6}, "\n")
	v.sync()
	if v.lines[0] != (Lines{From: 5, To: 8, Tone: style.Info}) {
		t.Errorf("they moved to %+v", v.lines[0])
	}
}

func TestFocus(t *testing.T) {
	t.Parallel()
	v := New(src)
	v.Blur()
	if v.Focused() {
		t.Error("focused after Blur")
	}
	if _, used := v.HandleKey(tea.KeyPressMsg{Code: 'j', Text: "j"}, nil); used {
		t.Error("a key was used without focus")
	}
	v.Focus()
	if _, used := v.HandleKey(tea.KeyPressMsg{Code: 'w', Text: "w"}, nil); !used || !v.Wraps() {
		t.Error("a key wasn't used with focus")
	}
}

// TestNeedle checks that looking for the text of a query first misses no match.
func TestNeedle(t *testing.T) {
	t.Parallel()
	lines := []string{"", "go", "a GOod one", "Go", "g", "o go", "og", "ka", "\u212aa", "\u017fo", "SO", "so", "caf\u00e9", "CAF\u00c9", "a.b", "axb", "gog go"}
	v := New(strings.Join(lines, "\n"))
	for _, q := range []Query{{Text: "go"}, {Text: "Go"}, {Text: "go", Case: true}, {Text: "go", Word: true}, {Text: "ka"}, {Text: "so"}, {Text: "caf\u00e9"}, {Text: "a.b"}, {Text: "a.b", Regexp: true}} {
		if err := v.Find(q, nil); err != nil {
			t.Fatal(err)
		}
		got := slices.Clone(v.search.found)
		re, _ := q.Compile()
		v.Search(re)
		if !slices.Equal(got, v.search.found) || len(got) == 0 {
			t.Errorf("%+v is at %v, want %v", q, got, v.search.found)
		}
	}
}

func TestSelectedOn(t *testing.T) {
	t.Parallel()
	const lines = 1000
	p := newPage(terminals()["truecolor"], 40, 10, strings.Repeat("some text\n", lines))
	plain := p.draw()
	on := func(line int) bloom.Range {
		return bloom.Range{Anchor: bloom.Pos{Line: line, Col: 2}, Head: bloom.Pos{Line: line, Col: 6}}
	}
	all := make([]bloom.Range, 0, lines)
	for l := range lines {
		all = append(all, on(l))
	}
	p.v.Selected(all...)
	want := p.draw()
	if want == plain {
		t.Fatal("the ranges aren't drawn")
	}

	asked := map[int]bool{}
	p.v.SelectedOn(func(line int) []bloom.Range {
		asked[line] = true
		return []bloom.Range{on(line)}
	})
	if got := p.draw(); got != want {
		t.Errorf("got\n%s\nwant what Selected draws:\n%s", got, want)
	}
	if len(asked) == 0 || len(asked) > 20 {
		t.Errorf("asked for %d lines, want only those in sight", len(asked))
	}

	p.v.SelectedOn(nil)
	if got := p.draw(); got != plain {
		t.Errorf("the ranges are still drawn:\n%s", got)
	}
}

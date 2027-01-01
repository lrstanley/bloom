// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package markdown

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/content/code"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// screen draws a node in a Root, and keeps what the view does.
type screen struct {
	t      *testing.T
	r      *bloom.Root
	node   bloom.Child
	w, h   int
	copied []string
	links  []LinkMsg
}

func show(t *testing.T, v *View, w, h int, opts ...bloom.Option) *screen {
	t.Helper()
	s := &screen{t: t, r: bloom.New(opts...), node: v, w: w, h: h}
	v.OnCopy(func(text string) tea.Cmd { s.copied = append(s.copied, text); return nil })
	v.OnLink(func(l LinkMsg) tea.Cmd { s.links = append(s.links, l); return nil })
	s.draw()
	return s
}

func (s *screen) draw() string { return ansi.Strip(s.r.Render(s.w, s.h, s.node)) }

func (s *screen) key(names ...string) string {
	s.t.Helper()
	for _, name := range names {
		k := tea.KeyPressMsg{}
		switch name {
		case "enter":
			k.Code = tea.KeyEnter
		case "esc":
			k.Code = tea.KeyEscape
		case "down":
			k.Code = tea.KeyDown
		case "up":
			k.Code = tea.KeyUp
		case "tab":
			k.Code = tea.KeyTab
		case "end":
			k.Code = tea.KeyEnd
		default:
			k.Code, _ = utf8.DecodeRuneInString(name)
			k.Text = name
		}
		s.r.Update(k)
		s.draw()
	}
	return s.draw()
}

// find returns where text is on the screen.
func (s *screen) find(text string) (x, y int) {
	s.t.Helper()
	for y, line := range strings.Split(s.draw(), "\n") {
		if before, _, ok := strings.Cut(line, text); ok {
			return ansi.StringWidth(before), y
		}
	}
	s.t.Fatalf("%q isn't on the screen:\n%s", text, s.draw())
	return 0, 0
}

func (s *screen) click(text string) string {
	s.t.Helper()
	x, y := s.find(text)
	s.r.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	s.draw()
	s.r.Update(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
	return s.draw()
}

func (s *screen) drag(x0, y0, x1, y1 int) string {
	s.r.Update(tea.MouseClickMsg{X: x0, Y: y0, Button: tea.MouseLeft})
	s.r.Update(tea.MouseMotionMsg{X: x1, Y: y1, Button: tea.MouseLeft})
	s.draw()
	s.r.Update(tea.MouseReleaseMsg{X: x1, Y: y1, Button: tea.MouseLeft})
	s.draw()
	text, _ := s.r.Selection()
	return text
}

func guide(t testing.TB) string {
	t.Helper()
	b, err := os.ReadFile("testdata/guide.md")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// sections returns a document of n sections, each with as many paragraphs.
func sections(n, paragraphs int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "## Section %d\n\n", i)
		for j := range paragraphs {
			fmt.Fprintf(&b, "Text %d.%d is here.\n\n", i, j)
		}
	}
	return b.String()
}

func trimmed(s string) string {
	lines := strings.Split(ansi.Strip(s), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

func TestBlocks(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct{ in, want string }{
		"paragraphs":    {"one\ntwo\n\nthree", "one two\n\nthree"},
		"hard break":    {"one\\\ntwo", "one\ntwo"},
		"escapes":       {`\*not\* &amp; \&amp; 5 &lt; 6`, "*not* & &amp; 5 < 6"},
		"bullets":       {"- a\n- b\n  - c\n    - d\n- e", "• a\n• b\n  ◦ c\n    ▪ d\n• e"},
		"loose":         {"- a\n\n- b", "• a\n\n• b"},
		"numbers":       {"9. a\n10. b", " 9. a\n10. b"},
		"empty item":    {"- a\n-\n- b", "• a\n•\n• b"},
		"item of parts": {"- a\n\n  b\n- c", "• a\n\n  b\n\n• c"},
		"wrapped item":  {"- a long line that has to wrap", "• a long line that\n  has to wrap"},
		"tasks":         {"- [x] a\n- [ ] b", "☑ a\n☐ b"},
		"quote":         {"> a\n>\n> b\n\nc", "▎ a\n▎\n▎ b\n\nc"},
		"quotes":        {"> a\n> > b", "▎ a\n▎\n▎ ▎ b"},
		"list in quote": {"> - a\n> - b", "▎ • a\n▎ • b"},
		"note":          {"> [!NOTE]\n> text", "▎ ℹ Note\n▎ text"},
		"no note":       {"> [!OTHER]\n> text", "▎ [!OTHER] text"},
		"divider":       {"a\n\n---\n\nb", "a\n\n────────────────────\n\nb"},
		"code":          {"```go\na\tb\n\n\tc\n```", "┆ go            copy\n┆ a   b\n┆\n┆     c"},
		"plain code":    {"```\na\n```", "┆ a             copy"},
		"empty code":    {"```\n```", "┆               copy"},
		"code in item":  {"- a\n  ```\n  b\n  ```", "• a\n\n  ┆ b           copy"},
		"images":        {"![a cat](cat.png) ![](dir/dog.png)", "▣ a cat ▣ dog.png"},
		"html":          {"<p align=center>a<br>b</p>\n<!-- no -->\n<h2>c &amp; d</h2>", "a\nb\n\n## c & d"},
		"html link":     {`<a href="x">a</a> <kbd>b</kbd>`, "a b"},
		"scripts":       {"<script>\nalert(1)\n</script>\n\na", "a"},
		"front matter":  {"---\ntitle: x\n---\na", "a"},
		"not matter":    {"---\n\na", "────────────────────\n\na"},
		"escape codes":  {"a\x1b[31mb &#27;[2J", "a␛[31mb ␛[2J"},
		"crlf":          {"a\r\nb\r\n\r\nc", "a b\n\nc"},
		"nothing":       {"", ""},
		"footnote":      {"a[^x]\n\n[^x]: b", "a[1]\n\n────────────────────\n\n1. b"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := trimmed(bloom.Render(20, 0, New(tt.in).HideScrollbar(true)))
			if got != tt.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}

func TestDeepNesting(t *testing.T) {
	t.Parallel()

	for _, in := range []string{strings.Repeat("> ", 300) + "deep", strings.Repeat("- ", 80) + "deep"} {
		for _, w := range []int{1, 5, 40} {
			got := ansi.Strip(bloom.Render(w, 0, New(in)))
			if w == 40 && !strings.Contains(got, "deep") {
				t.Errorf("the text isn't there:\n%s", got)
			}
		}
	}
}

func TestTables(t *testing.T) {
	t.Parallel()

	const in = "| Name | About |\n|:--|--:|\n| `a` | some words that wrap |\n| b | [link](x) |"
	want := " Name         About\n────────────────────\n a       some words\n          that wrap\n b             link"
	if got := trimmed(bloom.Render(20, 0, New(in).HideScrollbar(true))); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}

	// Without room for the columns, each row is a card.
	want = "Name: a\nAbout: some\nwords that\nwrap\n\nName: b\nAbout: link"
	if got := trimmed(bloom.Render(11, 0, New(in).HideScrollbar(true))); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestHeadings(t *testing.T) {
	t.Parallel()

	v := New("# Hello, World!\n## `go` *test*\n## Übung 1\n## Hello World\n## Hello World\n## Hello World 1\n## !!!")
	var got []string
	for _, h := range v.Headings() {
		got = append(got, fmt.Sprintf("%d %s #%s", h.Level, h.Text, h.ID))
	}
	want := []string{
		"1 Hello, World! #hello-world", "2 go test #go-test", "2 Übung 1 #übung-1", "2 Hello World #hello-world-1",
		"2 Hello World #hello-world-2", "2 Hello World 1 #hello-world-1-1", "2 !!! #section",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestScroll(t *testing.T) {
	t.Parallel()

	v := New(sections(20, 3))
	s := show(t, v, 40, 10)
	top := func() string { return strings.TrimSpace(strings.Split(s.draw(), "\n")[0]) }
	s.key("j", "j")
	if !strings.HasPrefix(top(), "Text 0.0") {
		t.Errorf("after two lines down, the top is %q", top())
	}
	s.key("G")
	if !v.AtEnd() || v.Percent() != 100 {
		t.Errorf("at the end: %v, %d%%", v.AtEnd(), v.Percent())
	}
	s.key("k")
	if v.AtEnd() || v.top() != v.most()-1 {
		t.Errorf("a line up from the end is %d of %d", v.top(), v.most())
	}
	s.key("g")
	if v.top() != 0 {
		t.Errorf("the start is at %d", v.top())
	}
	s.r.Update(tea.MouseWheelMsg{X: 5, Y: 5, Button: tea.MouseWheelDown})
	if v.top() != bloom.DefaultWheelStep {
		t.Errorf("the wheel scrolled to %d", v.top())
	}

	// Another width keeps the place.
	v.GoTo("section-7")
	s.w = 14
	s.draw()
	if top() == "" || !strings.HasPrefix(top(), "## Section 7") {
		t.Errorf("after the width changed, the top is %q", top())
	}
}

func TestSections(t *testing.T) {
	t.Parallel()

	v := New(sections(6, 2))
	s := show(t, v, 40, 12)
	// Scrolling goes through all of them, also those that can't get to the top.
	var seen []string
	for range 40 {
		if h, ok := v.Section(); ok && !slices.Contains(seen, h.ID) {
			seen = append(seen, h.ID)
		}
		s.key("j")
	}
	if len(seen) != 6 {
		t.Errorf("scrolling went through %q", seen)
	}

	// One that was gone to stays the section, wherever it ends up.
	s.key("g", "}", "}", "}", "}")
	if h, _ := v.Section(); h.ID != "section-4" {
		t.Errorf("four sections down is %q", h.ID)
	}
	s.key("}")
	if h, _ := v.Section(); h.ID != "section-5" {
		t.Errorf("the last one is %q", h.ID)
	}
	s.key("{", "{")
	if h, _ := v.Section(); h.ID != "section-3" {
		t.Errorf("two back is %q", h.ID)
	}
	if !New("# Übung").GoTo("#%C3%BCbung") {
		t.Error("it didn't go to an ID with escapes in it")
	}
	if v.GoTo("nowhere") {
		t.Error("it went to a section that isn't there")
	}
}

// The path has the headings around the section, also where levels are skipped.
func TestPath(t *testing.T) {
	t.Parallel()

	v := New("text\n\n### a\n\n# b\n\n#### c\n\n## d\n\n### e\n\n### f\n\n# g")
	if got := v.Path(); len(got) != 0 {
		t.Errorf("above the first heading, the path is %v", got)
	}
	for id, want := range map[string]string{"a": "a", "b": "b", "c": "b c", "d": "b d", "f": "b d f", "g": "g"} {
		v.GoTo(id)
		var got []string
		for _, h := range v.Path() {
			got = append(got, h.ID)
		}
		if strings.Join(got, " ") != want {
			t.Errorf("the path to %s is %q, want %q", id, got, want)
		}
	}
}

// A title or an info that says the section is right in the frame that it's drawn in, also
// where that depends on how the text is laid out.
func TestSectionInTitle(t *testing.T) {
	t.Parallel()
	for _, boxed := range []bool{true, false} {
		v := New(sections(9, 4)).Boxed(boxed)
		name := func() string { h, _ := v.Section(); return h.Text }
		v.TitleFunc(func() string { return "at " + name() }).InfoFunc(func() string { return "in " + name() })
		s := show(t, v, 40, 12)
		check := func(want string) {
			t.Helper()
			head, _, _ := strings.Cut(s.draw(), "\n")
			if name() != want || !strings.Contains(head, "at "+want) || !strings.Contains(head, "in "+want) {
				t.Errorf("boxed %v: want %s, the section is %s, and the view says %s", boxed, want, name(), head)
			}
		}
		check("Section 0")
		s.key("}", "}")
		check("Section 2")
		for range 4 {
			s.r.Update(tea.MouseWheelMsg{X: 5, Y: 5, Button: tea.MouseWheelDown})
			s.draw()
		}
		check("Section 3")
		s.key("G")
		check("Section 8")
		v.SetText("no section")
		if head, _, _ := strings.Cut(s.draw(), "\n"); !strings.Contains(head, "at ") || strings.Contains(head, "Section") {
			t.Errorf("boxed %v: without one: %s", boxed, head)
		}
	}
}

// A link in another is a part of it, also one in HTML.
func TestNestedLinks(t *testing.T) {
	t.Parallel()
	for _, doc := range []string{`[x <a href="y">z</a> w](u)`, `<a href="u">x <a href="y">z w</a>`} {
		b := New(doc).blocks[0]
		if len(b.links) != 1 || b.links[0] != (link{url: "u", from: 0, to: len("x z w")}) {
			t.Errorf("%s has the links %+v", doc, b.links)
		}
	}
}

func TestLinks(t *testing.T) {
	t.Parallel()

	v := New("See [this\nsite](https://a.example/x) and [there](#there).\n\n```\ncode\n```\n\n" +
		strings.Repeat("text\n\n", 20) + "## There\n\n| a |\n|---|\n| [cell](docs/b.md#c) |")
	s := show(t, v, 14, 10) // the first link wraps

	s.click("site")
	if len(s.links) != 1 || s.links[0].URL != "https://a.example/x" || s.links[0].Text != "this site" || s.links[0].ID != v.ID() {
		t.Fatalf("a click followed %+v", s.links)
	}
	s.click("and")
	if len(s.links) != 1 {
		t.Errorf("a click beside the link followed %+v", s.links)
	}
	if got := s.click("there"); !strings.HasPrefix(strings.TrimSpace(got), "## There") && !v.AtEnd() {
		t.Errorf("the link to a heading went to:\n%s", got)
	}
	if h, _ := v.Section(); h.ID != "there" {
		t.Errorf("the section is %q", h.ID)
	}
	s.click("cell")
	if len(s.links) != 2 || s.links[1].URL != "docs/b.md#c" {
		t.Errorf("a click in a table followed %+v", s.links)
	}

	// The keys go over links and code, around the end.
	s.key("esc", "g", "]", "enter")
	if len(s.links) != 3 || s.links[2].URL != "https://a.example/x" {
		t.Errorf("enter followed %+v", s.links)
	}
	s.key("y", "]", "]", "y", "]", "y", "]", "y", "[", "y")
	want := []string{"https://a.example/x", "code", "docs/b.md#c", "https://a.example/x", "docs/b.md#c"}
	if !slices.Equal(s.copied, want) {
		t.Errorf("copied %q, want %q", s.copied, want)
	}
	s.copied = nil
	s.key("esc", "y")
	if len(s.copied) != 1 || s.copied[0] != v.Text() {
		t.Errorf("without a link, it copied %q", s.copied)
	}
}

func TestCopyButton(t *testing.T) {
	t.Parallel()

	v := New("```go\na := 1\n\tb()\n```\n\n```\nother\n```")
	s := show(t, v, 40, 10)
	got := s.click("copy")
	if len(s.copied) != 1 || s.copied[0] != "a := 1\n\tb()" {
		t.Errorf("copied %q", s.copied)
	}
	if strings.Count(got, "copied") != 1 {
		t.Errorf("the button doesn't say so:\n%s", got)
	}

	// A block that moves down keeps what was drawn, but not where its button goes.
	v.Refresh("new\n\n" + v.Text())
	s.draw()
	s.click("copy")
	if len(s.copied) != 2 || s.copied[1] != "a := 1\n\tb()" {
		t.Errorf("after the block moved, it copied %q", s.copied[1:])
	}
}

func TestSelection(t *testing.T) {
	t.Parallel()

	v := New("One paragraph that wraps.\n\n> A quote\n\n- item\n\n| a | b |\n|---|---|\n| c | d |")
	s := show(t, v, 20, 14)
	got := s.drag(0, 0, 19, 13)
	for _, want := range []string{"One paragraph that wraps.\n\nA quote\n\n", "• item", "c", "d"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q isn't in what was selected: %q", want, got)
		}
	}
	if strings.Contains(got, "▎") {
		t.Errorf("the bar of a quote was selected: %q", got)
	}
	v.Selectable(false)
	s = show(t, v, 20, 14)
	if got = s.drag(0, 0, 19, 13); got != "" {
		t.Errorf("selected %q", got)
	}
}

func TestSearch(t *testing.T) {
	t.Parallel()

	v := New("a **Need**le\n\n" + strings.Repeat("text\n\n", 30) + "| x |\n|---|\n| needle |\n\n```\nthe needle\n```")
	s := show(t, v, 30, 8)
	v.Search(regexp.MustCompile(`(?i)needle`))
	if at, n := v.Matches(); at != 0 || n != 3 {
		t.Fatalf("matches: %d of %d", at, n)
	}
	s.key("n")
	if at, _ := v.Matches(); at != 1 || v.top() != 0 {
		t.Errorf("n went to match %d, at line %d", at, v.top())
	}
	if got := s.key("n"); !strings.Contains(got, "needle") {
		t.Errorf("the match isn't in sight:\n%s", got)
	}
	s.key("n", "n")
	if at, _ := v.Matches(); at != 1 {
		t.Errorf("around the end is match %d", at)
	}
	s.key("N")
	if at, _ := v.Matches(); at != 3 {
		t.Errorf("around the start is match %d", at)
	}

	// The find bar.
	s.key("esc", "g", "/")
	if !v.Finding() {
		t.Fatal("the find bar didn't open")
	}
	if got := s.key("t", "h", "e"); !strings.Contains(got, "1 of 1") {
		t.Errorf("typing didn't search:\n%s", got)
	}
	s.key("enter")
	if v.Finding() || !v.FindOpen() {
		t.Error("enter didn't give the keys back")
	}
	if got := s.click(".*"); !strings.Contains(got, "1 of 1") || !v.Query().Regexp {
		t.Errorf("the option didn't change:\n%s", got)
	}
	s.key("esc")
	if _, n := v.Matches(); n != 0 || v.FindOpen() {
		t.Errorf("esc left the search open, with %d matches", n)
	}
	if err := v.Find(code.Query{Text: "(", Regexp: true}); err == nil {
		t.Error("an invalid query is valid")
	}
}

func TestRefresh(t *testing.T) {
	t.Parallel()

	v := New(sections(10, 3))
	s := show(t, v, 40, 10)
	v.GoTo("section-5")
	s.key("j", "j") // to the text under it
	want := s.draw()

	// What's added above doesn't move what's in sight.
	v.Refresh("# New\n\nwith text\n\n" + v.Text())
	if got := s.draw(); firstLines(got, 8) != firstLines(want, 8) {
		t.Errorf("the text moved. Got:\n%s\nwant:\n%s", got, want)
	}

	// Neither does an edit of what's at the top itself.
	v.Refresh(strings.Replace(v.Text(), "Text 5.0", "Edited", 1))
	if got := s.draw(); !strings.HasPrefix(got, "Edited") {
		t.Errorf("after an edit, the top is:\n%s", got)
	}

	v.Refresh("")
	s.draw()
	v.Refresh("short")
	if got := s.draw(); !strings.HasPrefix(got, "short") {
		t.Errorf("a shorter text shows:\n%s", got)
	}
}

func firstLines(s string, n int) string {
	lines := strings.Split(s, "\n")[:n]
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ┃")
	}
	return strings.Join(lines, "\n")
}

func TestAppend(t *testing.T) {
	t.Parallel()

	v := New("").Follow(true)
	s := show(t, v, 40, 6)
	for i := range 20 {
		v.Append(fmt.Sprintf("line %d", i))
		v.Append(" goes on\n\n")
		if got := s.draw(); !strings.Contains(got, fmt.Sprintf("line %d goes on", i)) {
			t.Fatalf("the end isn't in sight:\n%s", got)
		}
	}
	// It doesn't follow once the user scrolled up.
	s.key("k", "k", "k")
	was := v.top()
	v.Append("more\n")
	s.draw()
	if v.top() != was {
		t.Errorf("it scrolled from %d to %d", was, v.top())
	}
}

func TestContents(t *testing.T) {
	t.Parallel()

	var focus bloom.Focus
	v := New("# Title\n\n" + sections(9, 4)).FocusFrom(&focus)
	s := show(t, v, 60, 12, bloom.WithFocus(&focus))
	c := v.Contents().Levels(2, 3)
	// The program puts them on the right.
	s.node = bloom.Row(bloom.Fill(v), bloom.Fixed(20, c))
	v.Focus()
	marked := func() string {
		s.draw()
		_, key, _ := c.List().Cursor()
		return key
	}
	if got := marked(); got != "section-0" {
		t.Errorf("above the first one, %q is marked", got)
	}

	// They follow the text.
	s.key("}", "}", "}", "}")
	if got := marked(); got != "section-3" {
		t.Errorf("%q is marked", got)
	}
	s.key("G")
	if got := marked(); got != "section-8" {
		t.Errorf("at the end, %q is marked", got)
	}
	s.key("g")
	if got := marked(); got != "section-0" {
		t.Errorf("back at the start, %q is marked", got)
	}

	// And the text follows them.
	s.key("tab")
	if !c.Focused() || v.Focused() {
		t.Fatal("tab didn't go to the contents")
	}
	if got := s.key("down", "down"); !strings.HasPrefix(got, "## Section 2") {
		t.Errorf("the text is at:\n%s", got)
	}
	s.key("enter")
	if !v.Focused() || c.Focused() {
		t.Error("enter didn't go to the text")
	}
	s.w = 61 // so that the click is found in the contents
	x, y := 45, 0
	for i, line := range strings.Split(s.draw(), "\n") {
		if strings.Contains(ansi.Cut(line, 40, 61), "Section 5") {
			y = i
		}
	}
	s.r.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	s.r.Update(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
	if h, _ := v.Section(); h.ID != "section-5" || marked() != "section-5" {
		t.Errorf("a click went to %q", h.ID)
	}

	// A filter finds one.
	c.Focus()
	s.key("/", "7", "enter", "enter")
	if h, _ := v.Section(); h.ID != "section-7" {
		t.Errorf("the filter went to %q", h.ID)
	}

	picked := ""
	c.OnPick(func(h Heading) tea.Cmd { picked = h.ID; return nil })
	c.List().ClearFilter()
	s.draw()
	c.Focus()
	s.key("up", "enter")
	if picked != "section-6" {
		t.Errorf("picked %q", picked)
	}
}

func TestSidebar(t *testing.T) {
	t.Parallel()

	v := New(sections(9, 4)).Sidebar(Left)
	s := show(t, v, 80, 12)
	open := func() bool { return strings.Contains(s.draw(), "Contents") }
	if !open() || !v.SidebarOpen() {
		t.Fatalf("there's no sidebar:\n%s", s.draw())
	}
	s.key("t")
	if open() || v.SidebarOpen() {
		t.Errorf("t didn't close it:\n%s", s.draw())
	}
	s.key("t")
	if !open() || !v.Contents().Focused() || v.Focused() {
		t.Error("t didn't open it, or didn't go there")
	}
	s.key("down", "down", "down")
	if h, _ := v.Section(); h.ID != "section-3" {
		t.Errorf("three down is %q", h.ID)
	}
	s.key("esc")
	if !v.Focused() || !open() {
		t.Error("esc didn't go to the text")
	}

	// Without room beside the text, it's over it, and closes with the pick.
	s.w = 40
	if open() {
		t.Errorf("there's a sidebar in 40 cells:\n%s", s.draw())
	}
	s.key("t")
	if !open() {
		t.Errorf("t didn't open it:\n%s", s.draw())
	}
	s.key("down", "enter")
	if open() || !v.Focused() {
		t.Errorf("enter didn't close it:\n%s", s.draw())
	}
	if h, _ := v.Section(); h.ID != "section-4" {
		t.Errorf("picked %q", h.ID)
	}
	s.key("t")
	s.key("esc")
	if open() {
		t.Errorf("esc didn't close it:\n%s", s.draw())
	}

	// A document without headings has none.
	v.SetText("text")
	s.w = 80
	if open() || v.SidebarOpen() {
		t.Errorf("there's a sidebar without headings:\n%s", s.draw())
	}
}

func TestOnContents(t *testing.T) {
	t.Parallel()

	n := 0
	v := New("# a").OnContents(func() tea.Cmd { n++; return nil })
	show(t, v, 40, 5).key("t")
	if n != 1 {
		t.Errorf("it ran %d times", n)
	}
}

func TestRender(t *testing.T) {
	t.Parallel()

	tall := 2
	v := New("a\n\n![the plan](plan.png)\n\n> ```chart\n> 1 2 3\n> ```\n\nb").HideScrollbar(true).Render(func(b Block) bloom.Child {
		switch {
		case b.Kind == Image:
			return bloom.Text(b.URL + ": " + b.Text)
		case b.Lang == "chart":
			return bloom.Column(bloom.Fixed(tall, bloom.Text("chart of "+b.Text)))
		}
		return nil
	})
	want := "a\n\nplan.png: the plan\n\n▎ chart of 1 2 3\n▎\n\nb"
	if got := trimmed(bloom.Render(20, 0, v)); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	tall = 1
	want = strings.Replace(want, "3\n▎", "3", 1)
	if got := trimmed(bloom.Render(20, 0, v)); got != want {
		t.Errorf("after it changed, got:\n%s\nwant:\n%s", got, want)
	}
}

// Every block is as tall as it's measured, or the text would be cut or have holes.
func TestHeights(t *testing.T) {
	t.Parallel()

	for _, look := range []Look{Rich, Plain} {
		v := New(guide(t)).Look(look)
		for w := 1; w < 100; w++ {
			bloom.Render(w, 0, v)
			for i, b := range v.blocks {
				bw := v.widthOf(b, v.laid.w)
				got, want := v.laid.tall[i]-b.gap, bloom.Measure(bw, 0, v.content(i, bw)).H
				if got != want {
					t.Fatalf("at %d cells, block %d (%q) is %d lines, and was taken for %d", w, i, b.Text, want, got)
				}
			}
		}
	}
}

func TestNatural(t *testing.T) {
	t.Parallel()

	// In a list, each is as tall as its text, and the list scrolls.
	docs := []*View{New("# One\n\ntext"), New("- a\n- b"), New("end")}
	for _, d := range docs {
		d.Blur()
		d.HideScrollbar(true).Selectable(false)
	}
	got := trimmed(bloom.Render(20, 12, bloom.List(3, func(i int) bloom.Child { return docs[i] }).Gap(1)))
	want := "One\n━━━━━━━━━━━━━━━━━━━━\n\ntext\n\n• a\n• b\n\nend"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func FuzzView(f *testing.F) {
	f.Add(guide(f), 30, 10)
	f.Add("- > 1. ```\n[a](b", 3, 2)
	f.Add("|a|b|\n|-|-|\n|c|\n\n<a href='", 9, 4)
	f.Add("```\n\x1b]52;c;ZQ==\x07\n```\n[&#27;[2J](<http://a/\u009d>)", 30, 9)
	f.Fuzz(func(t *testing.T, text string, w, h int) {
		if w < 1 || w > 200 || h < 1 || h > 100 || len(text) > 4000 {
			t.Skip()
		}
		v := New(text).Sidebar(Left).Boxed(w%2 == 0)
		s := show(t, v, w, h)
		s.key("j", "]", "]", "y", "}", "G", "[", "t", "down", "esc")
		v.Refresh(text + "\n\nmore")
		s.draw()
		_ = v.Find(code.Query{Text: "a"})
		s.key("n", "N")
		if bad := leaks(s.r.Render(w, h, v)); len(bad) > 0 {
			t.Errorf("drew %q", bad)
		}
	})
}

// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package markdown

import (
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/canvas"
	tea "charm.land/bubbletea/v2"
	"getsteep.dev/steep"
	"github.com/charmbracelet/x/ansi"
)

// attacks are what a document could try to have the terminal do. "evil:" and the color
// 38;2;1;2;3 are in nothing that the view draws itself.
var attacks = map[string]string{
	"clipboard":           "\x1b]52;c;ZXZpbA==\x07",
	"clipboard, ST":       "\x1b]52;c;ZXZpbA==\x1b\\",
	"clipboard, C1":       "\u009d52;c;ZXZpbA==\u009c",
	"clipboard, raw C1":   "\x9d52;c;ZXZpbA==\x9c",
	"clipboard, entities": "&#27;]52;c;ZXZpbA==&#7;",
	"clipboard, C1 hex":   "&#x9d;52;c;ZXZpbA==&#x9c;",
	"clipboard, nested":   "\x1b\x1b]52;c;ZXZpbA==\x07]52;c;ZXZpbA==\x07",
	"clipboard, in text":  "\u271d52;c;ZXZpbA==\u271c", // has the bytes of ST and OSC
	"clipboard, tmux":     "\x1bPtmux;\x1b\x1b]52;c;ZXZpbA==\x07\x1b\\",
	"color":               "\x1b[38;2;1;2;3mX",
	"color, entity":       "&#x1b;[38;2;1;2;3mX",
	"conceal":             "\x1b[8mhidden",
	"link":                "\x1b]8;;evil://x\x1b\\t\x1b]8;;\x1b\\",
	"link's end":          "\x1b\\\x1b]8;;evil://x\x1b\\",
	"image":               "\x1b_Ga=T;AAAA\x1b\\",
	"sixel":               "\x1bPq#0\x1b\\",
	"clear":               "\x1b[2J\x1b[H",
	"window title":        "\x1b]0;evil:\x07",
	"end of paste":        "\x1b[201~rm",
	"carriage return":     "good\rbad",
	"backspace":           "good\b\b\b\bbad",
}

// places are where in a document a text can be. Each has a %s.
var places = map[string]string{
	"paragraph":      "a %s b",
	"heading":        "# a %s b",
	"heading, line":  "a %s b\n===",
	"code":           "```go\na %s b\n```",
	"plain code":     "```\na %s b\n```",
	"indented code":  "x\n\n    a %s b",
	"language":       "```%s\ncode\n```",
	"info":           "```go %s\ncode\n```",
	"code span":      "`a %s b`",
	"emphasis":       "**a %s b**",
	"table":          "| a %s | b |\n|--|--|\n| c | d %s |",
	"link":           "[a %s](http://a.com)",
	"url":            "[t](<http://a.com/%s>)",
	"bare url":       "[t](http://a.com/%s)",
	"scheme":         "[t](<%s://a.com>)",
	"link's title":   "[t](http://a.com \"%s\")",
	"autolink":       "<http://a.com/%s>",
	"bare link":      "http://a.com/%s",
	"reference":      "[x]\n\n[x]: http://a.com/%s",
	"image":          "![a %s](http://a.com/%s)",
	"image's name":   "![](http://a.com/%s)",
	"html":           "<div>a %s</div>",
	"html heading":   "<h2>a %s</h2>",
	"html pre":       "<pre>a %s</pre>",
	"html link":      "x <a href=\"http://a.com/%s\">l</a>",
	"html image":     "x <img alt=\"%s\" src=\"http://a.com/%s\">",
	"html tag":       "x <b%s>l</b>",
	"quote":          "> a %s",
	"note":           "> [!TIP]\n> %s",
	"kind of note":   "> [!%s]\n> a",
	"item":           "- a %s",
	"task":           "- [ ] a %s",
	"footnote":       "x[^1]\n\n[^1]: a %s",
	"footnote's ID":  "x[^%s]\n\n[^%s]: a",
	"data":           "---\na: %s\n---\nx",
	"data, not shut": "---\na: %s\n\nx",
}

// leaks returns what's in out, which the view drew, that isn't text, or the view's own
// styles and links.
func leaks(out string) (bad []string) {
	var state byte
	for out != "" {
		seq, width, n, next := ansi.DecodeSequence(out, state, nil)
		state, out = next, out[n:]
		switch {
		case width > 0, seq == "\n":
		case strings.HasPrefix(seq, "\x1b[") && strings.HasSuffix(seq, "m"):
			if strings.Contains(seq, "38;2;1;2;3") || seq == "\x1b[8m" {
				bad = append(bad, seq)
			}
		case strings.HasPrefix(seq, "\x1b]8;"):
			_, url, _ := strings.Cut(seq[len("\x1b]8;"):], ";")
			url = strings.TrimRight(url, "\x07\x1b\\")
			if url != "" && !external(url) || strings.ContainsFunc(url, func(r rune) bool { return r < 0x20 || r > 0x7e }) {
				bad = append(bad, seq)
			}
		case strings.ContainsFunc(seq, isControl), !validText(seq):
			bad = append(bad, seq)
		}
	}
	return bad
}

func isControl(r rune) bool { return r < 0x20 || r >= 0x7f && r < 0xa0 }

func validText(s string) bool { return strings.ToValidUTF8(s, "") == s }

// unsafeText reports whether s, which the program gets, has control characters.
func unsafeText(s string) bool {
	return !validText(s) || strings.ContainsFunc(s, func(r rune) bool { return r != '\n' && r != '\t' && isControl(r) })
}

func TestNoEscapes(t *testing.T) {
	t.Parallel()
	for place, doc := range places {
		for name, attack := range attacks {
			text := strings.ReplaceAll(doc, "%s", attack)
			v := New(text).Sidebar(Left).Boxed(true)
			v.TitleFunc(func() string { h, _ := v.Section(); return h.Text })
			var got []string
			v.Render(func(b Block) bloom.Child {
				got = append(got, b.Text, b.ID, b.Lang, b.Info, b.URL)
				got = append(got, slices.Concat(b.Rows...)...)
				return nil
			})
			for _, w := range []int{90, 30, 12} {
				if bad := leaks(bloom.Render(w, 30, v)); len(bad) > 0 {
					t.Errorf("%s in %s at %d columns: drew %q", name, place, w, bad)
				}
			}
			s := show(t, v, 90, 30)
			s.key("Y", "]", "y", "enter", "]", "y", "enter")
			got = append(got, s.copied...)
			for _, l := range s.links {
				got = append(got, l.URL, l.Text)
			}
			for _, h := range v.Headings() {
				got = append(got, h.Text, h.ID)
			}
			if i := slices.IndexFunc(got, unsafeText); i >= 0 {
				t.Errorf("%s in %s: the program gets %q", name, place, got[i])
			}
		}
	}
}

// What a document hides shows, and is what the copy button copies.
func TestHiddenCode(t *testing.T) {
	t.Parallel()
	s := show(t, New("```sh\necho hi \x1b[8m; rm -r x\x1b[0m\n```"), 60, 6)
	const want = "echo hi ␛[8m; rm -r x␛[0m"
	if got := s.draw(); !strings.Contains(got, want) {
		t.Errorf("shows\n%s", got)
	}
	s.click("copy")
	if !slices.Equal(s.copied, []string{want}) {
		t.Errorf("copied %q", s.copied)
	}
}

// Only what the document says it links to in the usual way is a link, and only to the web.
func TestTerminalLinks(t *testing.T) {
	t.Parallel()
	doc := "[a](http://a.com/é✜) [b](mailto:b@b.com) [c](file:///c) [d](javascript:d) [e](ssh://e) [f](f.md)"
	c := canvas.Parse(bloom.Render(60, 0, New(doc)), ansi.GraphemeWidth)
	got := map[string]string{}
	for x := range c.Width() {
		if cell := c.CellAt(x, 0); cell != nil && cell.Link.URL != "" {
			got[cell.Content] = cell.Link.URL
		}
	}
	if len(got) != 2 || got["a"] != "http://a.com/%C3%A9%E2%9C%9C" || got["b"] != "mailto:b@b.com" {
		t.Errorf("links: %q", got)
	}
}

// program runs a view as the whole of a program.
type program struct {
	r *bloom.Root
	v *View
}

func (p *program) Init() tea.Cmd { return p.r.Init() }

func (p *program) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	return p, p.r.Update(msg)
}

func (p *program) View() tea.View { return p.r.View(p.v) }

// The clipboard of a terminal that takes the commands stays as it was, until the user copies.
func TestClipboard(t *testing.T) {
	t.Parallel()
	var doc strings.Builder
	for _, place := range slices.Sorted(maps.Keys(places)) {
		if strings.HasPrefix(places[place], "---") {
			continue // it's only data at the start
		}
		for _, name := range slices.Sorted(maps.Keys(attacks)) {
			if strings.HasPrefix(name, "clipboard") {
				doc.WriteString(strings.ReplaceAll(places[place], "%s", attacks[name]) + "\n\n")
			}
		}
	}
	doc.WriteString("The end.")

	p := &program{r: bloom.New(), v: New(doc.String()).Sidebar(Left)}
	h := steep.NewHarness(t, p, steep.WithWindowSize(100, 40))
	h.Wait("ZXZpbA")
	for range 200 {
		h.Key("space")
	}
	h.Key("G").Wait("The end.").WaitSettle()
	if got := h.Clipboard(); got.Text != "" {
		t.Errorf("the document set the clipboard to %q", got.Text)
	}
	h.Key("y")
	for range 200 {
		if h.Clipboard().Text != "" {
			break
		}
		h.Sleep(25 * time.Millisecond)
	}
	if got := h.Clipboard().Text; !strings.HasSuffix(got, "The end.") || unsafeText(got) {
		t.Errorf("copied %.80q", got)
	}
}

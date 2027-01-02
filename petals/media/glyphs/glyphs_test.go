// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package glyphs

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"
	"unicode"
	"unicode/utf8"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/collection"
	"bloomfx.dev/petals/input"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// msgs runs cmd and any commands it batches, and returns their messages. It skips
// those that wait, which a synctest bubble can tell from those that are only slow, as on a busy
// machine.
func msgs(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	got := make(chan tea.Msg, 1)
	go func() { got <- cmd() }()
	synctest.Wait()
	select {
	case msg := <-got:
		if batch, ok := msg.(tea.BatchMsg); ok {
			var out []tea.Msg
			for _, c := range batch {
				out = append(out, msgs(c)...)
			}
			return out
		}
		return []tea.Msg{msg}
	default:
		return nil
	}
}

// find returns the first message of type T in ms.
func find[T any](t *testing.T, ms []tea.Msg) T {
	t.Helper()
	for _, m := range ms {
		if v, ok := m.(T); ok {
			return v
		}
	}
	var zero T
	t.Fatalf("no %T in %v", zero, ms)
	return zero
}

func press(s string) tea.KeyPressMsg {
	codes := map[string]rune{
		"up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight,
		"enter": tea.KeyEnter, "esc": tea.KeyEscape, "end": tea.KeyEnd,
	}
	if c, ok := codes[s]; ok {
		return tea.KeyPressMsg{Code: c}
	}
	r, _ := utf8.DecodeRuneInString(s)
	return tea.KeyPressMsg{Code: r, Text: s}
}

// ui is a picker on screen in a Root, which routes its keys.
type ui struct {
	t    *testing.T
	root *bloom.Root
	m    *Model
	w, h int
}

func newUI(t *testing.T, m *Model) *ui {
	t.Helper()
	u := &ui{t: t, root: bloom.New(bloom.WithWidthMethod(ansi.GraphemeWidth)), m: m, w: 40, h: 16}
	u.draw()
	return u
}

func (u *ui) draw() string { return ansi.Strip(u.root.Render(u.w, u.h, u.m)) }

// press presses keys, and draws after each.
func (u *ui) press(keys ...string) []tea.Msg {
	u.t.Helper()
	var out []tea.Msg
	synctest.Test(u.t, func(*testing.T) {
		for _, k := range keys {
			out = append(out, msgs(u.root.Update(press(k)))...)
			u.draw()
		}
		time.Sleep(time.Hour) // on a fake clock, until those that wait are done
	})
	return out
}

func (u *ui) typed(s string) {
	u.t.Helper()
	for _, r := range s {
		u.press(string(r))
	}
}

func (u *ui) on(want string) {
	u.t.Helper()
	if g, _ := u.m.Cursor(); g.Text != want {
		u.t.Fatalf("the cursor is on %q (%s), want %q\n%s", g.Text, g.Name, want, u.draw())
	}
}

// few are sets that fit on a small screen.
func few() []Set {
	return []Set{
		{Name: "Lines", Glyphs: []Glyph{
			{Text: "─", Name: "LIGHT LINE"}, {Text: "━", Name: "HEAVY LINE"}, {Text: "│", Name: "LIGHT UPRIGHT"},
		}},
		{Name: "Pointers", Label: "Arrows", Glyphs: []Glyph{
			{Text: "←", Name: "LEFT ARROW", Keywords: "back"}, {Text: "→", Name: "RIGHT ARROW", Keywords: "forward"},
		}},
		{Name: "Marks", Glyphs: []Glyph{{Text: "✓", Name: "CHECK"}, {Text: "✔", Name: "HEAVY CHECK"}}},
	}
}

func TestNames(t *testing.T) {
	t.Parallel()
	blocks := Blocks()
	if len(blocks) < 50 {
		t.Fatalf("%d blocks", len(blocks))
	}
	last, n := rune(-1), 0
	for _, s := range blocks {
		if s.Name == "" || len(s.Glyphs) == 0 {
			t.Errorf("block %q has %d glyphs", s.Name, len(s.Glyphs))
		}
		for _, g := range s.Glyphs {
			r, size := utf8.DecodeRuneInString(g.Text)
			if size != len(g.Text) || r <= last {
				t.Fatalf("%q comes after %U in %s", g.Text, last, s.Name)
			}
			if g.Name == "" || strings.ContainsAny(g.Name, "<>;") {
				t.Errorf("%U has the name %q", r, g.Name)
			}
			// The names and the tables of Go are of one version, or a newer Go
			// knows more.
			if !unicode.In(r, unicode.L, unicode.M, unicode.N, unicode.P, unicode.S, unicode.Z, unicode.Cf) {
				t.Errorf("%U %s isn't assigned", r, g.Name)
			}
			last = r
			n++
		}
	}
	if n < 6_000 {
		t.Errorf("%d characters", n)
	}
}

func TestSymbols(t *testing.T) {
	t.Parallel()
	sets := Symbols()
	if len(sets) != len(symbols) {
		t.Fatalf("%d of the %d blocks are there", len(sets), len(symbols))
	}
	for text, name := range map[string]string{
		"┃": "BOX DRAWINGS HEAVY VERTICAL", "░": "LIGHT SHADE", "→": "RIGHTWARDS ARROW", "●": "BLACK CIRCLE",
		"✓": "CHECK MARK", "⌘": "PLACE OF INTEREST SIGN", "\u2126": "OHM SIGN",
	} {
		m := New(sets...)
		if !m.SetCursor(text) {
			t.Errorf("no %s", text)
			continue
		}
		if g, _ := m.Cursor(); g.Name != name {
			t.Errorf("%s is %q, want %q", text, g.Name, name)
		}
	}
	if _, ok := Block("No Such Block"); ok {
		t.Error("there's a block that isn't in Unicode")
	}
	if s, ok := Block("Box Drawing"); !ok || len(s.Glyphs) != 128 {
		t.Errorf("Box Drawing has %d glyphs", len(s.Glyphs))
	}
}

func TestGlyph(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		text, points, bytes string
		width               int
	}{
		{"┃", "U+2503", "e2 94 83", 1},
		{"A", "U+0041", "41", 1},
		{"한", "U+D55C", "ed 95 9c", 2},
		{"\u0301", "U+0301", "cc 81", 0},
		{"👩‍💻", "U+1F469 U+200D U+1F4BB", "f0 9f 91 a9 e2 80 8d f0 9f 92 bb", 2},
	} {
		g := Glyph{Text: tt.text}
		if g.CodePoints() != tt.points || g.Bytes() != tt.bytes || g.Width() != tt.width {
			t.Errorf("%q is %s, %s, %d cells", tt.text, g.CodePoints(), g.Bytes(), g.Width())
		}
	}
}

// Glyphs that can't be seen have a stand-in, one cell wide, and what's picked is
// still the glyph.
func TestFaces(t *testing.T) {
	t.Parallel()
	st := New().styles.Get()
	for text, want := range map[string]string{
		"x": "x", " ": "␣", "\u00a0": "␣", "\u2003": "␣", "\u2800": "␣", "\u200b": "▯", "\u202e": "▯",
		"\u2028": "▯", "\u0301": "◌\u0301", "✓": "✓", "👩‍💻": "👩‍💻", "\x1b": "▯", "": "▯",
	} {
		g := Glyph{Text: text}
		if got, _ := g.face(&st, g.Width()); got != want {
			t.Errorf("%+q shows as %+q, want %+q", text, got, want)
		}
	}

	u := newUI(t, New(Set{Glyphs: []Glyph{{Text: "\u202e", Name: "RIGHT-TO-LEFT OVERRIDE"}}}))
	if s := u.draw(); strings.Contains(s, "\u202e") || !strings.Contains(s, "▯") {
		t.Errorf("it's on screen as it is:\n%s", s)
	}
	if e := find[PickMsg](t, u.press("enter")); e.Glyph.Text != "\u202e" {
		t.Errorf("picked %+q", e.Glyph.Text)
	}
}

func TestMove(t *testing.T) {
	t.Parallel()
	u := newUI(t, New(few()...).SetID("p"))
	u.on("─")
	if e := find[MoveMsg](t, u.press("right")); e.ID != "p" || e.Glyph.Text != "━" || e.Set != "Lines" {
		t.Errorf("moved to %+v", e)
	}
	u.press("right", "right")
	u.on("←")
	u.press("up")
	u.on("─")
	if e := find[PickMsg](t, u.press("enter")); e.ID != "p" || e.Glyph.Name != "LIGHT LINE" {
		t.Errorf("picked %+v", e)
	}
	var picked, moved string
	u.m.OnPick(func(e Event) tea.Cmd { picked = e.Glyph.Text; return nil }).
		OnMove(func(e Event) tea.Cmd { moved = e.Glyph.Text; return nil })
	if ms := u.press("right", "enter"); picked != "━" || moved != "━" || len(ms) > 0 {
		t.Errorf("picked %q, moved to %q, sent %v", picked, moved, ms)
	}
}

func TestSetKeys(t *testing.T) {
	t.Parallel()
	u := newUI(t, New(few()...))
	u.press("[")
	u.on("─")
	u.press("]")
	u.on("←")
	u.press("right", "]")
	u.on("✓")
	u.press("]")
	u.on("✓")
	u.press("[")
	u.on("←")
	// A set without a match is passed over.
	u.m.Filter("heavy")
	u.on("✔")
	u.press("[")
	u.on("━")
	u.press("]")
	u.on("✔")
}

// A set that's gone to has its heading at the top, and so does one that a search
// goes to.
func TestSetScrolls(t *testing.T) {
	t.Parallel()
	for name, do := range map[string]func(u *ui){
		"key":    func(u *ui) { u.press("]", "]", "]") },
		"search": func(u *ui) { u.press("/"); u.typed("leftwards arrow"); u.press("enter") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := newUI(t, New(Symbols()...).HideTabs(true).HideDetails(true))
			do(u)
			lines := strings.Split(u.draw(), "\n")
			if name == "search" {
				lines = lines[1:]
			}
			if !strings.HasPrefix(lines[0], "Arrows") {
				t.Errorf("the heading isn't at the top:\n%s", strings.Join(lines, "\n"))
			}
			u.on("←")
		})
	}
}

// Whatever moves the cursor, it's in sight afterwards, also where the heading is too far
// above it for both to be.
func TestCursorInSight(t *testing.T) {
	t.Parallel()
	check := func(t *testing.T, u *ui, what string) {
		t.Helper()
		s := u.draw()
		if _, ok := u.m.rows.CursorRect(u.root.Frame()); !ok {
			g, _ := u.m.Cursor()
			t.Fatalf("after %s, %s %s isn't in sight:\n%s", what, g.Text, g.Name, s)
		}
	}
	for _, only := range []bool{false, true} {
		u := newUI(t, New(Symbols()...).OnlyMatches(only))
		for _, q := range []string{"U+28FF", "", "left", "", "heavy", "black", "", "six"} {
			u.m.Filter(q)
			check(t, u, "searching "+strconv.Quote(q))
			for range 4 {
				u.press("]")
				check(t, u, "] in "+strconv.Quote(q))
			}
			u.press("[")
			check(t, u, "[ in "+strconv.Quote(q))
		}

		// As a popover does when it opens again.
		u = newUI(t, New(Emoji()...).OnlyMatches(only))
		u.m.Filter("pizza")
		check(t, u, "searching pizza")
		found, _ := u.m.Cursor()
		u.m.ClearFilter().OpenFilter()
		check(t, u, "clearing the search")
		if g, _ := u.m.Cursor(); g.Name != found.Name {
			t.Errorf("the cursor went from %s to %s", found.Name, g.Name)
		}
	}
}

// The cursor stays on its glyph when a set is added, such as one of those used last.
func TestSetSetsCursor(t *testing.T) {
	t.Parallel()
	sets := few()
	m := New(sets[0])
	m.SetCursor("│")
	for _, now := range [][]Set{{sets[0], sets[1]}, {sets[2], sets[0]}, {sets[0]}} {
		if g, _ := m.SetSets(now...).Cursor(); g.Text != "│" {
			t.Errorf("with %d sets, the cursor went to %q", len(now), g.Text)
		}
	}
}

func TestSearch(t *testing.T) {
	t.Parallel()
	u := newUI(t, New(few()...))
	u.press("/")
	if !u.m.Filtering() {
		t.Fatal("/ doesn't open the search")
	}
	u.typed("heavy")
	u.on("━")
	if n, total := u.m.Matched(); n != 2 || total != 7 {
		t.Errorf("%d of %d match", n, total)
	}
	if s := u.draw(); !strings.Contains(s, "2 of 7") || !strings.Contains(s, "→") {
		t.Errorf("the count or the rest isn't there:\n%s", s)
	}
	u.press("enter")
	if u.m.Filtering() || u.m.Query() != "heavy" {
		t.Errorf("filtering %v, query %q", u.m.Filtering(), u.m.Query())
	}
	// The arrows go from match to match.
	u.press("right")
	u.on("✔")
	u.press("left")
	u.on("━")
	u.press("right", "esc")
	u.on("✔") // it stays on what was found
	if n, total := u.m.Matched(); u.m.Query() != "" || n != total {
		t.Errorf("query %q, %d of %d match", u.m.Query(), n, total)
	}
}

// While it's typed, a search starts from where the cursor was, and not from what the
// letters before found.
func TestSearchFromCursor(t *testing.T) {
	t.Parallel()
	u := newUI(t, New(few()...))
	u.press("right", "/") // ━
	u.typed("l")
	u.on("━")
	u.typed("e")
	u.on("←")
	u.press("esc")
	u.on("←")
	u.press("/")
	u.typed("heavy")
	u.on("✔") // the first one after it
	u.press("esc", "/")
	u.typed("line")
	u.on("─") // there's none after it
}

func TestSearchFor(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		query string
		want  string // the first that matches, or "" for none
	}{
		{"U+2503", "┃"},
		{"u+2503", "┃"},
		{"2503", "┃"},
		{"┃", "┃"},
		{"double left arrow", "⇍"},
		{"ARROW left DOUBLE", "⇍"},
		{"U+a9", "©"},
		{"nothing at all", ""},
		{"U+zz", ""},
		{"U+110000", ""},
	} {
		m := New(Symbols()...).Filter(tt.query)
		g, ok := m.Cursor()
		if g.Text != tt.want || ok != (tt.want != "") {
			t.Errorf("%q finds %q %s", tt.query, g.Text, g.Name)
		}
	}
	m := New(few()...).Filter("back")
	if g, _ := m.Cursor(); g.Text != "←" {
		t.Errorf("the keyword finds %q", g.Text)
	}
	if n, _ := m.Matcher(collection.Fuzzy).Filter("hvln").Matched(); n != 1 {
		t.Errorf("%d match loosely", n)
	}
}

func TestNoMatch(t *testing.T) {
	t.Parallel()
	for _, only := range []bool{false, true} {
		u := newUI(t, New(few()...).OnlyMatches(only).NoMatch("Nothing like"))
		u.press("/")
		u.typed("zz")
		s := u.draw()
		if strings.Count(s, "Nothing like") != 1 || strings.Contains(s, "→") == only {
			t.Errorf("only %v:\n%s", only, s)
		}
		if ms := u.press("enter", "enter", "y", "]", "[", "right"); len(ms) > 0 {
			t.Errorf("only %v: sent %v", only, ms)
		}
		if _, ok := u.m.Cursor(); ok || u.m.Copy() != nil {
			t.Errorf("only %v: there's a glyph under the cursor", only)
		}
		u.press("esc")
		u.on("─") // where it was before the search
	}
}

func TestOnlyMatches(t *testing.T) {
	t.Parallel()
	u := newUI(t, New(few()...).HideTabs(true).HideDetails(true).OnlyMatches(true).Filter("heavy"))
	s := u.draw()
	for text, want := range map[string]bool{"Lines": true, "━": true, "─": false, "Pointers": false, "→": false, "✔": true} {
		if strings.Contains(s, text) != want {
			t.Errorf("%q on screen: %v\n%s", text, !want, s)
		}
	}
	u.m.OnlyMatches(false)
	if s = u.draw(); !strings.Contains(s, "→") {
		t.Errorf("the rest isn't back:\n%s", s)
	}
	u.on("━")
}

func TestPaste(t *testing.T) {
	t.Parallel()
	u := newUI(t, New(few()...))
	if _, used := u.m.Update(tea.PasteMsg{Content: "→"}, u.root.Frame()); used {
		t.Error("it takes a paste without a search")
	}
	u.press("/")
	if _, used := u.m.Update(tea.PasteMsg{Content: "→"}, u.root.Frame()); !used {
		t.Error("the search doesn't take a paste")
	}
	u.on("→")
}

func TestCopy(t *testing.T) {
	t.Parallel()
	now := time.Unix(1000, 0)
	u := newUI(t, New(few()...))
	u.m.now = func() time.Time { return now }
	var got []string
	u.m.OnCopy(func(g Glyph) tea.Cmd { got = append(got, g.Text); return nil })
	u.press("right", "y")
	if !slices.Equal(got, []string{"━"}) {
		t.Fatalf("copied %q", got)
	}
	if s := u.draw(); !strings.Contains(s, "✓ copied") {
		t.Errorf("it doesn't say so:\n%s", s)
	}
	u.press("left")
	if s := u.draw(); strings.Contains(s, "✓ copied") {
		t.Errorf("it says so of another glyph:\n%s", s)
	}
	u.press("right")
	now = now.Add(time.Minute)
	if s := u.draw(); strings.Contains(s, "✓ copied") {
		t.Errorf("it still says so:\n%s", s)
	}
	// By default, the terminal copies it.
	u.m.OnCopy(nil)
	if ms := u.press("y"); len(ms) != 1 || ms[0] != tea.SetClipboard("━")() {
		t.Errorf("sent %v", ms)
	}
}

func TestInsert(t *testing.T) {
	t.Parallel()
	in := input.NewText().SetValue("ab")
	in.Focus()
	if _, used := in.Update(Insert(Glyph{Text: "👩‍💻"})(), nil); !used || in.Value() != "ab👩‍💻" {
		t.Errorf("used %v, the input has %q", used, in.Value())
	}
}

func TestSetSets(t *testing.T) {
	t.Parallel()
	u := newUI(t, New(few()...))
	u.press("]", "right")
	u.on("→")
	u.m.SetSets(few()[1:]...)
	u.on("→")
	u.m.SetSets(few()[0])
	u.on("─")
	if s := u.draw(); strings.Contains(s, "Lines") {
		t.Errorf("one set has a heading or a tab:\n%s", s)
	}
	u.m.SetSets()
	if _, ok := u.m.Cursor(); ok || !strings.Contains(u.draw(), "No glyphs") {
		t.Errorf("without sets:\n%s", u.draw())
	}
	u.press("right", "enter", "y", "]")
	// The search goes on in new sets.
	u.m.SetSets(few()...).Filter("arrow")
	u.m.SetSets(few()[1:]...)
	if n, total := u.m.Matched(); n != 2 || total != 4 {
		t.Errorf("%d of %d match", n, total)
	}
}

// The same glyph can be in more than one set.
func TestSameGlyphTwice(t *testing.T) {
	t.Parallel()
	u := newUI(t, New(Set{Name: "Recent", Glyphs: []Glyph{{Text: "→"}}}, few()[1]))
	u.press("right", "right")
	if e := find[PickMsg](t, u.press("enter")); e.Set != "Pointers" || e.Glyph.Text != "→" {
		t.Errorf("picked %+v", e)
	}
}

func TestSetCursor(t *testing.T) {
	t.Parallel()
	m := New(few()...)
	if !m.SetCursor("→") || m.SetCursor("x") {
		t.Error("it's wrong about what's there")
	}
	if g, _ := m.Cursor(); g.Text != "→" {
		t.Errorf("on %q", g.Text)
	}
	m.Filter("heavy")
	if m.SetCursor("─") {
		t.Error("it moves to what the search doesn't match")
	}
}

// all returns the glyphs of sets, by their text.
func all(sets []Set) map[string]Glyph {
	out := map[string]Glyph{}
	for _, s := range sets {
		for _, g := range s.Glyphs {
			out[g.Text] = g
		}
	}
	return out
}

func TestEmoji(t *testing.T) {
	t.Parallel()
	sets := Emoji()
	if len(sets) != 9 {
		t.Fatalf("%d groups", len(sets))
	}
	have, toned := all(sets), 0
	if len(have) < 1900 {
		t.Errorf("%d emoji", len(have))
	}
	for text, g := range have {
		if text == "" || g.Name == "" || strings.ContainsAny(text, "~^\t") {
			t.Errorf("%q is %q", text, g.Name)
		}
		if g.Toned == nil {
			continue
		}
		toned++
		if g.Toned(ToneNone) != text || g.Toned(99) != text {
			t.Errorf("%s without a tone is %q", g.Name, g.Toned(ToneNone))
		}
		for _, tone := range Tones()[1:] {
			if s := g.Toned(tone); !strings.Contains(s, tones[tone].text) || strings.ContainsAny(s, "~^") {
				t.Errorf("%s with %s is %+q", g.Name, tone, s)
			}
		}
	}
	if toned < 300 {
		t.Errorf("%d come in skin tones", toned)
	}
	for text, want := range map[string]string{
		"👍": "👍🏽", "✌️": "✌🏽", "🕵️‍♂️": "🕵🏽‍♂️", "👩‍❤️‍👨": "👩🏽‍❤️‍👨🏽", "🤝": "🤝🏽",
	} {
		if g, ok := have[text]; !ok || g.Toned == nil || g.Toned(ToneMedium) != want {
			t.Errorf("%s doesn't come as %s", text, want)
		}
	}
	for query, want := range map[string]string{"rolling lol": "🤣", "mozambique": "🇲🇿", "thumbs up": "👍", "woman technologist": "👩‍💻"} {
		if g, _ := New(sets...).Filter(query).Cursor(); g.Text != want {
			t.Errorf("%q finds %s %s, want %s", query, g.Text, g.Name, want)
		}
	}
}

func TestEmojiOnScreen(t *testing.T) {
	t.Parallel()
	u := newUI(t, New(Emoji()...).Look(Compact).OnlyMatches(true))
	u.w = 60
	for range 60 {
		for i, line := range strings.Split(u.draw(), "\n") {
			if w := ansi.StringWidth(line); w != u.w {
				t.Fatalf("line %d is %d cells wide: %q", i, w, line)
			}
		}
		u.press("down", "down")
	}
}

func TestTone(t *testing.T) {
	t.Parallel()
	u := newUI(t, New(Emoji()...).OnlyMatches(true).SetTone(ToneLight).Filter("thumbs"))
	u.on("👍🏻")
	if e := find[ToneMsg](t, u.press("t")); e.ID != u.m.ID() || e.Tone != ToneMediumLight || u.m.Tone() != e.Tone {
		t.Errorf("went to %+v", e)
	}
	u.on("👍🏼") // the cursor stays
	if g, _ := u.m.Cursor(); g.Name != "thumbs up: medium-light skin tone" {
		t.Errorf("it's called %q", g.Name)
	}
	if e := find[PickMsg](t, u.press("enter")); e.Glyph.Text != "👍🏼" {
		t.Errorf("picked %s", e.Glyph.Text)
	}
	var got []Tone
	u.m.OnTone(func(t Tone) tea.Cmd { got = append(got, t); return nil })
	u.press("t", "t", "t", "t")
	if !slices.Equal(got, []Tone{ToneMedium, ToneMediumDark, ToneDark, ToneNone}) {
		t.Errorf("went to %v", got)
	}
	u.on("👍")
	// An emoji with a tone is found whichever is picked, if it's pasted.
	if g, _ := u.m.SetTone(ToneDark).Filter("👍🏿").Cursor(); g.Text != "👍🏿" {
		t.Errorf("found %s", g.Text)
	}
	if !u.m.SetCursor("👍") || !u.m.SetCursor("👍🏿") {
		t.Error("the cursor doesn't go to it")
	}
	// Without emoji, the key is free.
	if _, used := New(few()...).HandleKey(press("t"), nil); used {
		t.Error("t is used without emoji")
	}
}

// Only a width that's unusual in its set is a warning.
func TestOddWidths(t *testing.T) {
	t.Parallel()
	m := New(append(Emoji()[:1], Symbols()[5])...)
	odd := map[string]bool{}
	for _, it := range m.src.all {
		if it.glyph != nil {
			odd[it.glyph.Text] = it.odd
		}
	}
	for text, want := range map[string]bool{"😀": false, "★": false, "♈": true} {
		if odd[text] != want {
			t.Errorf("%s is odd: %v", text, !want)
		}
	}
}

// at returns where text is on screen.
func (u *ui) at(text string) (x, y int) {
	u.t.Helper()
	for y, line := range strings.Split(u.draw(), "\n") {
		if before, _, ok := strings.Cut(line, text); ok {
			return ansi.StringWidth(before), y
		}
	}
	u.t.Fatalf("no %q on screen", text)
	return 0, 0
}

// point moves the pointer onto text.
func (u *ui) point(text string) string {
	u.t.Helper()
	x, y := u.at(text)
	msg := tea.MouseMotionMsg{X: x, Y: y}
	u.root.Update(msg)
	u.m.Update(msg, u.root.Frame())
	return u.draw()
}

// The details follow the pointer, whether the search matches what's under it or not,
// until the cursor moves.
func TestPointer(t *testing.T) {
	t.Parallel()
	for _, look := range Looks() {
		u := newUI(t, New(few()...).Look(look).NameWidth(8).Filter("heavy"))
		u.w = 56
		for text, points := range map[string]string{"✔": "U+2714", "→": "U+2192", "│": "U+2502"} {
			if look == Grid && text == "│" {
				continue // the preview's box has one too
			}
			if s := u.point(text); !strings.Contains(s, points) {
				t.Errorf("%s: over %s, it doesn't say %s:\n%s", look, text, points, s)
			}
			u.on("━")
		}
		if s := u.point("Pointers"); !strings.Contains(s, "U+2501") {
			t.Errorf("%s: off the glyphs, it doesn't say what's under the cursor:\n%s", look, s)
		}
		u.point("→")
		u.press("right")
		if s := u.draw(); !strings.Contains(s, "U+2714") {
			t.Errorf("%s: a key doesn't take it from the pointer:\n%s", look, s)
		}
	}
}

// It draws at any size, down to none, without a panic.
func TestSmall(t *testing.T) {
	t.Parallel()
	for _, look := range Looks() {
		for w := 0; w < 40; w += 3 {
			for h := range 16 {
				m := New(few()...).Look(look).Boxed(w%2 == 0).Title("Glyphs").OpenFilter()
				bloom.Render(w, h, m)
			}
		}
	}
}

func TestKeys(t *testing.T) {
	t.Parallel()
	km := DefaultKeyMap()
	km.Copy = key.New("glyphs.copy", "copy", "c")
	var got string
	m := New(few()...).KeyMap(km).OnCopy(func(g Glyph) tea.Cmd { got = g.Text; return nil })
	if _, used := m.HandleKey(press("y"), nil); used {
		t.Error("y is still bound")
	}
	if _, used := m.HandleKey(press("c"), nil); !used || got != "─" {
		t.Errorf("c copied %q", got)
	}
	m.Filterable(false)
	m.HandleKey(press("/"), nil)
	if m.Filtering() {
		t.Error("/ opens the search, which is off")
	}
}

// The user's keymap applies to all of the picker's keys, and the program can add its
// own.
func TestRebind(t *testing.T) {
	t.Parallel()
	km := DefaultRowKeyMap()
	km.Activate.Label = "insert"
	added := false
	u := newUI(t, New(few()...).RowKeyMap(km).
		Keys(key.Do(key.New("test.star", "star", "s"), func() tea.Cmd { added = true; return nil })))
	if s := u.draw(); !strings.Contains(s, "enter insert") {
		t.Errorf("the label isn't there:\n%s", s)
	}
	u.press("s")
	if !added {
		t.Error("the program's key does nothing")
	}
	keys, err := key.NewMap(map[string][]string{"glyphs.next-set": {"n"}})
	if err != nil {
		t.Fatal(err)
	}
	u.m.Rebind(keys)
	u.draw()
	u.press("n")
	u.on("←")
}

func TestStyles(t *testing.T) {
	t.Parallel()
	mark := func(sc style.Scope) Styles {
		s := DefaultStyles(sc)
		s.Copied = "yours now"
		return s
	}
	for name, m := range map[string]*Model{
		"Styles":     New(few()...).Styles(mark(style.Default().Scope)),
		"StylesFunc": New(few()...).StylesFunc(mark),
	} {
		m.Boxed(true).Copy()
		if s := ansi.Strip(bloom.Render(40, 16, m)); !strings.Contains(s, "yours now") || !strings.Contains(s, "╭") {
			t.Errorf("%s:\n%s", name, s)
		}
	}
	for _, l := range Looks() {
		if strings.HasPrefix(l.String(), "look(") {
			t.Errorf("%d has no name", l)
		}
	}
	if s := Look(99).String(); s != "look(99)" {
		t.Error(s)
	}
}

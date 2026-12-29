// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package data

import (
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/internal/redraw"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// pod is a document like the ones the explorer is for.
const pod = `{
  "kind": "Pod",
  "metadata": {
    "name": "web-0",
    "labels": {"app": "web", "app.kubernetes.io/name": "web"},
    "uid": null
  },
  "spec": {
    "replicas": 3,
    "containers": [
      {"name": "api", "image": "ghcr.io/acme/api:1.4.2", "privileged": false, "command": null, "ports": [8080, 9090]},
      {"name": "sidecar", "image": "envoy:v1.31", "privileged": true, "env": []}
    ]
  },
  "note": "line one\nline \"two\""
}`

// msgs runs cmd and any commands it batches, and returns their messages. It
// leaves out those that only draw the frame again.
func msgs(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	switch msg := cmd().(type) {
	case nil, redraw.Msg:
		return nil
	case tea.BatchMsg:
		var out []tea.Msg
		for _, c := range msg {
			out = append(out, msgs(c)...)
		}
		return out
	default:
		return []tea.Msg{msg}
	}
}

func press(s string) tea.KeyPressMsg {
	if rest, ok := strings.CutPrefix(s, "shift+"); ok {
		k := press(rest)
		k.Mod |= tea.ModShift
		return k
	}
	codes := map[string]rune{
		"up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight,
		"enter": tea.KeyEnter, "esc": tea.KeyEscape, "end": tea.KeyEnd, "home": tea.KeyHome,
		"backspace": tea.KeyBackspace,
	}
	if c, ok := codes[s]; ok {
		return tea.KeyPressMsg{Code: c}
	}
	if s == "space" {
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	}
	r, _ := utf8.DecodeRuneInString(s)
	return tea.KeyPressMsg{Code: r, Text: s}
}

// ui is an explorer drawn on screen in a Root, which routes its keys.
type ui struct {
	t    *testing.T
	root *bloom.Root
	m    *Model
	w, h int
}

func newUI(t *testing.T, m *Model, w, h int) *ui {
	t.Helper()
	u := &ui{t: t, root: bloom.New(), m: m, w: w, h: h}
	u.view()
	return u
}

// view draws the explorer and returns the lines on screen, without styles.
func (u *ui) view() []string {
	lines := strings.Split(ansi.Strip(u.root.Render(u.w, u.h, u.m)), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return lines
}

// keys presses each key in turn.
func (u *ui) keys(ks ...string) {
	u.t.Helper()
	for _, k := range ks {
		cmd, _ := u.root.Key(press(k))
		msgs(cmd)
		u.view()
	}
}

func (u *ui) typed(s string) {
	u.t.Helper()
	for _, r := range s {
		u.keys(string(r))
	}
}

// click clicks the first place on screen that says s.
func (u *ui) click(s string) []tea.Msg {
	u.t.Helper()
	for y, line := range u.view() {
		before, _, ok := strings.Cut(line, s)
		if !ok {
			continue
		}
		at := tea.Mouse{X: ansi.StringWidth(before), Y: y, Button: tea.MouseLeft}
		down := u.root.Update(tea.MouseClickMsg(at))
		up := u.root.Update(tea.MouseReleaseMsg(at))
		u.view()
		return append(msgs(down), msgs(up)...)
	}
	u.t.Fatalf("%q isn't on screen:\n%s", s, strings.Join(u.view(), "\n"))
	return nil
}

func (u *ui) want(lines ...string) {
	u.t.Helper()
	got := u.view()
	for len(got) > 0 && got[len(got)-1] == "" {
		got = got[:len(got)-1]
	}
	if !slices.Equal(got, lines) {
		u.t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(lines, "\n"))
	}
}

func cursorPath(m *Model) string {
	e, _ := m.Cursor()
	return e.Path
}

func (u *ui) at(path string) {
	u.t.Helper()
	if got := cursorPath(u.m); got != path {
		u.t.Errorf("the cursor is on %s, want %s", got, path)
	}
}

func TestFolding(t *testing.T) {
	t.Parallel()
	u := newUI(t, New(parseDocs(t, `{"a": {"b": [1, {"c": {}}]}, "d": 2}`)...).HidePath(true), 30, 12)
	u.want("▎ ▾ {  2 keys", `  │ ▸ "a": {…},  1 key`, `  │   "d": 2`, "    }")
	u.keys("down", "space")
	u.want("  ▾ {  2 keys", `▎ │ ▾ "a": {  1 key`, `  │ │ ▸ "b": […]  2 items`, `  │   },`, `  │   "d": 2`, "    }")
	u.keys("down", "enter", "down")
	u.at(".a.b[0]")
	u.keys("down", "right")
	u.want("  ▾ {  2 keys", `  │ ▾ "a": {  1 key`, `  │ │ ▾ "b": [  2 items`, `  │ │ │   1,`, `▎ │ │ │ ▾ {  1 key`,
		`  │ │ │ │   "c": {}`, `  │ │ │   }`, `  │ │   ]`, `  │   },`, `  │   "d": 2`, "    }")

	// The cursor passes over the brackets that close.
	u.keys("down", "down")
	u.at(".d")
	u.keys("up")
	u.at(".a.b[1].c")
	u.keys("left", "left", "left")
	u.at(".a.b")

	// Folding everything inside folds the parent of a value that's folded.
	u.keys("H", "H")
	u.at(".a")
	u.want("  ▾ {  2 keys", `▎ │ ▸ "a": {…},  1 key`, `  │   "d": 2`, "    }")
	u.keys("L")
	if n := u.m.Collection().Len(); n != 11 {
		t.Errorf("%d rows once all is expanded", n)
	}
	u.keys("shift+left")
	u.at(".a")
	u.m.ExpandTo(0)
	u.want(`▎ ▸ {"d": 2, …}  2 keys`)
	u.m.ExpandTo(-1)
	if n := u.m.Collection().Len(); n != 11 {
		t.Errorf("%d rows once all is expanded", n)
	}
}

// The brackets after the last value come in sight with it.
func TestEnd(t *testing.T) {
	t.Parallel()
	u := newUI(t, New(parseDocs(t, `[0,1,2,3,4,5,6,[7,[8]]]`)...).ExpandTo(-1).HidePath(true).HideScrollbar(true), 24, 5)
	u.keys("end")
	u.at(".[7][1][0]")
	u.want("  │ │ ▾ [  1 item", "▎ │ │ │   8", "  │ │   ]", "  │   ]", "    ]")
	u.keys("up", "up", "up", "up", "down", "down", "down", "down")
	u.want("  │ │ ▾ [  1 item", "▎ │ │ │   8", "  │ │   ]", "  │   ]", "    ]")
}

func TestYAMLSyntax(t *testing.T) {
	t.Parallel()
	m := New(parseDocs(t, `{"a": {"b": [1, {"c": {}, "d": null}]}, "e f": "x: y", "g": "7", "h": "ok"}`)...).HidePath(true)
	u := newUI(t, m, 30, 12)
	m.Syntax(YAML)
	// The only document has no row, and its values are the top level.
	u.want("▎ ▸ a:  1 key", `    e f: "x: y"`, `    g: "7"`, `    h: ok`)
	u.keys("L")
	u.want("▎ ▾ a:  1 key", "  │ ▾ b:  2 items", "  │ │   - 1", "  │ │ ▾ -  2 keys", "  │ │ │   c: {}", "  │ │ │   d: null",
		`    e f: "x: y"`, `    g: "7"`, `    h: ok`)
	if !m.Reveal(0, ".a.b[1].d") {
		t.Error("not there")
	}
	// What's expanded, and the cursor, stay.
	m.Syntax(JSON)
	u.at(".a.b[1].d")
	if n := m.Collection().Len(); n != 14 {
		t.Errorf("%d rows", n)
	}
	// Folding from the top level folds all of it, for want of a parent to fold.
	m.Syntax(YAML).Reveal(0, ".h")
	u.keys("H")
	u.at(".h")
	u.want("  ▸ a:  1 key", `    e f: "x: y"`, `    g: "7"`, `▎   h: ok`)
	// Anything but a single object or array has rows for the documents.
	m.SetNodes(parseDocs(t, `{"a": 1} [2] 3 {}`)...).ExpandTo(1)
	u.want("▎ ▾ ---  1 key", "  │   a: 1", "  ▾ ---  1 item", "  │   - 2", "    3", "    {}")
}

func TestFilter(t *testing.T) {
	t.Parallel()
	m := New(parseDocs(t, pod)...).HidePath(true)
	u := newUI(t, m, 52, 12)
	u.keys("/")
	if !m.Filtering() {
		t.Fatal("/ doesn't open the filter")
	}
	u.typed(".spec.containers[]|select(.privileged)")
	u.keys("enter")
	u.want(
		"/ .spec.containers[]|select(.privileged)     1 match",
		"  ▾ {  4 keys",
		`  │ ▾ "spec": {  2 keys`,
		`  │ │ ▾ "containers": [  2 items`,
		`▎ │ │ │ ▸ {"name": "sidecar", …}  4 keys`,
	)
	u.at(".spec.containers[1]")
	u.keys("space")
	u.want(
		"/ .spec.containers[]|select(.privileged)     1 match",
		"  ▾ {  4 keys",
		`  │ ▾ "spec": {  2 keys`,
		`  │ │ ▾ "containers": [  2 items`,
		`▎ │ │ │ ▾ {  4 keys`,
		`  │ │ │ │   "name": "sidecar",`,
		`  │ │ │ │   "image": "envoy:v1.31",`,
		`  │ │ │ │   "privileged": true,`,
		`  │ │ │ │   "env": []`,
	)
	// Clearing it folds what it opened, and leaves what was expanded in it.
	u.keys("esc")
	if m.Query() != "" || m.Matches() != 0 || m.FilterErr() != nil {
		t.Errorf("the filter still has %q, %d, %v", m.Query(), m.Matches(), m.FilterErr())
	}
	if n := m.Collection().Len(); n != 6 {
		t.Errorf("%d rows after the filter", n)
	}
	if !m.Reveal(0, ".spec.containers[1].env") {
		t.Error("not there")
	}
	u.at(".spec.containers[1].env")
}

// Clearing the filter leaves the cursor on what it found, or as near as shows.
func TestClearFilter(t *testing.T) {
	t.Parallel()
	m := New(parseDocs(t, pod)...).HidePath(true)
	u := newUI(t, m, 52, 12)
	u.keys("/")
	u.typed(".kind")
	u.keys("enter", "esc")
	u.at(".kind")
	u.keys("/")
	u.typed("envoy")
	u.at(".spec.containers[1].image")
	u.keys("esc")
	u.at(".spec")
}

// Info shows on an explorer without a box, with or without a title.
func TestInfo(t *testing.T) {
	t.Parallel()
	u := newUI(t, New(parseDocs(t, "[1]")...).HidePath(true).Info("3 B"), 20, 4)
	u.want("                 3 B", "▎ ▾ [  1 item", "  │   1", "    ]")
}

// Rows stay as they are while an expression can't be read.
func TestFilterErrors(t *testing.T) {
	t.Parallel()
	m := New(parseDocs(t, pod)...).HidePath(true)
	u := newUI(t, m, 50, 8)
	u.keys("/")
	u.typed(".spec.containers")
	before := u.view()[1:]
	u.typed("[")
	if m.FilterErr() == nil || !strings.Contains(u.view()[0], "not finished") {
		t.Errorf("no error: %s", u.view()[0])
	}
	if got := u.view()[1:]; !slices.Equal(got, before) {
		t.Errorf("the rows changed to\n%s", strings.Join(got, "\n"))
	}
	u.typed("0]")
	u.at(".spec.containers[0]")
	if m.FilterErr() != nil || m.Matches() != 1 {
		t.Errorf("got %v and %d matches", m.FilterErr(), m.Matches())
	}
	// With nothing found before, everything shows.
	m.ClearFilter().Filter("select(")
	if n := m.Collection().Len(); n != 5 || m.FilterErr() == nil {
		t.Errorf("%d rows, %v", n, m.FilterErr())
	}
	m.ClearFilter().Filter("nothing like it")
	if n := m.Collection().Len(); n != 0 || m.Matches() != 0 {
		t.Errorf("%d rows, %d matches", n, m.Matches())
	}
	// A query of the whole document leaves it as it was.
	for _, s := range []Syntax{JSON, YAML} {
		m.Syntax(s).Filter(".")
		if m.Collection().Len() < 4 || m.Matches() != 1 {
			t.Errorf("%s: %d rows, %d matches", s, m.Collection().Len(), m.Matches())
		}
	}
	m.Filterable(false)
	if m.Query() != "" {
		t.Errorf("still filtered by %q", m.Query())
	}
}

func TestSetNodes(t *testing.T) {
	t.Parallel()
	m := New(parseDocs(t, `{"a": {"b": {"c": 1}}, "z": [[1], [2]]}`)...)
	m.Reveal(0, ".a.b.c")
	m.Reveal(0, ".z[1][0]")
	m.Reveal(0, ".a.b.c")

	// A key added before the others changes no path.
	m.SetNodes(parseDocs(t, `{"new": 0, "z": [[1], [2]], "a": {"b": {"c": 5}}}`)...)
	if e, _ := m.Cursor(); e.Path != ".a.b.c" || e.Node.Value != "5" {
		t.Errorf("the cursor is on %s, %s", e.Path, e.Node.Value)
	}
	if n := m.Collection().Len(); n != 14 {
		t.Errorf("%d rows", n)
	}
	// Without the value, the cursor goes to the nearest one above it.
	m.SetNodes(parseDocs(t, `{"a": {"b": 1}}`)...)
	if got := cursorPath(m); got != ".a.b" {
		t.Errorf("the cursor is on %s", got)
	}
	// The filter finds what's there now.
	m.Filter("select(.b)")
	m.SetNodes(parseDocs(t, `{"a": {"b": 1}, "c": [{"b": 2}]}`)...)
	if m.Matches() != 2 {
		t.Errorf("found %d", m.Matches())
	}
	m.SetNodes()
	if _, ok := m.Cursor(); ok || m.Matches() != 0 || m.CopyPath() != nil || m.CopyValue() != nil {
		t.Error("something is left")
	}
	render(m)
	// A document that comes later is expanded like a first one.
	m.ClearFilter().SetNodes(parseDocs(t, `{"a": {"b": 1}}`)...)
	if n := m.Collection().Len(); n != 3 {
		t.Errorf("%d rows", n)
	}
}

func TestCopy(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var got []string
		m := New(parseDocs(t, pod)...).OnCopy(func(s string) tea.Cmd { got = append(got, s); return nil })
		u := newUI(t, m, 64, 8)
		m.Reveal(0, `.metadata.labels["app.kubernetes.io/name"]`)
		u.keys("y", "Y")
		m.Reveal(0, ".spec.containers[1]")
		u.click("Y value") // which also waits until it no longer says so
		m.CopyValue()
		if line := u.view()[7]; !strings.HasSuffix(line, "✓ copied value") {
			t.Errorf("the path's line is %q", line)
		}
		time.Sleep(redraw.TipFor)
		if line := u.view()[7]; line != "  path .spec.containers[1]                    y path · Y value" {
			t.Errorf("the path's line is %q", line)
		}
		want := []string{
			`.metadata.labels["app.kubernetes.io/name"]`, "web",
			"{\n  \"name\": \"sidecar\",\n  \"image\": \"envoy:v1.31\",\n  \"privileged\": true,\n  \"env\": []\n}",
		}
		want = append(want, want[2])
		if !slices.Equal(got, want) {
			t.Errorf("copied %q", got)
		}
	})
}

func TestMouse(t *testing.T) {
	t.Parallel()
	m := New(parseDocs(t, pod)...)
	u := newUI(t, m, 64, 14)
	if ms := u.click("▸ \"metadata\""); len(ms) != 1 {
		t.Errorf("got %v", ms)
	}
	u.at(".metadata")
	ms := u.click(`"web-0"`)
	i := slices.IndexFunc(ms, func(msg tea.Msg) bool { _, ok := msg.(ActivateMsg); return ok })
	if i < 0 || ms[i].(ActivateMsg).Path != ".metadata.name" || ms[i].(ActivateMsg).Node.Value != "web-0" { //nolint:errcheck // checked
		t.Errorf("got %v", ms)
	}
	// The bracket that closes it isn't a value.
	u.click("│   }")
	u.at(".metadata.name")
	// A click on a part of the path goes there.
	ms = u.click(".metadata")
	if len(ms) != 1 || ms[0].(MoveMsg).Path != ".metadata" { //nolint:errcheck // a test
		t.Errorf("got %v", ms)
	}
	u.at(".metadata")
}

// In a narrow window, the middle of the path folds into a menu.
func TestPathMenu(t *testing.T) {
	t.Parallel()
	m := New(parseDocs(t, pod)...)
	u := newUI(t, m, 30, 14)
	m.Reveal(0, ".spec.containers[0].privileged")
	u.click("…[0]")
	u.keys("down", "enter")
	u.at(".spec.containers")
	if got := u.view()[13]; got != "  path .spec.containers" {
		t.Errorf("the path's line is %q", got)
	}
}

func TestEvents(t *testing.T) {
	t.Parallel()
	var moved, activated []string
	m := New(parseDocs(t, `[1] [2]`)...).
		OnMove(func(e Event) tea.Cmd { moved = append(moved, e.Path); return nil }).
		OnActivate(func(e Event) tea.Cmd { activated = append(activated, e.Path); return nil })
	u := newUI(t, m, 30, 9)
	u.keys("down", "enter", "end")
	if e, _ := m.Cursor(); e.Doc != 1 || e.ID != m.ID() || !strings.HasPrefix(u.view()[8], "  path doc 2 .[0]") {
		t.Errorf("the cursor is on %+v, and the path is %q", e, u.view()[8])
	}
	if !slices.Equal(moved, []string{".[0]", ".[0]"}) || !slices.Equal(activated, []string{".[0]"}) {
		t.Errorf("moved to %v, and activated %v", moved, activated)
	}
	for doc, path := range map[int]string{-1: ".", 2: ".", 0: ".[", 1: ".[3]"} {
		if m.Reveal(doc, path) {
			t.Errorf("%s is in document %d", path, doc)
		}
	}
}

func TestKeys(t *testing.T) {
	t.Parallel()
	km, err := key.NewMap(map[string][]string{"data.fold": {"f"}, "data.copy-path": {"p"}, "collection.down": {"n"}})
	if err != nil {
		t.Fatal(err)
	}
	extra := 0
	m := New(parseDocs(t, pod)...).Rebind(km).
		Keys(key.Do(key.New("app.x", "x", "x"), func() tea.Cmd { extra++; return nil }))
	u := newUI(t, m, 64, 10)
	u.keys("n", "n", "f", "x")
	if got := u.view()[9]; !strings.HasSuffix(got, "p path · Y value") || !m.Collection().Expanded(".metadata") || extra != 1 {
		t.Errorf("the hint is %q, and x ran %d times", got, extra)
	}
	// While it's typed into, the filter takes the letters.
	u.keys("/", "f", "p", "x")
	if m.Query() != "fpx" || extra != 1 {
		t.Errorf("the query is %q", m.Query())
	}
	// A program can route the keys itself.
	m.ClearFilter()
	if _, used := m.HandleKey(press("f"), u.root.Frame()); !used {
		t.Error("f isn't used")
	}
	if _, used := m.HandleKey(press("q"), u.root.Frame()); used {
		t.Error("q is used")
	}
	// A blurred explorer takes no keys.
	m.Blur()
	u.view()
	at := cursorPath(m)
	u.keys("n")
	if cursorPath(m) != at || m.Focused() {
		t.Error("the cursor moved")
	}
}

// Text can't change the terminal, or the order it's read in.
func TestEscapes(t *testing.T) {
	t.Parallel()
	docs := []Node{{Kind: Object, Children: []Node{
		{Kind: String, Key: "a\x1b[31m\u202e", Value: "b\x07\\ \u200b👩\u200d🚀 \U000e0001"},
		{Kind: Number, Key: "n", Value: "1\x1b[2J", Note: "&x\x1b"},
		{Kind: Null, Key: "z"},
	}}}
	u := newUI(t, New(docs...).HidePath(true), 64, 5)
	u.want(
		"▎ ▾ {  3 keys",
		`  │   "a\u001b[31m\u202e": "b\u0007\\ \u200b👩‍🚀 \U000e0001",`,
		`  │   "n": 1\u001b[2J, &x\u001b`,
		`  │   "z": null`,
		"    }",
	)
	m := New(docs...)
	m.Collection().Step(1)
	if got := strings.Join(newUI(t, m, 80, 6).view(), "\n"); !strings.Contains(got, `path .["a\u001b[31m\u202e"]`) {
		t.Errorf("the path isn't escaped:\n%s", got)
	}
}

// A value far longer than the screen is cut before it's drawn.
func TestLongValue(t *testing.T) {
	t.Parallel()
	docs := []Node{{Kind: String, Value: strings.Repeat("é", 1<<20)}}
	m := New(docs...).HidePath(true)
	u := newUI(t, m, 20, 2)
	u.want("▎   \"éééééééééééé…")
	var got string
	m.OnCopy(func(s string) tea.Cmd { got = s; return nil }).CopyValue()
	if got != docs[0].Value {
		t.Errorf("copied %d bytes", len(got))
	}
}

func TestPlain(t *testing.T) {
	t.Parallel()
	for s, want := range map[string]bool{
		"web": true, "ghcr.io/a:1": true, "a b": true, "-x": true, "é": true, "a#b": true, "inf": true, "http://x": true,
		"": false, " a": false, "a ": false, "1": false, "-1.5": false, "0x1f": false, "true": false, "No": false, "~": false,
		"- a": false, "-": false, "a: b": false, "a:": false, "a #b": false, "#a": false, "*a": false, "[": false, "{a}": false,
		"a\nb": false, "@a": false, "---": false, ".inf": false, "%a": false, "'a'": false,
	} {
		if got := plain(s); got != want {
			t.Errorf("plain(%q) = %v", s, got)
		}
	}
}

func render(m *Model) { bloom.Render(60, 20, m) }

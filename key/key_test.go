// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package key

import (
	"slices"
	"strings"
	"testing"

	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
)

// presses returns a wide range of the key presses that terminals send.
func presses() []tea.KeyPressMsg {
	out := []tea.KeyPressMsg{
		{Code: 'g', Text: "g"},
		{Code: 'g', ShiftedCode: 'G', Text: "G", Mod: tea.ModShift},
		{Code: ':', Text: ":"},
		{Code: tea.KeySpace, Text: " "},
		{Code: tea.KeySpace, Mod: tea.ModCtrl},
		{Code: '@', Mod: tea.ModCtrl},
		{Code: 'r', Mod: tea.ModCtrl},
		{Code: 'z', Mod: tea.ModCtrl | tea.ModShift},
		{Code: 'b', Mod: tea.ModAlt},
		{Code: 'с', BaseCode: 'c', Mod: tea.ModCtrl}, // a Cyrillic layout
		{Code: tea.KeyExtended, Text: "👍🏽"},
		{Code: tea.KeyLeftCtrl, Mod: tea.ModCtrl},
		{Code: tea.KeyKpEnter},
		{Code: tea.KeyExtended + 2000},
	}
	for c := range rune(128) {
		out = append(out, tea.KeyPressMsg{Code: c})
	}
	for c := tea.KeyExtended + 1; c < tea.KeyExtended+200; c++ {
		for _, m := range []tea.KeyMod{0, tea.ModShift, tea.ModCtrl | tea.ModAlt, tea.ModSuper | tea.ModHyper | tea.ModMeta} {
			out = append(out, tea.KeyPressMsg{Code: c, Mod: m})
		}
	}
	return out
}

func TestIsMatchesString(t *testing.T) {
	t.Parallel()
	ps := presses()
	var strs []string
	for _, p := range ps {
		strs = append(strs, p.String())
	}
	strs = append(strs, "", "ctrl+", "enter+", "\xff", "space", "ctrl+space", "G", "shift+g")
	for _, p := range ps {
		for _, s := range strs {
			if got, want := is(p, s), p.String() == s; got != want {
				t.Errorf("is(%q, %q) = %v, want %v", p.String(), s, got, want)
			}
		}
	}
}

// TestValid checks that the keys terminals send are valid in the form that
// String writes. It also checks that keys that can't be pressed as written
// are invalid.
func TestValid(t *testing.T) {
	t.Parallel()
	for _, p := range presses() {
		s := p.String()
		if strings.TrimSpace(s) == "" || strings.ContainsRune(s, '�') || !strings.Contains(s, "+") && len([]rune(s)) == 1 && s[0] < ' ' {
			continue
		}
		if p.Code == tea.KeyExtended && p.Text == "" {
			continue
		}
		if err := Valid(s); err != nil && p.Code < tea.KeyExtended+1000 {
			t.Errorf("Valid(%q) = %v", s, err)
		}
	}
	for _, s := range []string{"g g", "space f", "ctrl+x ctrl+s", "G", "f5", "shift+tab", "ctrl+shift+z", "pgdown", "?"} {
		if err := Valid(s); err != nil {
			t.Errorf("Valid(%q) = %v", s, err)
		}
	}
	for _, s := range []string{"", " ", "alt+ctrl+x", "ctrl+ctrl+x", "shift+g", "nope", "ctrl+", "ctrl+bogus", "g  nope"} {
		if Valid(s) == nil {
			t.Errorf("Valid(%q) = nil, want an error", s)
		}
	}
}

func TestBinding(t *testing.T) {
	t.Parallel()
	b := New("list.up", "up", "up", "k").WithHelp("↑")
	up, k := tea.KeyPressMsg{Code: tea.KeyUp}, tea.KeyPressMsg{Code: 'k', Text: "k"}
	if !b.Matches(up) || !b.Matches(k) || b.Matches(tea.KeyPressMsg{Code: tea.KeyDown}) {
		t.Error("b matches the wrong keys")
	}
	if b.HelpKey() != "↑" || New("x", "x", "enter").HelpKey() != "enter" || New("x", "x").HelpKey() != "" {
		t.Error("wrong help key")
	}
	if off := b.WithDisabled(true); off.Matches(up) || Matches(up, off) || !Matches(up, off, b) || off.Enabled() {
		t.Error("a disabled binding matched")
	}
	if New("x", "x").Enabled() {
		t.Error("a binding without keys is enabled")
	}
}

func TestMatchesAllocs(t *testing.T) {
	b := New("x", "x", "ctrl+r", "pgup", "G", "g g")
	msg := tea.KeyPressMsg{Code: 'z', Mod: tea.ModCtrl | tea.ModShift}
	if n := testing.AllocsPerRun(100, func() { Matches(msg, b, b) }); n != 0 {
		t.Errorf("matching allocates %v times", n)
	}
	g := tea.KeyPressMsg{Code: 'g', Text: "g"}
	if n := testing.AllocsPerRun(100, func() { b.Match(g, g) }); n != 0 {
		t.Errorf("matching a sequence allocates %v times", n)
	}
}

func TestMatchSequence(t *testing.T) {
	t.Parallel()
	g := tea.KeyPressMsg{Code: 'g', Text: "g"}
	space := tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	f := tea.KeyPressMsg{Code: 'f', Text: "f"}
	top := New("list.top", "first", "g g", "home")
	find := New("app.find", "find", "space  f") // repeated spaces count as one
	tests := []struct {
		b       Binding
		pressed []tea.KeyPressMsg
		want    Match
	}{
		{top, []tea.KeyPressMsg{g}, Partial},
		{top, []tea.KeyPressMsg{g, g}, Full},
		{top, []tea.KeyPressMsg{g, g, g}, NoMatch},
		{top, []tea.KeyPressMsg{f}, NoMatch},
		{top, []tea.KeyPressMsg{{Code: tea.KeyHome}}, Full},
		{top, nil, NoMatch},
		{find, []tea.KeyPressMsg{space}, Partial},
		{find, []tea.KeyPressMsg{space, f}, Full},
		{New("x", "x", "g", "g g"), []tea.KeyPressMsg{g}, Full},
		{top.WithDisabled(true), []tea.KeyPressMsg{g, g}, NoMatch},
	}
	for _, tt := range tests {
		if got := tt.b.Match(tt.pressed...); got != tt.want {
			t.Errorf("%v.Match(%v) = %v, want %v", tt.b.Keys, tt.pressed, got, tt.want)
		}
	}
	if top.Matches(g) {
		t.Error("Matches matched the start of a sequence")
	}
	if !HasPrefix("space f", "space") || !HasPrefix("g  g", "g g") || HasPrefix("g", "g g") || HasPrefix("gg", "g") {
		t.Error("HasPrefix is wrong")
	}
}

func TestIsText(t *testing.T) {
	t.Parallel()
	for msg, want := range map[*tea.KeyPressMsg]bool{
		{Code: 'q', Text: "q"}:                         true,
		{Code: 'q', Text: "Q", Mod: tea.ModShift}:      true,
		{Code: tea.KeySpace, Text: " "}:                true,
		{Code: 'q', Mod: tea.ModCtrl}:                  false,
		{Code: 'q', Text: "q", Mod: tea.ModAlt}:        false,
		{Code: tea.KeyEnter}:                           false,
		{Code: 'q', Text: "q", Mod: tea.ModCapsLock}:   true,
		{Code: 's', Text: "s", Mod: tea.ModCtrl}:       false,
		{Code: tea.KeyExtended, Text: "👍🏽"}:            true,
		{Code: tea.KeyUp, Mod: tea.ModShift}:           false,
		{Code: 'x', Text: "x", Mod: tea.ModSuper}:      false,
		{Code: 'x', Text: "x", Mod: tea.ModNumLock}:    true,
		{Code: 'x', Text: "x", Mod: tea.ModShift}:      true,
		{Code: 'x', Text: "x", Mod: tea.ModHyper}:      false,
		{Code: 'x', Text: "x", Mod: tea.ModMeta}:       false,
		{Code: 'x', Text: "x", Mod: tea.ModScrollLock}: false,
	} {
		if got := IsText(*msg); got != want {
			t.Errorf("IsText(%q, mod %v) = %v, want %v", msg.String(), msg.Mod, got, want)
		}
	}
}

func TestGlyphs(t *testing.T) {
	t.Parallel()
	tests := []struct {
		k                      string
		text, symbols, compact string
	}{
		{"ctrl+s", "ctrl+s", "⌃S", "^S"},
		{"shift+tab", "shift+tab", "⇧⇥", "S-tab"},
		{"enter", "enter", "↵", "ret"},
		{"alt+x", "alt+x", "⌥X", "M-x"},
		{"ctrl+alt+delete", "ctrl+alt+delete", "⌃⌥⌦", "^M-del"},
		{"g g", "g g", "g g", "g g"},
		{"space f", "space f", "␣ f", "spc f"},
		{"G", "G", "G", "G"},
		{"super+k", "super+k", "⌘K", "s-k"},
		{"f5", "f5", "f5", "f5"},
		{"home", "home", "home", "home"},
		{"meta+x", "meta+x", "meta+x", "m-x"},
		{"ctrl+meta+x", "ctrl+meta+x", "⌃meta+X", "^m-X"},
	}
	for _, tt := range tests {
		for name, set := range map[string]struct {
			g    GlyphSet
			want string
		}{"text": {Text, tt.text}, "symbols": {Symbols, tt.symbols}, "compact": {Compact, tt.compact}} {
			if got := set.g.Format(tt.k); got != set.want {
				t.Errorf("%s.Format(%q) = %q, want %q", name, tt.k, got, set.want)
			}
		}
	}
}

func TestParse(t *testing.T) {
	t.Parallel()
	got, err := Parse("ctrl+shift+p g space")
	want := []Stroke{{Mod: tea.ModCtrl | tea.ModShift, Key: "p"}, {Key: "g"}, {Key: "space"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("Parse = %v, %v, want %v", got, err, want)
	}
	for i, s := range got {
		if w := []string{"ctrl+shift+p", "g", "space"}[i]; s.String() != w {
			t.Errorf("Stroke.String() = %q, want %q", s.String(), w)
		}
	}
	if _, err = Parse("shift+ctrl+p"); err == nil {
		t.Error("Parse took modifiers out of order")
	}
	if _, err = Parse(""); err == nil {
		t.Error("Parse took no key")
	}
	if s := (Stroke{Mod: tea.ModAlt, Key: "+"}).String(); s != "alt++" {
		t.Errorf("Stroke.String() = %q, want alt++", s)
	}
}

// TestStrokeMsg checks that the message of a stroke has the String the
// stroke was parsed from, and that a binding on that key matches it.
func TestStrokeMsg(t *testing.T) {
	t.Parallel()
	keys := []string{"g", "G", ":", "space", "ctrl+space", "ctrl+r", "alt+b", "ctrl+shift+z", "👍🏽", "?", "backspace", "esc", "f5", "shift+tab", "alt++"}
	for _, n := range names() {
		keys = append(keys, n)
		if !strings.HasSuffix(n, "ctrl") { // a ctrl key pressed with ctrl is written as the key alone
			keys = append(keys, "ctrl+"+n)
		}
	}
	for _, k := range keys {
		st, err := Parse(k)
		if err != nil {
			continue
		}
		msg := st[0].Msg()
		if msg.String() != k {
			t.Errorf("Parse(%q).Msg().String() = %q", k, msg.String())
		}
		if !New("x", "x", k).Matches(msg) {
			t.Errorf("binding on %q doesn't match its own Msg", k)
		}
	}
}

// TestStrokeMsgKey checks that a stroke is a press of the key that types it, and not one of
// the keypad's with the same name.
func TestStrokeMsgKey(t *testing.T) {
	t.Parallel()
	for k, want := range map[string]tea.Key{
		"0":      {Code: '0', Text: "0"},
		"+":      {Code: '+', Text: "+"},
		"/":      {Code: '/', Text: "/"},
		"alt+1":  {Code: '1', Mod: tea.ModAlt},
		"enter":  {Code: tea.KeyEnter},
		"up":     {Code: tea.KeyUp},
		"pgdown": {Code: tea.KeyPgDown},
		"delete": {Code: tea.KeyDelete},
	} {
		st, err := Parse(k)
		if err != nil {
			t.Fatal(err)
		}
		if got := tea.Key(st[0].Msg()); got != want {
			t.Errorf("%q is %#v, want %#v", k, got, want)
		}
	}
}

// TestSetGlyphs isn't parallel because it changes the program's glyphs. The
// parallel tests only read them after it is done.
func TestSetGlyphs(t *testing.T) {
	b := New("x", "x", "ctrl+s")
	if Format("ctrl+s") != "ctrl+s" || b.Glyph() != "ctrl+s" {
		t.Fatal("keys aren't written as text by default")
	}
	SetGlyphs(Symbols)
	t.Cleanup(func() { SetGlyphs(Text) })
	if Format("ctrl+s g") != "⌃S g" || b.Glyph() != "⌃S" {
		t.Errorf("SetGlyphs(Symbols): Format = %q, Glyph = %q", Format("ctrl+s g"), b.Glyph())
	}
	if b.WithHelp("save").Glyph() != "save" || New("x", "x").Glyph() != "" {
		t.Error("Binding.Glyph doesn't keep its help, or has a key with none")
	}

	mac := Text
	mac.Super = "cmd+"
	mac.Names = map[string]string{"enter": "return"}
	SetGlyphs(mac)
	if got := Format("super+k"); got != "cmd+k" {
		t.Errorf("a set of the app's own: Format = %q, want cmd+k", got)
	}

	// Only SetGlyphs changes the program's glyphs. Changing the names given
	// to it, or those that Glyphs returned, has no effect.
	mac.Names["enter"] = "ret"
	Glyphs().Names["enter"] = "⏎"
	if got := Format("enter"); got != "return" {
		t.Errorf("names changed outside SetGlyphs: Format = %q, want return", got)
	}
}

func TestConflicts(t *testing.T) {
	t.Parallel()
	up := New("t.up", "up", "up", "k")
	prev := New("t.prev", "previous", "k", "ctrl+p")
	top := New("t.top", "first", "g g")
	goTo := New("t.goto", "go to", "g")
	again := New("t.up", "up", "k") // the same action, twice
	off := New("t.off", "off", "k").WithDisabled(true)

	got := Conflicts(up, prev, top, goTo, again, off)
	if len(got) != 2 {
		t.Fatalf("Conflicts = %+v, want 2", got)
	}
	ids := func(c Conflict) []string {
		var out []string
		for _, b := range c.Bindings {
			out = append(out, b.ID)
		}
		return out
	}
	if c := got[0]; c.Key != "k" || c.Prefix || !slices.Equal(ids(c), []string{"t.up", "t.prev"}) {
		t.Errorf("first conflict = %+v", c)
	}
	if c := got[1]; c.Key != "g" || !c.Prefix || !slices.Equal(ids(c), []string{"t.goto", "t.top"}) {
		t.Errorf("second conflict = %+v", c)
	}
	if apart := Conflicts(up, top); len(apart) != 0 {
		t.Errorf("Conflicts of apart bindings = %+v", apart)
	}
}

func TestHandler(t *testing.T) {
	t.Parallel()
	b := New("t.run", "run", "r")
	ran := 0
	do := Do(b, func() tea.Cmd { ran++; return nil })
	if _, used := do.Run(); !used || ran != 1 {
		t.Error("Do didn't run")
	}
	if got, ok := do.Binding(); !ok || got.ID != "t.run" {
		t.Error("Do has no binding")
	}
	if _, used := Do(b, func() tea.Cmd { return on.Pass }).Run(); used {
		t.Error("a handler returning on.Pass used the key")
	}
	if _, used := Show(b).Run(); used || !Show(b).Shows() {
		t.Error("Show ran")
	}
	active := true
	when := do.When(func() bool { return active })
	if !when.Active() {
		t.Error("When true isn't active")
	}
	active = false
	if when.Active() {
		t.Error("When false is active")
	}
	fn := Func(func(msg tea.KeyPressMsg) (tea.Cmd, bool) { return nil, msg.Text == "a" })
	if _, used := fn.Handle(tea.KeyPressMsg{Code: 'a', Text: "a"}); !used || !fn.IsFunc() {
		t.Error("Func didn't take a")
	}
	if _, ok := fn.Binding(); ok {
		t.Error("Func has a binding")
	}
	if Captures(CaptureAll).Capture() != CaptureAll || do.Capture() != CaptureNone {
		t.Error("wrong capture")
	}
}

// lookup is a [Lookup] that rebinds by ID, as an app's keymap does.
type lookup struct {
	keys map[string][]string
	ver  uint64
}

func (l *lookup) Resolve(b Binding) Binding {
	if k, ok := l.keys[b.ID]; ok {
		b.Keys, b.Help = k, ""
	}
	return b
}

func (l *lookup) Version() uint64 { return l.ver }

type keymap struct {
	Up, Down Binding
	Inner    struct{ Pick Binding }
	private  Binding //nolint:unused // left out by All
}

// TestKeysOrder checks that the app's keys replace, by ID, those set where
// the widget is built. It also checks that Disabled holds through that, and
// that the next Get picks up a change to the lookup.
func TestKeysOrder(t *testing.T) {
	t.Parallel()
	own := keymap{Up: New("t.up", "up", "up"), Down: New("t.down", "down", "down")}
	own.Inner.Pick = New("t.pick", "pick", "enter")
	own.Up.Keys = []string{"k"} // the change made where the widget is built
	own.Down.Disabled = true
	k := NewKeys(own)
	l := &lookup{keys: map[string][]string{"t.up": {"w"}, "t.down": {"s"}}}
	k.Use(l)
	if got := k.Get(); got.Up.Keys[0] != "w" || got.Down.Keys[0] != "s" || !got.Down.Disabled {
		t.Errorf("resolved wrong: %+v", got)
	}
	l.keys["t.pick"], l.ver = []string{"p"}, 1
	if got := k.Get(); got.Inner.Pick.Keys[0] != "p" || k.Sync() {
		t.Error("a lookup change wasn't taken once")
	}
	for _, km := range []any{own, &own} {
		if ids := All(km); len(ids) != 3 || ids[2].ID != "t.pick" {
			t.Errorf("All = %v", ids)
		}
	}
	if len(All(own.Up)) != 1 || len(All([]Binding{own.Up, own.Down})) != 2 {
		t.Error("All of a binding or a slice is wrong")
	}
}

func TestMap(t *testing.T) {
	t.Parallel()
	Register(struct{ Up, Down Binding }{New("map.up", "up", "up", "k"), New("map.down", "down", "down", "j")})
	Register(New("map.up", "another up", "w")) // the first is kept
	Register([]Binding{New("map.extra", "extra", "x")})

	if b, ok := Default("map.up"); !ok || b.Label != "up" {
		t.Errorf("Default = %+v, %v", b, ok)
	}
	if !slices.ContainsFunc(Registered(), func(b Binding) bool { return b.ID == "map.down" }) {
		t.Error("Registered is missing map.down")
	}

	m, err := NewMap(map[string][]string{
		"map.up":    {"ctrl+p"},
		"map.nope":  {"x"},
		"map.down":  {"alt+ctrl+n"}, // out of order
		"map.empty": nil,
	})
	if err == nil || !strings.Contains(err.Error(), `"map.nope"`) || !strings.Contains(err.Error(), "map.down") {
		t.Errorf("NewMap error = %v", err)
	}
	up := New("map.up", "up", "up", "k").WithHelp("↑/k")
	if got := m.Resolve(up); !slices.Equal(got.Keys, []string{"ctrl+p"}) || got.Help != "" {
		t.Errorf("Resolve = %+v", got)
	}
	if got := m.Resolve(up.WithDisabled(true)); got.Enabled() {
		t.Error("rebinding turned a disabled binding on")
	}
	down := New("map.down", "down", "down")
	if got := m.Resolve(down); !slices.Equal(got.Keys, []string{"down"}) {
		t.Errorf("an override in error applied: %+v", got)
	}

	v := m.Version()
	if err = m.Bind("map.down", "J"); err != nil || m.Version() == v || m.Resolve(down).Keys[0] != "J" {
		t.Errorf("Bind = %v", err)
	}
	if err = m.Bind("map.down"); err != nil || m.Resolve(down).Enabled() {
		t.Error("binding to no keys didn't turn it off")
	}
	if m.Bind("map.nope", "x") == nil || m.Bind("map.down", "shift+j") == nil {
		t.Error("Bind took an unknown ID or an invalid key")
	}
	m.Reset("map.down")
	if got := m.Resolve(down); got.Keys[0] != "down" {
		t.Errorf("Reset left %+v", got)
	}
	over := m.Overrides()
	over["map.up"][0] = "changed"
	if m.Resolve(up).Keys[0] != "ctrl+p" || len(over) != 1 {
		t.Error("Overrides shares its slices, or has the wrong keys")
	}

	var zero Map
	if zero.Resolve(up).Keys[0] != "up" || zero.Bind("map.up", "u") != nil || zero.Resolve(up).Keys[0] != "u" {
		t.Error("the zero Map isn't ready to use")
	}
	var nilMap *Map
	if nilMap.Resolve(up).Keys[0] != "up" || nilMap.Version() != 0 {
		t.Error("a nil Map doesn't resolve to the defaults")
	}
}

func TestRegisterPanics(t *testing.T) {
	t.Parallel()
	for name, b := range map[string]Binding{
		"no ID":   New("", "x", "x"),
		"bad key": New("reg.bad", "x", "shift+x"),
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: Register didn't panic", name)
				}
			}()
			Register(b)
		}()
	}
}

func TestMapConflicts(t *testing.T) {
	t.Parallel()
	Register(struct{ Up, Down Binding }{New("conf.up", "up", "k"), New("conf.down", "down", "j")})
	Register(New("conf.other", "other", "x")) // a scope of its own
	down := New("conf.down", "down", "j")

	m, err := NewMap(map[string][]string{"conf.down": {"k"}})
	if err == nil || !strings.Contains(err.Error(), `"k"`) || !strings.Contains(err.Error(), "conf.up, conf.down") {
		t.Errorf("NewMap error = %v", err)
	}
	if got := m.Resolve(down); got.Keys[0] != "k" {
		t.Errorf("an override that conflicts didn't apply: %+v", got)
	}
	if got := m.Conflicts(); len(got) != 1 || got[0].Key != "k" {
		t.Errorf("Conflicts = %+v", got)
	}

	if err = m.Bind("conf.down", "j"); err != nil || len(m.Conflicts()) != 0 {
		t.Errorf("Bind back = %v, conflicts %+v", err, m.Conflicts())
	}
	if err = m.Bind("conf.up", "j j"); err != nil {
		t.Errorf("a sequence on the start of another binding was reported: %v", err)
	}
	if err = m.Bind("conf.other", "j"); err != nil {
		t.Errorf("a key of another scope was reported: %v", err)
	}
	if err = m.Bind("conf.up", "j"); err == nil {
		t.Error("Bind onto a key of its scope wasn't reported")
	}
}

// Bindings that share a key by default take turns, so they can share any. Another binding
// can't have that key too.
func TestMapConflictsByDefault(t *testing.T) {
	t.Parallel()
	Register([]Binding{
		New("turns.open", "open", "enter", "o"), New("turns.keep", "keep", "enter"), New("turns.next", "next", "n"),
	})
	ours := func(m *Map) (out []string) {
		for _, c := range m.Conflicts() {
			if ids := strings.Join(conflictIDs(c), " "); strings.HasPrefix(ids, "turns.") {
				out = append(out, c.Key+": "+ids)
			}
		}
		return out
	}

	m := &Map{}
	if got := ours(m); got != nil {
		t.Errorf("the defaults conflict: %q", got)
	}
	if err := m.Set(map[string][]string{"turns.keep": {"enter", "f2"}, "turns.open": {"f2"}}); err != nil {
		t.Errorf("sharing another key was reported: %v", err)
	}
	if err := m.Bind("turns.next", "f2"); err == nil {
		t.Error("a third binding on the key wasn't reported")
	}
	if got := ours(m); !slices.Equal(got, []string{"f2: turns.open turns.keep turns.next"}) {
		t.Errorf("conflicts = %q", got)
	}
}

func TestScopes(t *testing.T) {
	t.Parallel()
	Register([]Binding{New("scoped.a", "a", "g"), New("scoped.b", "b", "g g")})
	Register(New("scoped.c", "c", "c"))
	Register([]Binding{New("scoped.b", "another b", "x"), New("scoped.d", "d", "d")})
	ours := func() (out []string) {
		for _, scope := range Scopes() {
			var in []string
			for _, b := range scope {
				if strings.HasPrefix(b.ID, "scoped.") {
					in = append(in, b.ID+"="+strings.Join(b.Keys, ","))
				}
			}
			if in != nil {
				out = append(out, strings.Join(in, " "))
			}
		}
		return out
	}
	want := []string{"scoped.a=g scoped.b=g g", "scoped.c=c", "scoped.b=g g scoped.d=d"}
	if got := ours(); !slices.Equal(got, want) {
		t.Errorf("scopes = %q, want %q", got, want)
	}
	for _, scope := range Scopes() {
		scope[0] = Binding{} // they're the caller's own
	}
	if got := ours(); !slices.Equal(got, want) {
		t.Errorf("after they were changed, scopes = %q, want %q", got, want)
	}
}

func TestHandlerConflicts(t *testing.T) {
	t.Parallel()
	a, b := New("hc.a", "a", "x"), New("hc.b", "b", "x", "y")
	run := func() tea.Cmd { return nil }
	if got := HandlerConflicts(Do(a, run), Do(b, run)); len(got) != 1 || got[0].Key != "x" {
		t.Errorf("HandlerConflicts = %+v", got)
	}
	if got := HandlerConflicts(Show(a), Do(b, run)); len(got) != 0 {
		t.Errorf("a shown binding, which takes no keys, conflicted: %+v", got)
	}
	if got := HandlerConflicts(Do(a, run).When(func() bool { return true }), Do(b, run)); len(got) != 0 {
		t.Errorf("a binding with When conflicted: %+v", got)
	}
	if got := HandlerConflicts(Do(New("hc.go", "go", "g"), run), Do(New("hc.top", "top", "g g"), run), Func(nil)); len(got) != 0 {
		t.Errorf("a sequence and a binding on its start conflicted: %+v", got)
	}
}

// TestKeymapLists checks that All and Keys visit arrays and slices, both of
// bindings and of structs of bindings. It also checks that applying a lookup
// to a widget's keymap doesn't change the keymap it was given.
func TestKeymapLists(t *testing.T) {
	t.Parallel()
	type pane struct{ Open Binding }
	type km struct {
		Tools [2]Binding
		More  []Binding
		Panes []pane
	}
	own := km{
		Tools: [2]Binding{New("list.one", "one", "1"), New("list.two", "two", "2")},
		More:  []Binding{New("list.more", "more", "m")},
		Panes: []pane{{New("list.pane", "pane", "p")}},
	}
	var ids []string
	for _, b := range All(own) {
		ids = append(ids, b.ID)
	}
	if !slices.Equal(ids, []string{"list.one", "list.two", "list.more", "list.pane"}) {
		t.Errorf("All = %v", ids)
	}
	if got := All([3]Binding{New("a", "a", "a"), New("b", "b", "b"), New("c", "c", "c")}); len(got) != 3 {
		t.Errorf("All of an array = %v", got)
	}

	k := NewKeys(own)
	k.Use(&lookup{keys: map[string][]string{"list.more": {"M"}, "list.pane": {"P"}, "list.two": {"T"}}})
	got := k.Get()
	if got.More[0].Keys[0] != "M" || got.Panes[0].Open.Keys[0] != "P" || got.Tools[1].Keys[0] != "T" {
		t.Errorf("resolved %+v", got)
	}
	if own.More[0].Keys[0] != "m" || own.Panes[0].Open.Keys[0] != "p" {
		t.Error("resolving changed the widget's own keymap")
	}
}

// TestEach checks that Each changes a keymap's bindings in place, but not
// those of the keymap it was copied from.
func TestEach(t *testing.T) {
	t.Parallel()
	type keymap struct {
		Up   Binding
		More []Binding
		In   struct{ Down Binding }
	}
	own := keymap{Up: New("t.up", "up", "up"), More: []Binding{New("t.x", "x", "x")}}
	own.In.Down = New("t.down", "down", "down")
	km := own
	n := 0
	Each(&km, func(b *Binding) { *b = b.WithHidden(); n++ })
	if n != 3 || !km.Up.Hidden || !km.More[0].Hidden || !km.In.Down.Hidden {
		t.Fatalf("Each visited %d bindings: %+v", n, km)
	}
	if own.More[0].Hidden {
		t.Fatal("Each changed the slice of the keymap km was copied from")
	}
	defer func() {
		if recover() == nil {
			t.Fatal("Each took a keymap that isn't a pointer")
		}
	}()
	Each(km, func(*Binding) {})
}

// TestResolveKeepsHelpClass checks that rebinding changes only a binding's
// keys and Help, and keeps how help lists it.
func TestResolveKeepsHelpClass(t *testing.T) {
	t.Parallel()

	b := Register(New("class.down", "down", "down").WithHelp("↓").WithGroup("move").WithSecondary().WithOrder(-1).WithWeight(2))
	m, err := NewMap(map[string][]string{"class.down": {"w"}})
	if err != nil {
		t.Fatal(err)
	}
	b = m.Resolve(b)
	if b.Group != "move" || !b.Secondary || b.Order != -1 || b.Weight != 2 || b.Help != "" || b.Keys[0] != "w" {
		t.Fatalf("resolved: %+v", b)
	}
}

// TestSwallow checks that Swallow takes every key, so that the handlers
// after it get none.
func TestSwallow(t *testing.T) {
	t.Parallel()

	s := Swallow()
	if !s.Swallows() || !s.IsFunc() || Func(nil).Swallows() {
		t.Fatalf("Swallows %v, IsFunc %v", s.Swallows(), s.IsFunc())
	}
	ran := false
	after := Do(New("t.q", "q", "q"), func() tea.Cmd { ran = true; return nil })
	if _, used := Run(tea.KeyPressMsg{Code: 'q', Text: "q"}, s, after); !used || ran {
		t.Fatalf("used %v, ran the handler after it %v", used, ran)
	}
}

func TestTypesText(t *testing.T) {
	t.Parallel()

	for k, want := range map[string]bool{
		"q": true, "G": true, "space": true, "space f": true, "g g": true,
		"ctrl+a": false, "enter": false, "up": false, "alt+x": false, "": false,
	} {
		if got := TypesText(k); got != want {
			t.Errorf("TypesText(%q) = %v, want %v", k, got, want)
		}
	}
}

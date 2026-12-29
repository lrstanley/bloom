// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package dropdown

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"bloomfx.dev/bloom/key"
	tea "charm.land/bubbletea/v2"
)

// shown returns the labels of the options the menu shows, in order. The row
// that creates an option starts with "+", the row that says options are
// loading is "…", and an error starts with "!".
func shown(c *Combo[string]) []string {
	var out []string
	src := c.list.Source()
	for i := range src.Len() {
		switch k := src.Item(i).Key; k {
		case keyCreate:
			out = append(out, "+"+src.Item(i).Title)
		case keyLoading:
			out = append(out, "…")
		case keyFailed:
			out = append(out, "!"+src.Item(i).Title)
		default:
			if o := c.option(k); o != nil {
				out = append(out, o.Label)
			}
		}
	}
	return out
}

func TestComboMatches(t *testing.T) {
	t.Parallel()

	c := NewCombo(services()...)
	r := newComboRig(c, 50, 16, 1)
	if c.IsOpen() {
		t.Fatal("the menu opened before anything was typed")
	}
	r.typing("kbn")
	if !c.IsOpen() {
		t.Fatal("typing didn't open the menu")
	}
	if got := shown(c); !slices.Equal(got, []string{"k8s-bundle-ctl", "kube-bench"}) {
		t.Fatalf("kbn shows %v", got)
	}
	// The letters that matched are highlighted, given as byte offsets into
	// the label.
	if got := c.lit("kube-bench"); !slices.Equal(got, []int{0, 2, 7}) {
		t.Fatalf("kube-bench matched at %v", got)
	}

	// Contains needs each word typed to appear whole in the label, unlike
	// the fuzzy matcher.
	c.Matcher(containsMatcher)
	if got := shown(c); len(got) != 0 {
		t.Fatalf("contains kbn shows %v", got)
	}
	if got := r.draw(); !strings.Contains(got, "No matches") {
		t.Fatalf("no matches isn't said:\n%s", got)
	}
}

func TestComboStrict(t *testing.T) {
	t.Parallel()

	c := NewCombo(services()...)
	r := newComboRig(c, 50, 16, 1)
	r.typing("kbn").key("down").key("enter")
	if v, ok := c.Value(); !ok || v != "kube-bench" || c.Text() != "kube-bench" || c.IsOpen() {
		t.Fatalf("enter picked %q (%v), text %q, open %v", v, ok, c.Text(), c.IsOpen())
	}
	if got := r.take(); len(got) != 1 || got[0] != (ChangeMsg[string]{ID: c.ID(), Index: 2, Value: "kube-bench", Text: "kube-bench"}) {
		t.Fatalf("enter sent %v", got)
	}

	// Text that isn't an option is replaced when the focus leaves.
	r.key("end").typing("zzz")
	r.focus.Clear()
	r.update(nil)
	if c.Text() != "kube-bench" || c.IsOpen() {
		t.Fatalf("leaving kept %q, open %v", c.Text(), c.IsOpen())
	}
	if got := r.take(); len(got) != 0 {
		t.Fatalf("putting the value back sent %v", got)
	}

	// Emptying the text with nothing picked changes nothing.
	c.Clear().Focus()
	r.typing("k").key("backspace")
	r.focus.Clear()
	r.update(nil)
	if got := r.take(); len(got) != 0 {
		t.Fatalf("emptying, with none picked, sent %v", got)
	}

	// An option's label picks it, whatever its case.
	c.Focus()
	r.key("ctrl+u").typing("SEARCH-INDEXER").key("esc").key("enter")
	if v, _ := c.Value(); v != "search-indexer" || c.Text() != "search-indexer" {
		t.Fatalf("the label typed picked %q, text %q", v, c.Text())
	}

	// Empty text clears the value.
	r.key("ctrl+u").key("esc").key("enter")
	if _, ok := c.Value(); ok {
		t.Fatal("nothing typed kept a value")
	}
	if got := r.take(); len(got) != 2 || got[1] != (ChangeMsg[string]{ID: c.ID(), Index: -1}) {
		t.Fatalf("clearing sent %v", got)
	}
}

func TestComboFreeText(t *testing.T) {
	t.Parallel()

	c := NewCombo(services()...).Strict(false)
	r := newComboRig(c, 50, 16, 1)
	// Enter takes the text as it is until the cursor moves, even though an
	// option matches.
	r.typing("check").key("enter")
	if _, ok := c.Value(); ok || c.Text() != "check" || c.IsOpen() {
		t.Fatalf("free text picked an option, text %q, open %v", c.Text(), c.IsOpen())
	}
	if got := r.take(); len(got) != 1 || got[0] != (ChangeMsg[string]{ID: c.ID(), Index: -1, Text: "check"}) {
		t.Fatalf("enter sent %v", got)
	}
	r.typing("o").key("down").key("up").key("enter")
	if v, _ := c.Value(); v != "checkout-api" {
		t.Fatalf("the cursor moved, enter picked %q", v)
	}
	// When the focus leaves with other text typed, the text becomes the
	// value and no option is picked.
	r.key("ctrl+u").typing("my-new-thing")
	r.focus.Clear()
	r.update(nil)
	if _, ok := c.Value(); ok || c.Text() != "my-new-thing" {
		t.Fatalf("leaving kept %q", c.Text())
	}
	if got := r.take(); len(got) != 2 || got[1] != (ChangeMsg[string]{ID: c.ID(), Index: -1, Text: "my-new-thing"}) {
		t.Fatalf("leaving sent %v", got)
	}
}

func TestComboGhost(t *testing.T) {
	t.Parallel()

	c := NewCombo(services()...)
	r := newComboRig(c, 50, 16, 1)
	r.typing("che")
	if g := c.Input().Ghost(); g != "ckout-api" {
		t.Fatalf("ghost %q", g)
	}
	// An option that matches but doesn't start with what's typed has no
	// ghost text.
	r.key("ctrl+u").typing("api")
	if g := c.Input().Ghost(); g != "" {
		t.Fatalf("ghost %q for a match inside a label", g)
	}
	// The ghost text follows the cursor, and tab picks its option.
	r.key("ctrl+u").typing("b")
	if g := c.Input().Ghost(); g != "illing-worker" {
		t.Fatalf("ghost %q", g)
	}
	r.key("tab")
	if v, _ := c.Value(); v != "billing-worker" || c.Text() != "billing-worker" || c.IsOpen() {
		t.Fatalf("tab picked %q, text %q, open %v", v, c.Text(), c.IsOpen())
	}
	// With the menu closed there is no ghost text, and right moves
	// the caret.
	r.key("ctrl+u").typing("k").key("esc")
	if g := c.Input().Ghost(); g != "" {
		t.Fatalf("ghost %q with the menu closed", g)
	}
	r.key("left").key("right")
	if v, _ := c.Value(); v != "billing-worker" {
		t.Fatalf("right picked %q with no ghost", v)
	}
}

func TestComboGhostOnly(t *testing.T) {
	t.Parallel()

	c := NewCombo(services()...).GhostOnly(true)
	r := newComboRig(c, 50, 16, 1)
	r.key("down")
	if c.IsOpen() {
		t.Fatal("the menu opened")
	}
	r.typing("k")
	if c.IsOpen() || c.Input().Ghost() != "ube-bench" {
		t.Fatalf("open %v, ghost %q", c.IsOpen(), c.Input().Ghost())
	}
	// Down and up go through the options that complete what's typed.
	r.key("down")
	if g := c.Input().Ghost(); g != "8s-bundle-ctl" {
		t.Fatalf("down: ghost %q", g)
	}
	r.key("right")
	if v, _ := c.Value(); v != "k8s-bundle-ctl" {
		t.Fatalf("right picked %q", v)
	}
	// Enter picks the option of the ghost text, because the combo is strict.
	r.key("ctrl+u").typing("se").key("enter")
	if v, _ := c.Value(); v != "search-indexer" {
		t.Fatalf("enter picked %q", v)
	}
}

func TestComboClose(t *testing.T) {
	t.Parallel()

	c := NewCombo(services()...)
	r := newComboRig(c, 50, 16, 1)
	r.typing("e").key("esc")
	if c.IsOpen() {
		t.Fatal("esc left the menu open")
	}
	// Typing opens the menu again, and so does down.
	r.typing("r")
	if !c.IsOpen() {
		t.Fatal("typing didn't open the menu again")
	}
	r.key("esc").key("down")
	if !c.IsOpen() || !slices.Equal(shown(c), []string{"billing-worker", "search-indexer", "legacy-proxy"}) {
		t.Fatalf("down: open %v, shows %v", c.IsOpen(), shown(c))
	}
}

func TestComboDisabledOption(t *testing.T) {
	t.Parallel()

	c := NewCombo(services()...)
	r := newComboRig(c, 50, 16, 1)
	r.typing("proxy")
	if got := shown(c); !slices.Equal(got, []string{"legacy-proxy"}) {
		t.Fatalf("proxy shows %v", got)
	}
	r.key("enter")
	if _, ok := c.Value(); ok {
		t.Fatal("a disabled option was picked")
	}
	if c.Text() != "" {
		t.Fatalf("text %q left after enter", c.Text())
	}
}

func TestComboCreate(t *testing.T) {
	t.Parallel()

	var created []string
	c := NewCombo(services()...)
	c.OnCreate(func(msg CreateMsg) tea.Cmd {
		created = append(created, msg.Text)
		c.SetOptions(append(c.Options(), Option[string]{Value: msg.Text})...)
		c.SetValue(msg.Text)
		return nil
	})
	r := newComboRig(c, 50, 16, 1)
	r.typing("kbn")
	if got := shown(c); !slices.Equal(got, []string{"k8s-bundle-ctl", "kube-bench", "+kbn"}) {
		t.Fatalf("kbn shows %v", got)
	}
	r.key("down").key("down").key("enter")
	if !slices.Equal(created, []string{"kbn"}) || c.Text() != "kbn" {
		t.Fatalf("created %v, text %q", created, c.Text())
	}
	if v, _ := c.Value(); v != "kbn" {
		t.Fatalf("the option created isn't picked: %q", v)
	}
	// It doesn't offer to create text that is already an option's label.
	r.key("ctrl+u").typing("KBN")
	if got := shown(c); slices.Contains(got, "+KBN") {
		t.Fatalf("KBN shows %v", got)
	}

	// Without OnCreate, it sends a CreateMsg. A free text combo also takes
	// the text.
	f := NewCombo(services()...).Strict(false).Creatable(true)
	r = newComboRig(f, 50, 16, 1)
	r.typing("new").key("down").key("enter")
	got := r.take()
	if len(got) != 2 || got[0] != (ChangeMsg[string]{ID: f.ID(), Index: -1, Text: "new"}) || got[1] != (CreateMsg{ID: f.ID(), Text: "new"}) {
		t.Fatalf("create sent %v", got)
	}
}

func TestComboRecent(t *testing.T) {
	t.Parallel()

	c := NewCombo(services()...).Recent(2)
	r := newComboRig(c, 50, 16, 1)
	for _, q := range []string{"kube", "check", "search"} {
		r.key("ctrl+u").typing(q).key("enter")
	}
	recent := func() []string {
		var out []string
		for _, o := range c.RecentOptions() {
			out = append(out, o.Value)
		}
		return out
	}
	if got := recent(); !slices.Equal(got, []string{"search-indexer", "checkout-api"}) {
		t.Fatalf("recent %v", got)
	}
	// While nothing is typed, the recent options come first under their
	// heading, with the cursor on the value picked. They aren't repeated
	// among the options after them.
	r.key("ctrl+u")
	src := c.list.Source()
	if src.Item(0).Title != "Recent" || !slices.Equal(shown(c)[:3], []string{"search-indexer", "checkout-api", "billing-worker"}) {
		t.Fatalf("empty shows %v", shown(c))
	}
	if strings.Count(strings.Join(shown(c), ","), "checkout-api") != 1 {
		t.Fatalf("a recent option shows twice: %v", shown(c))
	}
	// A recent option doesn't have to be one of the options.
	c.Clear().SetRecent(Option[string]{Value: "gone", Label: "gone-service"})
	r.key("enter")
	if v, _ := c.Value(); v != "gone" {
		t.Fatalf("picked %q from the recent options", v)
	}
}

func TestComboLoad(t *testing.T) {
	t.Parallel()

	var asked []string
	var ctxs []context.Context
	c := NewCombo[string]().Load(func(ctx context.Context, q string) ([]Option[string], error) {
		ctxs = append(ctxs, ctx)
		asked = append(asked, q)
		if q == "zz" {
			return nil, errors.New("registry unreachable")
		}
		var out []Option[string]
		for _, o := range services() {
			if strings.Contains(o.Value, q) {
				out = append(out, o)
			}
		}
		return out, nil
	})
	r := newComboRig(c, 50, 16, 1)
	r.hold = true
	r.key("down")
	if got := shown(c); !c.IsOpen() || !slices.Equal(got, []string{"…"}) {
		t.Fatalf("opening, open %v, shows %v", c.IsOpen(), got)
	}
	if got := r.draw(); !strings.Contains(got, "Searching…") {
		t.Fatalf("the loading row doesn't show:\n%s", got)
	}
	r.release()
	if len(shown(c)) != 6 {
		t.Fatalf("loaded, shows %v", shown(c))
	}

	// While options load, the ones the combo has are matched to what's
	// typed. Only the answer to the last request counts.
	r.hold = true
	r.typing("ch")
	if got := shown(c); !slices.Equal(got, []string{"checkout-api", "kube-bench", "search-indexer", "…"}) {
		t.Fatalf("loading ch shows %v", got)
	}
	// The request for "c" was replaced, so it's canceled. The one for
	// "ch" isn't.
	if len(ctxs) != 3 || ctxs[1].Err() == nil || ctxs[2].Err() != nil {
		t.Fatalf("contexts %v", ctxs)
	}
	r.release()
	if got := shown(c); !slices.Equal(got, []string{"checkout-api", "kube-bench", "search-indexer"}) {
		t.Fatalf("ch loaded shows %v", got)
	}
	if ctxs[2].Err() == nil {
		t.Fatal("the context of the options that arrived wasn't released")
	}
	if !slices.Equal(asked, []string{"", "c", "ch"}) {
		t.Fatalf("asked %v", asked)
	}

	// An error shows in the menu.
	r.key("ctrl+u").typing("zz")
	if got := shown(c); !slices.Equal(got, []string{"!registry unreachable"}) {
		t.Fatalf("an error shows %v", got)
	}

	// Options that arrive after a pick don't open the menu again.
	r.key("ctrl+u").typing("kube")
	r.hold = true
	r.key("backspace").key("enter")
	r.release()
	if v, _ := c.Value(); v != "kube-bench" || c.IsOpen() {
		t.Fatalf("after the pick, value %q, open %v", v, c.IsOpen())
	}

	// Setting another function while options load removes the loading row,
	// and drops what the previous function returns.
	r.hold = true
	r.key("ctrl+u").typing("x")
	held := ctxs[len(ctxs)-1]
	c.Load(func(context.Context, string) ([]Option[string], error) { return nil, nil })
	if held.Err() == nil {
		t.Fatal("another function didn't cancel the request on its way")
	}
	r.release()
	if got := shown(c); slices.Contains(got, "…") || c.loading || len(c.Options()) != 1 {
		t.Fatalf("after another function, shows %v, loading %v, options %v", got, c.loading, c.Options())
	}
}

func TestComboOwnKeys(t *testing.T) {
	t.Parallel()

	// A program that routes keys itself passes them to HandleKey.
	c := NewCombo(services()...)
	newComboRig(c, 50, 16, 1)
	for _, k := range []string{"k", "u", "b", "e"} {
		c.HandleKey(press(k), nil)
	}
	if !c.IsOpen() {
		t.Fatal("typing didn't open the menu")
	}
	cmd, used := c.HandleKey(press("enter"), nil)
	if !used {
		t.Fatal("enter wasn't used")
	}
	if msgs := flatten(cmd); !slices.Contains(msgs, tea.Msg(ChangeMsg[string]{ID: c.ID(), Index: 2, Value: "kube-bench", Text: "kube-bench"})) {
		t.Fatalf("enter sent %v", msgs)
	}
}

func TestComboRebind(t *testing.T) {
	t.Parallel()

	km, err := key.NewMap(map[string][]string{
		"combo.pick":   {"ctrl+o"},
		"combo.accept": {"ctrl+f"},
	})
	if err != nil {
		t.Fatal(err)
	}
	c := NewCombo(services()...).Rebind(km)
	r := newComboRig(c, 50, 16, 1)
	r.typing("kube").key("ctrl+f")
	if v, _ := c.Value(); v != "kube-bench" {
		t.Fatalf("the rebound accept picked %q", v)
	}
	r.key("ctrl+u").typing("che").key("enter")
	if v, _ := c.Value(); v != "kube-bench" || !c.IsOpen() {
		t.Fatalf("enter picked %q after pick was rebound, open %v", v, c.IsOpen())
	}
	r.key("ctrl+o")
	if v, _ := c.Value(); v != "checkout-api" {
		t.Fatalf("the rebound pick picked %q", v)
	}
}

func TestComboCallbacks(t *testing.T) {
	t.Parallel()

	var changed []string
	c := NewCombo(services()...).OnChange(func(m ChangeMsg[string]) tea.Cmd {
		changed = append(changed, m.Value)
		return nil
	})
	r := newComboRig(c, 50, 16, 1)
	r.typing("bill").key("enter")
	if !slices.Equal(changed, []string{"billing-worker"}) {
		t.Fatalf("changed %v", changed)
	}
	if got := r.take(); len(got) != 0 {
		t.Fatalf("with a callback, the combo sent %v", got)
	}
	// Setting the value from the program sends nothing.
	c.SetValue("kube-bench")
	c.SetText("search-indexer")
	if v, _ := c.Value(); v != "search-indexer" || len(changed) != 1 {
		t.Fatalf("SetText picked %q, changed %v", v, changed)
	}
}

func TestComboDisabled(t *testing.T) {
	t.Parallel()

	c := NewCombo(services()...).Disabled(true)
	r := newComboRig(c, 50, 16, 1)
	r.key("down").typing("k")
	if c.IsOpen() || c.Text() != "" || c.Focused() {
		t.Fatalf("disabled: open %v, text %q, focused %v", c.IsOpen(), c.Text(), c.Focused())
	}
}

// A menu that closes gives the focus back to the field, which Blur takes it from.
func TestComboBlurOpen(t *testing.T) {
	t.Parallel()

	for name, leave := range map[string]func(*comboRig){
		"blur":     func(r *comboRig) { r.run(r.c.Blur()) },
		"disabled": func(r *comboRig) { r.c.Disabled(true) },
	} {
		r := newComboRig(NewCombo(regions()...), 40, 16, 1)
		r.run(r.c.Open())
		r.draw()
		if !r.c.IsOpen() {
			t.Fatal("the menu didn't open")
		}
		leave(r)
		if r.c.IsOpen() || !r.focus.Current().IsZero() {
			t.Fatalf("%s: open %v, with the focus on %q", name, r.c.IsOpen(), r.focus.Current())
		}
	}
}

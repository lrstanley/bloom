// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package petals_test

import (
	"strings"
	"testing"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	"bloomfx.dev/petals/overlay"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// brackets returns an override that puts every button between open and end.
func brackets(open, end string) *style.Override {
	return style.NewOverride(style.WithStyles(func(_ style.Scope, st *control.ButtonStyles) {
		st.Open, st.Close = open, end
	}))
}

// An override around a petal changes the styles it makes from the theme. The
// nearest one wins, and styles given to the petal win over all of them.
func TestOverrideStyles(t *testing.T) {
	t.Parallel()

	button := func() *control.Button { return control.NewButton("Go") }
	in := func(o *style.Override, c bloom.Child) bloom.Child {
		return bloom.Box(lipgloss.NewStyle(), bloom.Column(c)).Override(o)
	}
	outer, inner := brackets("<", ">"), brackets("(", ")")
	own := control.DefaultButtonStyles(style.Default().Scope)
	own.Open, own.Close = "{", "}"

	for name, tt := range map[string]struct {
		tree bloom.Child
		want string
	}{
		"none":        {button(), " Go "},
		"override":    {in(outer, button()), "< Go >"},
		"nested":      {in(outer, in(inner, button())), "( Go )"},
		"styles":      {in(outer, button().Styles(own)), "{ Go }"},
		"styles func": {in(outer, button().StylesFunc(func(style.Scope) control.ButtonStyles { return own })), "{ Go }"},
		"restyled": {in(outer, button().StylesFunc(func(sc style.Scope) control.ButtonStyles {
			st := style.Restyle(sc, control.DefaultButtonStyles(sc))
			st.Close = "!"
			return st
		})), "< Go !"},
	} {
		ui := bloom.New()
		for range 2 {
			got := strings.TrimRight(ansi.Strip(ui.Render(12, 1, tt.tree)), " ")
			if got != strings.TrimRight(tt.want, " ") {
				t.Errorf("%s: drew %q, want %q", name, got, tt.want)
			}
		}
	}
}

// One petal drawn again without the override goes back to the theme.
func TestOverrideRemoved(t *testing.T) {
	t.Parallel()

	b, ui := control.NewButton("Go"), bloom.New()
	box := func(o *style.Override) string {
		return ansi.Strip(ui.Render(6, 1, bloom.Box(lipgloss.NewStyle(), b).Override(o)))
	}
	plain := box(nil)
	if got := box(brackets("<", ">")); got == plain {
		t.Error("the override does nothing")
	}
	if got := box(nil); got != plain {
		t.Errorf("drew %q without the override, want %q", got, plain)
	}
}

// A float attached to a node takes the overrides around that node, and not
// only the theme of the root.
func TestOverrideFloat(t *testing.T) {
	t.Parallel()

	ui := bloom.New(bloom.WithTheme(style.New(style.Default().Palette(), style.WithMotion(anim.Off))))
	f := overlay.New(ui, "button")
	f.Open()
	double := style.NewOverride(style.WithBorder(lipgloss.DoubleBorder()))
	tree := bloom.Box(lipgloss.NewStyle(), bloom.Column(f.Attach(bloom.Text("open").ID("button"), bloom.Text("content"))))
	if got := ui.Render(20, 6, tree); strings.Contains(got, "╔") {
		t.Errorf("a double line without the override:\n%s", got)
	}
	if got := ui.Render(20, 6, tree.Override(double)); !strings.Contains(got, "╔") {
		t.Errorf("no double line with the override:\n%s", got)
	}
}

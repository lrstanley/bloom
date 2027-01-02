// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package overlay

import (
	"strings"
	"testing"

	"bloomfx.dev/petals/input"
	"bloomfx.dev/petals/internal/widthtest"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	tea "charm.land/bubbletea/v2"
)

// TestDialogWidth has no text that wraps elsewhere, or is the widest, where an emoji is two
// cells: [bloom.Measure], which says how many rows a text takes, always measures it so.
func TestDialogWidth(t *testing.T) {
	t.Parallel()
	for name, set := range map[string]func(d *Dialog, heart string){
		"title": func(d *Dialog, heart string) { d.Title(heart + heart + " a title wider than what's below it " + heart) },
		"text": func(d *Dialog, heart string) {
			d.Title(heart + " Delete the release?").Text(heart + " It's gone.").Detail("No copy " + heart)
		},
		"buttons": func(d *Dialog, heart string) {
			d.Action(heart+" Discard", key.Binding{}, nil).Action("Save as "+heart, key.Binding{}, nil).Cancel(heart + " No")
		},
		"widest": func(d *Dialog, heart string) {
			d.Text(heart + " is all that makes it this wide " + heart).Detail(heart + " It's gone, and that makes it this wide " + heart)
		},
		"body": func(d *Dialog, heart string) {
			d.Text("Text.").Body(bloom.Text(strings.Repeat(heart+" body ", 9) + heart))
		},
		"input":   func(d *Dialog, heart string) { d.Input(input.NewText().Suffix(heart).Placeholder(heart)) },
		"require": func(d *Dialog, heart string) { d.Require(heart + "prod") },
		"mismatch": func(d *Dialog, heart string) {
			d.Require("prod " + heart)
			d.input.SetValue("dev " + heart)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, w := range []int{70, 40, 24} {
				widthtest.Check(t, w, 20, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
					st := DefaultDialogStyles(style.Default().Scope)
					st.Open, st.Close = style.Transition{}, style.Transition{}
					st.Ask, st.Partial, st.Mismatch = "%s "+heart, heart+" not yet", heart+" no match"
					d := NewDialog(nil, heart+" Delete?").SetID("d").Styles(st)
					set(d, heart)
					d.Open()
					return func() bloom.Child { return d.Attach(bloom.Text("page")) }, nil
				})
			}
		})
	}
}

func TestFloatWidth(t *testing.T) {
	t.Parallel()
	for _, w := range []int{40, 16} {
		widthtest.Check(t, w, 10, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
			f := New(nil, "trigger").SetID("f").Side(bloom.Right, bloom.Start)
			f.Styles(Styles{})
			f.Open()
			return func() bloom.Child {
				return bloom.Row(bloom.Auto(f.Attach(
					bloom.Auto(bloom.Text(heart+" open").ID("trigger")),
					bloom.Text(heart+" content that wraps "+heart),
				)))
			}, nil
		})
	}
}

func TestPopoverWidth(t *testing.T) {
	t.Parallel()
	for _, look := range []PopoverLook{Bordered, Borderless} {
		t.Run(look.String(), func(t *testing.T) {
			t.Parallel()
			for _, w := range []int{40, 20} {
				widthtest.Check(t, w, 12, func(heart string) (func() bloom.Child, func(tea.Msg) tea.Cmd) {
					st := PopoverStylesFor(style.Default().Scope, look)
					st.Open, st.Close = style.Transition{}, style.Transition{}
					p := NewPopover().SetID("p").Styles(st)
					p.Open()
					return func() bloom.Child {
						return bloom.Row(bloom.Auto(p.Attach(bloom.Text(heart+" open"), bloom.Text(heart+" content "+heart))))
					}, func(msg tea.Msg) tea.Cmd { cmd, _ := p.Update(msg, nil); return cmd }
				})
			}
		})
	}
}

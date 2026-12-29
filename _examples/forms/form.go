// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package main

import (
	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/control/dropdown"
	"bloomfx.dev/petals/form"
	"bloomfx.dev/petals/input"
	tea "charm.land/bubbletea/v2"
)

var languages = []string{
	"Go", "Rust", "Python", "TypeScript", "Zig",
	"Haskell", "OCaml", "Elixir", "Gleam", "Kotlin",
}

// profile is what the form fills in. Its fields are bound to these.
type profile struct {
	name, email, language string
}

// newForm returns the form that fills in p. It shares focus, and runs save once
// it's submitted. The button that would cancel it empties it instead.
func newForm(p *profile, focus *bloom.Focus, save func() tea.Cmd) *form.Form {
	opts := make([]dropdown.Option[string], len(languages))
	for i, l := range languages {
		opts[i] = dropdown.Option[string]{Value: l}
	}
	// In the language field, enter picks the language under the cursor. The rest
	// of the language that starts with what is typed shows as ghost text after it.
	// When the focus leaves, text that isn't one of the languages is replaced by
	// the last one picked.
	f := form.New(
		form.Field("Name", input.NewText().SetID(fieldName).Placeholder("Ada Lovelace")).Bind(&p.name),
		form.Field("Email", input.NewText().SetID(fieldEmail).Placeholder("ada@example.com")).Bind(&p.email),
		form.Field("Language", dropdown.NewCombo(opts...).SetID(fieldLanguage).Placeholder("start typing…")).Bind(&p.language),
	)
	return f.Title("Profile").Framed(true).SetID(formProfile).FocusFrom(focus).
		SubmitLabel("save").OnSubmit(save).
		CancelLabel("reset").ConfirmDiscard(false).OnCancel(func() tea.Cmd {
		*p = profile{}
		f.Load()
		return f.Focus()
	})
}

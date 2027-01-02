// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package theme makes the examples' bloom/style themes from bubbletint tints.
// The roles in bubbletint fill a style.Palette by its role tags, so neither
// package imports the other. This package connects them, so that the examples
// don't repeat it.
package theme

import (
	"bloomfx.dev/bloom/style"
	"github.com/charmbracelet/colorprofile"
	"github.com/lrstanley/bubbletint/roles/v2"
	tint "github.com/lrstanley/bubbletint/v2"
)

// New returns the theme of tint t, fitted to the colors that profile p can
// show.
func New(t *tint.Tint, p colorprofile.Profile) *style.Theme {
	th, err := style.From(roles.Derive(t).Fit(roles.Target{Profile: p}))
	// From fails only if the roles don't know a role tag. That would be a
	// mistake in the program, which the styles example's scan_test catches.
	if err != nil {
		panic(err)
	}
	return th
}

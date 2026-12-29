// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package alert shows messages that sit in the page: a callout in the content,
// a banner across the top, or a line on its own. An [Alert] says what happened,
// in a tone, and can have buttons to do something about it. For a message that
// goes away on its own, see [bloomfx.dev/petals/feedback/toast].
//
//	▌ ✗ Deploy failed
//	▌   Image pull backoff on web-api-7d9f.
//	▌    Retry  r   Remind me later
//
//	m.failed = alert.New("Deploy failed").
//		Text("Image pull backoff on web-api-7d9f.").
//		Tone(style.Danger).
//		Action("Retry", keys.Retry, m.deploy).
//		FocusFrom(&m.focus)
//
// Place the alert in a layout like any other child. It's as tall as it needs to
// be. Long text wraps.
//
// # Looks
//
// [Alert.Look] sets how an alert is drawn:
//
//   - [Soft] is a block on the soft fill of its tone, with a bar down its edge.
//   - [Filled] is a block on that fill, without the bar.
//   - [Bar] is a block with only the bar, for a note between paragraphs.
//   - [Bordered] is a block with a line around it.
//   - [Titled] is a block with a line around it, and its title on that line.
//   - [Banner] is filled with its tone, for the top of a page. The title, the
//     text and the buttons are on one row if they fit.
//   - [Line] is always one row, and only as wide as it needs. Text that doesn't
//     fit is cut, and is whole in its tooltip.
//
// [Alert.Density] gives a block more space. A [Comfortable] one has a blank row
// inside each edge and above its buttons.
//
// For anything else, give [Alert.Styles] or [Alert.StylesFunc] a [Styles],
// starting from [StylesFor] a look, a density and a tone. Each tone has a glyph
// of its own, so none depends on color alone.
//
// # Actions
//
// [Alert.Action] adds a button. The first one stands out the most. Its key works
// wherever the focus is, while the alert shows. An action doesn't hide the
// alert, but its function can return [Alert.Hide]:
//
//	m.token.Action("Remind me later", key.Binding{}, m.token.Hide)
//
// For an action that takes time, show a spinner on its button from
// [Alert.Buttons]. The alert then needs its [Alert.Update].
//
// # Showing and hiding
//
// [Alert.Dismissible] adds a × that hides the alert. It then runs
// [Alert.OnDismiss], or sends a [DismissMsg]. The program can hide the alert
// with [Alert.Hide] and show it again with [Alert.Show]. The alert folds and
// unfolds, and what's under it moves along.
//
// A hidden alert takes no room. In a column with a gap, place its [Alert.Slot],
// which leaves out the gap too:
//
//	bloom.Column(m.failed.Slot(), m.token.Slot(), bloom.Fill(page)).Gap(1)
//
// # Keys
//
// An alert's buttons take the focus, each as a stop for the tab key, and are
// pressed with enter or space. While one of them has the focus, the alert also
// has this key (see [KeyMap]):
//
//	alert.dismiss  x  dismiss the alert, if it can be (also delete)
//
// To dismiss an alert wherever the focus is, bind a key of the program's to
// [Alert.Dismiss].
package alert

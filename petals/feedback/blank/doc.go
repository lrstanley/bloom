// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package blank shows what goes where there's nothing to show. A [Slate] says
// what is missing, why, and what can be done next.
//
//	      ┌╌╌╌╌╌┐
//	      ╎  +  ╎
//	      └╌╌╌╌╌┘
//
//	 No pipelines yet
//	Pipelines run your builds
//	and deploys on every push.
//
//	  New pipeline  n
//
//	m.none = blank.New(blank.Empty, "No pipelines yet").
//		Text("Pipelines run your builds and deploys on every push.").
//		Action("New pipeline", keys.New, m.create).
//		FocusFrom(&m.focus)
//
// Place it in the layout in place of what's missing, where it fills the pane:
//
//	if len(m.pipelines) == 0 {
//		return bloom.Fill(m.none)
//	}
//
// A list, a tree, a table, a data explorer and a timeline show one inside their
// frame, under the open filter, if it's what their EmptyView returns. There it
// goes without a FocusFrom, and if the petal has one, its keys work only while the
// petal has the focus:
//
//	m.list.EmptyView(func(query string) bloom.Child {
//		if query != "" {
//			return m.noMatch.Title("Nothing matches " + query)
//		}
//		return m.none
//	})
//
// For a message beside content that is there, see
// [bloomfx.dev/petals/feedback/alert].
//
// # Kinds
//
// The [Kind] is why there's nothing to show. It gives the slate its art, its
// tone, and how much its main action stands out:
//
//   - [Empty]: nothing has been made yet. Invite the user to make the first one.
//   - [NoResults]: a search or a filter matches nothing. Offer to clear it.
//   - [Failed]: it couldn't be loaded. Offer to try again.
//   - [Denied]: the user may not see it. Say who can let them.
//   - [Offline]: it needs a connection. Say what still works.
//
// [Slate.Tone], [Slate.Art] and [Slate.Glyph] change these for one slate, for
// example for a list that is empty because all of it is done.
//
// # Actions
//
// [Slate.Action] adds a button. The first one stands out the most. Its key works
// wherever the focus is, while the slate is in the layout. To show that a retry
// is under way, put a spinner on its button from [Slate.Buttons]. The slate then
// needs its [Slate.Update].
//
// # Details
//
// [Slate.Details] holds what only some users want to read, such as the whole of
// an error. A button shows it, in a box that scrolls if it doesn't all fit:
//
//	blank.New(blank.Failed, "Couldn't load runs").
//		Text("The server took too long to answer.").
//		Action("Retry", keys.Retry, m.load).
//		Details(err.Error())
//
// In a [Denied] slate, the button is for an explanation, such as which rule
// denies it.
//
// # Looks
//
// [Slate.Look] is [Centered], with art, or [Compact], which is one row for a
// small pane. Its buttons go on a second row if they don't fit beside the title:
//
//	✗ Couldn't load runs · Retry r
//
// A centered slate leaves out what its pane has no room for: first the art, then
// the blank rows, and then all but a row or two. So the same slate works in a
// window of any size.
//
// For anything else, give [Slate.Styles] or [Slate.StylesFunc] a [Styles],
// starting from [StylesFor] a kind, a look and a tone.
//
// # Keys
//
// A slate's buttons take the focus, each as a stop for the tab key, and are
// pressed with enter or space. A slate with details also has these keys (see
// [KeyMap]). They work wherever the focus is, unless what has the focus uses
// them:
//
//	blank.details    d       show or hide the details
//	blank.explain    ?       show or hide them in a Denied slate
//	blank.up         up      scroll the details up, if they don't all fit
//	blank.down       down    scroll them down
//	blank.page-up    pgup    scroll them up a page
//	blank.page-down  pgdown  scroll them down a page
//
// While a denied slate with details shows, its ? goes before a program's own ?,
// such as for help. If the program needs that key, give the slate another with
// [Slate.KeyMap].
package blank

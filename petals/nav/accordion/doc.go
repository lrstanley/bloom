// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package accordion shows sections that fold open and shut, to save space. An
// [Accordion] has a header for each [Section], and shows what's in the ones that
// are open.
//
//	 ▾ Environment                    4 vars
//	   PORT=8080
//	   LOG_LEVEL=info
//	────────────────────────────────────────
//	 ▸ Networking                    healthy
//
//	m.env = accordion.NewSection("Environment").
//		Badge("4 vars", style.Info).
//		Body(m.vars).
//		Opened(true)
//	m.details = accordion.New(m.env, m.network).FocusFrom(&m.focus)
//
// Place the accordion in a layout like any other child. It's as tall as the
// sections that are open. If that can be more than there's room for, put it in a
// [bloom.Scroll]. For something that folds on its own, make an accordion with one
// section.
//
// # Sections
//
// The body of a section is any child. It's laid out only while it shows, and is
// given the height it needs. A body that fills the height it's given, such as a
// list, needs one of its own, for example from [bloom.Fixed]. To make a body anew
// for each frame, use a [bloom.LayoutFunc].
//
// [Section.Badge] puts a status or a count at the end of the header, and
// [Section.End] puts anything else there, such as a button. Where the header is too
// narrow for all of it, the title is cut, and then the last of those go.
//
// A click on a header opens or closes its section, and so do the keys, which run
// [Accordion.OnToggle]. With [Accordion.Single], opening a section closes the
// others. The program opens and closes sections with [Section.Open],
// [Section.Close], [Accordion.OpenAll] and [Accordion.CloseAll]. Each returns the
// command that draws its animation, so return that from Update.
//
// # Looks
//
// [Accordion.Look] sets how the sections are drawn:
//
//   - [Ruled] has a line between the sections.
//   - [Boxed] has a line around them too.
//   - [Titled] has a line around them, with the headers on the lines.
//   - [Divided] has the headers on lines across, with no sides.
//   - [Flush] has no lines.
//   - [Nested] is for an accordion in a section of another. It has a line down its
//     side, and plainer headers.
//
// The sections of a Boxed or Titled one share a box. With [Accordion.Boxes], each has
// one of its own: [Stacked] over the bottom of the one above, like a pile of cards, or
// [Split] from it.
//
// For anything else, give [Accordion.Styles] or [Accordion.StylesFunc] a [Styles],
// starting from [StylesFor] a look and a tone.
//
// # Accordions in accordions
//
// Give an accordion to [Section.Body], and both the same focus. The arrows then go
// through the headers of both as they're shown, like those of a tree. The left arrow
// goes from a closed section to the section it's in. An accordion deeper in a body,
// such as in a column with something else, is reached with the tab key.
//
// # Focus
//
// Give the accordion the model's focus with [Accordion.FocusFrom]. Each header is a
// stop for the tab key, followed by what takes focus in its body. If something in a
// body has the focus as its section closes, the header takes it.
//
// To keep the header with the focus in sight in a scroll, use [bloom.Frame.Reveal]
// with the scroll's ID and [bloom.Focus.Current].
//
// # Keys
//
// The keys work while a header has the focus. These are the IDs to rebind them by:
//
//	accordion.toggle    enter space  open the section, or close it
//	accordion.expand    → l          open it, or go to the first header in it
//	accordion.collapse  ← h          close it, or go to the header it's in
//	accordion.up        ↑ k          go to the header before
//	accordion.down      ↓ j          go to the header after
//	accordion.first     home         go to the first header
//	accordion.last      end          go to the last header
//
// While something in a body has the focus, up and down go to the headers around it,
// if it has no use for those keys. At either end they're left to what's around the
// accordion.
package accordion

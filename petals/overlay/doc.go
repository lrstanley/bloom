// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package overlay holds what goes over the rest of the screen:
//
//   - A [Popover] is a card beside a button or a link, which opens when that is
//     pressed, or as a hover card, when the pointer rests on it.
//   - A [Dialog] asks a question in the middle of the screen.
//   - A [Float] is what popovers are made of, along with menus and dropdowns. It
//     places anything next to something else.
//
// Package [bloomfx.dev/petals/overlay/sheet] has a panel at an edge of the screen, for what
// needs more room than these.
//
// # Popovers
//
// Put a popover around the button that opens it, and have the button toggle it:
//
//	m.filter = overlay.NewPopover().Focus(&m.focus)
//	m.button = control.NewButton("Filter").FocusFrom(&m.focus).OnPress(m.filter.Toggle)
//
//	layout := m.filter.Attach(m.button, fields) // fields show while it's open
//
// A popover from [NewHoverCard] is for the details of something, such as a
// person's name. It also opens by itself, once the pointer or the keyboard's
// focus has rested on what it's attached to:
//
//	m.card = overlay.NewHoverCard().Focus(&m.focus).OnOpen(m.loadProfile)
//	m.name = control.NewButton("@ana").Variant(style.Link).FocusFrom(&m.focus).OnPress(m.card.Toggle)
//
// At the end of the model's Update, once the Root has had the message, update
// each popover too:
//
//	cmd, _ := m.filter.Update(msg, m.ui.Frame())
//
// The popover has an arrow that points at the button. [Popover.Arrow] turns it
// off. [Popover.Side] says where the popover goes, if there's room.
// [Popover.Look] has a [Borderless] look, with more space around the content.
//
// For a list whose rows each open one, make one popover, and tell the rows apart
// by a key. [Popover.For] returns the part of it for a key, which has the same
// Attach, Open and Toggle:
//
//	owner := m.card.For(issue.ID)
//	cell := owner.Attach(name, profile) // name calls owner.Toggle when pressed
//
// The popover is open for one row at a time, and [Popover.Key] tells which.
//
// # Floats
//
// Use a [Float] to place anything that floats next to something else and keep
// it on screen, such as a dropdown's list, a menu or submenu, a popover, or
// completions:
//
//	pop := overlay.New(m.ui, "deploy").Side(bloom.Bottom, bloom.Center).Gap(1).Arrow(true).Focus(&m.focus)
//
//	button := bloom.Text("deploy").ID("deploy").Focusable().On(on.Press(pop.Toggle))
//	layout := pop.Attach(button, card) // the button, and the card while open
//
// At the end of the model's Update, once the Root has had the message,
// update the float too:
//
//	cmd, _ := pop.Update(msg, m.ui.Frame()) // closes it as the focus leaves, or its anchor does
//
// Bloom does the placement. A float is a layer that is anchored with
// [bloom.LayerNode.AnchorTo] and floats with [bloom.LayerNode.Float]. It
// flips, shifts and shrinks as any anchored layer does, and follows its
// anchor from frame to frame.
//
// The float adds what such popups have in common:
//
//   - It has a box and an arrow, drawn from [bloomfx.dev/bloom/style] roles.
//   - It closes on esc, on a click elsewhere, when the focus moves out of
//     it, and when its anchor leaves the screen.
//   - When it closes, it gives the focus back to what had it before. If
//     it closed because the focus moved out of it, the focus stays where
//     it went.
//
// To close when the focus moves, and to give the focus back, the float needs
// the model's focus from [Float.Focus].
//
// By default a float is flush against its anchor. [Float.Gap] keeps
// cells between them. [Float.Arrow] adds an arrow on the float's edge
// that points at the anchor, and draws the float in its [Styles.Framed]
// box. [Styles.Arrow] holds the glyphs of the arrow. By default they are
// tees that join the box's border. For a triangle in the gap, outside
// the box, set:
//
//	st.Arrow = bloom.Arrow{Up: "▲", Down: "▼", Left: "◀", Right: "▶", Outside: true}
//
// A float has its content's natural size, but is no bigger than the room
// beside its anchor, so a list too long for the room scrolls. [Float.Max]
// limits the size further, as [bloom.SlotNode.Max] does for a slot. Because
// the float limits the size and the content doesn't, the same list can be
// ten rows in a dropdown and fill a side panel.
//
// [Float.OnDismiss] can keep a float open when the user asks to close it
// with esc, with a click elsewhere, or by moving the focus out of it. Use
// it, for example, for a popover with unsaved input:
//
//	pop.OnDismiss(func(overlay.Reason) bool { return !m.dirty })
//
// # Dialogs
//
// A [Dialog] is modal: it takes every key and click until it's answered. Put
// it over the app's whole layout, and open it when there's something to ask:
//
//	m.remove = overlay.NewDialog(m.ui, "Delete service?").
//		Tone(style.Danger).
//		Text("Its volumes will be gone too.").
//		Require("payments-prod"). // has to be typed first
//		Action("Delete", key.Binding{}, m.delete).
//		Focus(&m.focus)
//
//	layout := m.remove.Attach(page) // m.remove.Open() shows it
//
// Update it at the end of the model's Update, as a float.
//
// The options make it an alert, a question, a prompt for text, or a
// confirmation that has to be typed. [Dialog] says how. In any of them, the
// button that backs out comes first and the main action last, in the dialog's
// [Dialog.Tone].
//
// An action's function runs once the dialog has closed. For work that takes
// time or can fail, have the dialog wait for it with [Dialog.KeepOpen]. For a
// question about the answer, open a second dialog, attached over the first.
//
// # Keys
//
// The bindings of a float and a popover, in [DefaultKeyMap], by ID:
//
//	overlay.close  esc  close the float or the popover
//
// The dialog's, in [DefaultDialogKeyMap]. The actions have keys of their own:
//
//	dialog.close      esc     back out of the dialog
//	dialog.submit     enter   press the main action, from the input
//	dialog.prev       left    move to the previous button
//	dialog.next       right   move to the next button
//	dialog.up         up      scroll the text up
//	dialog.down       down    scroll the text down
//	dialog.page-up    pgup    scroll the text up a page
//	dialog.page-down  pgdown  scroll the text down a page
package overlay

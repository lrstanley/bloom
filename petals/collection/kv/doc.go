// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package kv is a description list: labels lined up in a column, each with its
// value beside it, such as the details of a deployment. A click on a value copies
// it, and secrets are masked until they're revealed.
//
//	details := kv.New(
//		kv.Heading("Deployment"),
//		kv.Item{Label: "status", Value: "running", Mark: "●", Tone: style.Success, Note: "since 3d ago"},
//		kv.Item{Label: "image", Value: "ghcr.io/acme/api-gateway:2.4.1", Wide: true},
//		kv.Item{Label: "endpoint", Value: "https://api.acme.dev", Tone: style.Info},
//		kv.Heading("Access"),
//		kv.Item{Label: "api key", Value: token, Secret: true},
//		kv.Item{Label: "labels", Badges: kv.Tags("team:core", "pci")},
//	).Columns(2).FocusFrom(&m.focus)
//
// The list is as tall as its rows, and has no frame of its own. Put it in a
// [bloom.Box] for one, with the title on the box's edge.
//
// # Items
//
// An [Item] has a label and a value. Around the value can go:
//
//   - a mark before it, for example "●" for a status, in the item's tone
//   - badges after it, each in a tone of its own, for example tags
//   - a muted note at the end
//
// [Item.Child] draws something else instead, such as a progress bar. An item with
// nothing to show has a dash. [Heading] starts a group, and draws a rule after its
// title.
//
// Items are plain values. To change one, give all of them to [Model.SetItems]
// again, as often as needed. The cursor stays on the same key, and a secret whose
// value changed is hidden.
//
// # Width
//
// The labels are as wide as the longest one, but at most two fifths of the
// column. [Model.LabelWidth] makes them wider, to line up several lists.
//
// A value that doesn't fit is cut with "…". The whole value is in its tooltip, in
// a program with [bloom.WithTooltips]. [Item.Wrap] wraps it onto more lines
// instead, and [Model.Wrap] wraps every value.
//
// [Model.Columns] puts the items in several columns once there's room for them,
// each at least as wide as [Model.ColumnWidth]. The items of a group go down the
// first column, and then down the next. An item that's [Item.Wide] has a row of
// its own.
//
// # Copying
//
// A click anywhere on an item's row copies its value, as does the Copy key. The
// row then says "✓ copied" for a moment, without moving the value. If the value
// is shown in a short form, set [Item.Copy] to the whole one.
//
// The value goes to the terminal's clipboard with OSC 52. [Model.OnCopy] sets a
// function to use instead. [Model.Copyable] turns copying off, for a list that
// only shows its values.
//
// # Secrets
//
// An [Item.Secret] shows a mask, which is the same however long the value is. The
// button after it, or the Reveal key, shows the value for 10 seconds (see
// [Model.RevealFor]). The row counts down to when it's hidden again, if there's
// room. [Model.Revealable] turns that off.
//
// Copying a secret doesn't reveal it. While it's hidden, its value isn't in the
// frame.
//
// # Keys
//
// The keys work while the list has focus. They're bound by ID, so that a
// [key.Map] can rebind them:
//
//	kv.up      up, k         the item above
//	kv.down    down, j       the item below
//	kv.left    left, h       the column before (with several)
//	kv.right   right, l      the column after (with several)
//	kv.first   home          the first item
//	kv.last    end           the last item
//	kv.copy    enter, c, y   copy the value
//	kv.reveal  v, space      show or hide a secret
//
// Up on the first row and down on the last are left to the nodes around the list.
// The bindings are on the list's node, and [bloom.Root.Update] routes keys to
// them. A program that routes keys itself uses [Model.HandleKey]. The list has no
// Update, because it needs no messages.
//
// # Scrolling
//
// In a [bloom.Scroll], keep the cursor in sight at the end of Update, with
// [Model.ItemID]:
//
//	if it, ok := m.details.Cursor(); ok {
//		if at, ok := m.ui.Frame().Reveal(paneDetails, m.details.ItemID(it.Key)); ok {
//			m.scroll = at.Y
//		}
//	}
//
// # Styles
//
// [Model.Look] lines the labels up at the left ([LabelsLeft]) or at the right
// ([LabelsRight]). For anything else, give a [Styles] to [Model.Styles], or build
// one in [Model.StylesFunc], starting from [StylesFor].
//
// [bloom.WithTooltips]: https://pkg.go.dev/bloomfx.dev/bloom#WithTooltips
// [bloom.Root.Update]: https://pkg.go.dev/bloomfx.dev/bloom#Root.Update
// [bloom.Box]: https://pkg.go.dev/bloomfx.dev/bloom#Box
// [bloom.Scroll]: https://pkg.go.dev/bloomfx.dev/bloom#Scroll
// [key.Map]: https://pkg.go.dev/bloomfx.dev/bloom/key#Map
package kv

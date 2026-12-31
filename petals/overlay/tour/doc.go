// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package tour leads the user through a program. A [Tour] dims the page except
// for the part it's about, puts a ring around that, and explains it in a callout
// beside it. It is one of three kinds:
//
//   - [New] goes through its steps in order.
//   - [NewWhatsNew] shows what a release brought, under a title.
//   - [NewBeacons] marks each target with a dot. The user opens them in any
//     order, and the page works as usual around them.
//
// Point each [Step] at a node by its ID, put the tour over the app's whole
// layout, and start it:
//
//	m.tour = tour.New(
//		tour.Step{Title: "Welcome", Text: "This takes less than a minute."},
//		tour.Step{Target: m.folders.ID(), Title: "Folders live here", Text: "Press g then a letter to jump."},
//		tour.Step{Target: m.search.ID(), Title: "Find anything", Text: "Search looks in every folder."},
//	).Focus(&m.focus)
//	...
//	return m.tour.Attach(page) // m.tour.Start() shows it
//
// At the end of the model's Update, once the Root has had the message, update
// the tour too:
//
//	cmd, _ := m.tour.Update(msg, m.ui.Frame())
//
// # Steps
//
// The callout goes below the target, or on another side if there's no room there.
// [Step.Side] asks for one. A step without a target has its callout in the
// middle of the screen, and so does one whose target isn't on screen, for
// example because a narrow terminal has no room for it.
//
// A target doesn't have to be on screen before its step. [Step.Before] can bring
// it there, for example by switching to its tab. It runs each time the tour
// comes to the step, from either direction. [Step.When] leaves a step out, for
// example one about something the user can't do.
//
// If the target has a border, the ring takes its place, and keeps the title on
// it. Otherwise the ring goes around the target, over what's there.
//
// A step can have bullets and a body of the program's own below its text. One
// that's too tall for the screen scrolls, and its buttons stay in sight.
//
// # The end
//
// The tour sends an [EndMsg] when the user gets to its end or skips the rest, or
// calls the function of [Tour.OnEnd]. Use that to remember not to show it again.
// With beacons, a [SeenMsg] comes for each step, and [Tour.Seen] is what to
// keep:
//
//	m.news.SetSeen(m.config.Seen...)
//	return m.news.Start() // does nothing if all of it has been seen
//
// # Keys
//
// A callout is modal, so while one is open the page gets no keys. For a key that
// has to work even then, such as one that quits, use a binding with
// [key.Binding.WithPriority], on a node around the tour:
//
//	return bloom.Overlay(m.tour.Attach(page)).Keys(key.Do(m.keys.Quit, quit))
//
// The bindings of the callout, in [DefaultKeyMap], by ID:
//
//	tour.next       enter, right  go to the next step, or end at the last
//	tour.back       left          go to the step before
//	tour.skip       esc           skip the rest, or leave a beacon for later
//	tour.up         up            scroll the step up
//	tour.down       down          scroll the step down
//	tour.page-up    pgup          scroll the step up a page
//	tour.page-down  pgdown        scroll the step down a page
//
// Tab moves between the buttons, and to the beacons, if the tour has the
// model's focus from [Tour.Focus]. The buttons, the beacons, and the dots that
// show how far along the tour is can be clicked.
package tour

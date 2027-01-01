// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package diff

import (
	"slices"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/bloom/style"
	"bloomfx.dev/petals/control"
	tea "charm.land/bubbletea/v2"
)

// Action is something to do with a hunk, such as staging it. It's a button in the header of
// each hunk. Its key is for the current one.
//
// [Stage] and [Revert] return the usual ones, and it's up to the program what they do:
//
//	m.diff = diff.New(files...).Actions(diff.Stage(), diff.Revert())
//
//	case diff.ActionMsg:
//		f, _, _ := m.diff.Hunk(msg.At)
//		switch msg.Action {
//		case "diff.stage":
//			return m, m.apply(f.Patch(msg.At.Hunk)) // git apply --cached
type Action struct {
	// Key is the action's key. Its label is that of the button, and its ID names the
	// action.
	Key key.Binding
	// Tone is the tone of the button.
	Tone style.Tone
	// Label, if it's set, returns the button's label for a hunk, such as "unstage" for one
	// that's staged.
	Label func(at At) string
	// When, if it's set, reports whether a hunk has the action.
	When func(at At) bool
	// Files is set for an action that files have too. Its At then has Hunk -1.
	Files bool
	// Run runs the action. Without it, the view sends an [ActionMsg].
	Run func(at At) tea.Cmd
}

// ActionMsg is sent when the user runs an [Action] without a Run.
type ActionMsg struct {
	// ID is the view's ID.
	ID bloom.ID
	// Action is the ID of the action's key, such as "diff.stage".
	Action string
	// At is the hunk. Its Hunk is -1 for an action on a whole file.
	At At
}

var (
	stageKey  = key.Register(key.New("diff.stage", "stage", "s"))
	revertKey = key.Register(key.New("diff.revert", "revert", "r"))
)

// Stage returns an action to stage a hunk, with the ID "diff.stage" and the s key.
func Stage() Action { return Action{Key: stageKey, Tone: style.Success} }

// Revert returns an action to undo a hunk, with the ID "diff.revert" and the r key.
func Revert() Action { return Action{Key: revertKey, Tone: style.Danger} }

// Actions sets what can be done with the hunks.
func (v *View) Actions(as ...Action) *View {
	v.actions, v.buttons = slices.Clone(as), nil
	return v
}

// has reports whether a place has an action.
func (v *View) has(a *Action, at At) bool {
	if _, _, ok := v.Hunk(at); !ok {
		return false
	}
	return a.Key.Enabled() && (at.Hunk >= 0 || a.Files) && (a.When == nil || a.When(at))
}

// run runs an action.
func (v *View) run(a *Action, at At) tea.Cmd {
	if !v.has(a, at) {
		return nil
	}
	if a.Run != nil {
		return a.Run(at)
	}
	msg := ActionMsg{ID: v.id, Action: a.Key.ID, At: at}
	return func() tea.Msg { return msg }
}

// pressed tells the buttons apart.
type pressed struct {
	at     At
	action int
}

// button returns the button of action i in the header at a place. It's kept, since it's
// drawn as pressed for a while after it was.
func (v *View) button(i int, at At, st *Styles) *control.Button {
	a, k := &v.actions[i], pressed{at, i}
	b := v.buttons[k]
	if b == nil {
		b = control.NewButton(a.Key.Label).SetID(bloom.ID(v.partID(at.File, 2*at.Hunk+1) + "/" + a.Key.ID)).
			OnPress(func() tea.Cmd {
				was := v.at
				v.at = v.near(at)
				return tea.Batch(v.moved(was), v.run(a, at))
			})
		if v.lookup != nil {
			b.Rebind(v.lookup)
		}
		if v.buttons == nil {
			v.buttons = map[pressed]*control.Button{}
		}
		v.buttons[k] = b
	}
	if a.Label != nil {
		b.Label(a.Label(at))
	}
	looks, shown := st.Actions, key.Binding{}
	if at == v.at {
		looks, shown = st.ActionsCurrent, a.Key
	}
	if int(a.Tone) < len(looks) {
		b.Styles(looks[a.Tone])
	}
	return b.ShowKey(shown)
}

// actionHandlers returns the bindings of the actions.
func (v *View) actionHandlers() []key.Handler {
	hs := make([]key.Handler, len(v.actions))
	for i := range v.actions {
		a, b := &v.actions[i], v.actions[i].Key
		if v.lookup != nil {
			b = v.lookup.Resolve(b)
		}
		hs[i] = key.Do(b, func() tea.Cmd { return v.run(a, v.at) }).When(func() bool { return v.has(a, v.at) })
	}
	return hs
}

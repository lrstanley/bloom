// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package rebind_test

import (
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/key"
	"bloomfx.dev/petals/help/rebind"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// show draws c without styles, and trims the spaces at the end of each line.
func show(c bloom.Child, w, h int) string {
	lines := strings.Split(ansi.Strip(bloom.Render(w, h, c)), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return strings.Join(lines, "\n")
}

// A program registers the bindings that work at the same time in one call.
var _ = key.Register([]key.Binding{
	key.New("mail.next", "next message", "j", "down"),
	key.New("mail.prev", "previous message", "k", "up"),
	key.New("mail.archive", "archive", "e"),
	key.New("mail.inbox", "go to the inbox", "g i"),
	key.New("mail.reply", "reply", "r"),
})

func mail(b key.Binding) bool { return strings.HasPrefix(b.ID, "mail.") }

// A binding whose keys aren't the default ones has a mark, and a button that resets it. The
// default keys of the one under the cursor show at the bottom.
func Example() {
	km, err := key.NewMap(map[string][]string{"mail.archive": {"a", "ctrl+e"}})
	if err != nil {
		fmt.Println(err)
	}
	fmt.Println(show(rebind.New(km).Only(mail), 64, 10))
	// Output:
	//  / search keys                                    ● 1 modified
	//  ▾ Mail  1 modified
	// ▎● archive           [a] [ctrl+e]  +                       ↺ e
	//    go to the inbox   [g] then [i]
	//    next message      [j] [down]
	//    previous message  [k] [up]
	//    reply             [r]
	//
	// ────────────────────────────────────────────────────────────────
	//  archive mail.archive                                 default e
}

// A config file needs only the keys that aren't the default ones.
func ExampleModel_Overrides() {
	m := rebind.New(nil).Only(mail)
	press := func(keys ...string) {
		for _, k := range keys {
			strokes, _ := key.Parse(k)
			m.HandleKey(strokes[0].Msg(), nil)
		}
	}
	m.SetCursor("mail.archive")
	press("enter", "ctrl+e", "enter") // change it to ctrl+e
	m.SetCursor("mail.inbox")
	press("a", "g", "g", "enter") // add one more
	m.SetCursor("mail.prev")
	press("x") // remove the first
	fmt.Printf("%q\n", m.Overrides())
	m.Undo()
	fmt.Println(m.Modified())
	// Output:
	// map["mail.archive":["ctrl+e"] "mail.inbox":["g i" "g g"] "mail.prev":["up"]]
	// [mail.archive mail.inbox]
}

// A change to a key that's taken is asked about first. Here it's answered with a swap.
func ExampleModel_OnChange() {
	m := rebind.New(nil).Only(mail).OnChange(func(msg rebind.ChangeMsg) tea.Cmd {
		for _, c := range msg.Changes {
			fmt.Println(c.ID, c.Was, "→", c.Keys)
		}
		return nil
	})
	m.SetCursor("mail.archive")
	for _, r := range "\rk\r" { // change it, press k, and that's it
		msg := tea.KeyPressMsg{Code: r, Text: string(r)}
		if r == '\r' {
			msg = tea.KeyPressMsg{Code: tea.KeyEnter}
		}
		m.HandleKey(msg, nil)
	}
	fmt.Println(show(m.Footer(false), 64, 10))
	m.HandleKey(tea.KeyPressMsg{Code: 's', Text: "s"}, nil)
	// Output:
	//  / search keys                                      5 bindings
	//  ▾ Mail
	// ▎  archive           [k]
	// ▎  ! k is also previous message (mail.prev)
	// ▎   Swap   Unbind the other   Keep both   Cancel
	//    go to the inbox   [g] then [i]
	//    next message      [j] [down]
	//    previous message  [k] [up]
	//    reply             [r]
	//
	// mail.archive [e] → [k]
	// mail.prev [k up] → [e up]
}
